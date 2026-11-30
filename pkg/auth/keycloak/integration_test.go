//go:build !unit

package keycloak

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests hit a real Keycloak server configured via .env/.env.test.
// They are skipped unless KEYCLOAK_IT=true is set in the environment.

func itEnabled(t *testing.T) bool {
	t.Helper()
	return os.Getenv("KEYCLOAK_IT") == "true"
}

func loadITConfig(t *testing.T) *KeycloakConfig {
	t.Helper()
	// Prefer .env.test if present; else default to env
	if _, err := os.Stat(".env.test"); err == nil {
		cfg := KeycloakConfig{
			ServerURL:     os.Getenv("KEYCLOAK_SERVER_URL"),
			Realm:         os.Getenv("KEYCLOAK_REALM"),
			ClientID:      os.Getenv("KEYCLOAK_CLIENT_ID"),
			ClientSecret:  os.Getenv("KEYCLOAK_CLIENT_SECRET"),
			AdminUsername: os.Getenv("KEYCLOAK_ADMIN_USERNAME"),
			AdminPassword: os.Getenv("KEYCLOAK_ADMIN_PASSWORD"),
		}
		require.NoError(t, err)
		return &cfg
	}
	cfg := KeycloakConfig{
		ServerURL:     os.Getenv("KEYCLOAK_SERVER_URL"),
		Realm:         os.Getenv("KEYCLOAK_REALM"),
		ClientID:      os.Getenv("KEYCLOAK_CLIENT_ID"),
		ClientSecret:  os.Getenv("KEYCLOAK_CLIENT_SECRET"),
		AdminUsername: os.Getenv("KEYCLOAK_ADMIN_USERNAME"),
		AdminPassword: os.Getenv("KEYCLOAK_ADMIN_PASSWORD"),
	}
	return &cfg
}

func newCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

func TestIT_AdminClient_AuthAndListUsers(t *testing.T) {
	if !itEnabled(t) {
		t.Skip("KEYCLOAK_IT not set; skipping live Keycloak tests")
	}
	cfg := loadITConfig(t)
	c := NewAdminClient(*cfg)

	ctx, cancel := newCtx()
	defer cancel()

	// Prefer service account flow when a client secret is available
	if cfg.ClientSecret != "" {
		require.NoError(t, c.AuthenticateClientCredentials(ctx))
	} else {
		// Requires Direct Access Grants enabled for the client and valid admin credentials
		require.NoError(t, c.Authenticate(ctx))
	}

	users, err := c.ListUsers(ctx, 0, 5, "")
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(users), 0)
}

func TestIT_ListRealmRolesAndUsersByRole(t *testing.T) {
	if !itEnabled(t) {
		t.Skip("KEYCLOAK_IT not set; skipping live Keycloak tests")
	}
	cfg := loadITConfig(t)
	c := NewAdminClient(*cfg)

	ctx, cancel := newCtx()
	defer cancel()

	if cfg.ClientSecret != "" {
		require.NoError(t, c.AuthenticateClientCredentials(ctx))
	} else {
		require.NoError(t, c.Authenticate(ctx))
	}

	roles, err := c.ListRealmRoles(ctx)
	require.NoError(t, err)
	if len(roles) == 0 {
		t.Skip("no roles found in realm")
	}

	// Try first role for users listing (may be empty; we just assert call success)
	users, err := c.ListRoleUsers(ctx, roles[0].Name, 0, 5)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(users), 0)
}

func TestIT_GetUser_And_CheckRole(t *testing.T) {
	if !itEnabled(t) {
		t.Skip("KEYCLOAK_IT not set; skipping live Keycloak tests")
	}
	cfg := loadITConfig(t)
	c := NewAdminClient(*cfg)

	userID := os.Getenv("KEYCLOAK_IT_USER_ID") // optional
	role := os.Getenv("KEYCLOAK_IT_ROLE")      // optional role to check

	if userID == "" {
		t.Skip("KEYCLOAK_IT_USER_ID not provided; skipping user-specific test")
	}

	ctx, cancel := newCtx()
	defer cancel()

	if cfg.ClientSecret != "" {
		require.NoError(t, c.AuthenticateClientCredentials(ctx))
	} else {
		require.NoError(t, c.Authenticate(ctx))
	}

	u, err := c.GetUser(ctx, userID)
	require.NoError(t, err)
	assert.NotEmpty(t, u.Username)

	if role != "" {
		_, err := c.UserHasRealmRole(ctx, userID, role)
		require.NoError(t, err)
	}
}

func TestIT_RefreshToken_PasswordGrant(t *testing.T) {
	if !itEnabled(t) {
		t.Skip("KEYCLOAK_IT not set; skipping live Keycloak tests")
	}
	cfg := loadITConfig(t)
	c := NewAdminClient(*cfg)

	ctx, cancel := newCtx()
	defer cancel()

	// Prefer service account flow when a client secret is available
	if cfg.ClientSecret != "" {
		require.NoError(t, c.AuthenticateClientCredentials(ctx))
	} else {
		// Requires Direct Access Grants enabled for the client and valid admin credentials
		require.NoError(t, c.Authenticate(ctx))
	}

	// Ensure we have a refresh token to use
	c.mu.RLock()
	rt := c.refreshToken
	c.mu.RUnlock()
	if rt == "" {
		t.Skip("server did not return a refresh token for password grant; skipping")
	}

	// Capture current token, then refresh explicitly
	tok1, err := c.AccessToken(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, tok1)

	// Force expiry to exercise refresh path
	c.mu.Lock()
	c.expiry = time.Now().Add(-1 * time.Minute)
	c.mu.Unlock()

	// Either AccessToken triggers refresh, or we can call Refresh directly
	err = c.Refresh(ctx)
	require.NoError(t, err)

	tok2, err := c.AccessToken(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, tok2)
}

func TestIT_ListClientRoleUsers(t *testing.T) {
	if !itEnabled(t) {
		t.Skip("KEYCLOAK_IT not set; skipping live Keycloak tests")
	}
	clientID := os.Getenv("KEYCLOAK_IT_CLIENT_ID")
	roleName := os.Getenv("KEYCLOAK_IT_CLIENT_ROLE")
	if clientID == "" || roleName == "" {
		t.Skip("KEYCLOAK_IT_CLIENT_ID or KEYCLOAK_IT_CLIENT_ROLE not provided; skipping")
	}

	cfg := loadITConfig(t)
	c := NewAdminClient(*cfg)

	ctx, cancel := newCtx()
	defer cancel()

	if cfg.ClientSecret != "" {
		require.NoError(t, c.AuthenticateClientCredentials(ctx))
	} else if cfg.AdminUsername != "" && cfg.AdminPassword != "" {
		require.NoError(t, c.Authenticate(ctx))
	} else {
		t.Skip("no valid auth config available")
	}

	users, err := c.ListClientRoleUsers(ctx, clientID, roleName, 0, 50)
	require.NoError(t, err)
	_ = users // size is environment dependent

	if uid := os.Getenv("KEYCLOAK_IT_USER_ID"); uid != "" {
		_, err := c.UserHasClientRole(ctx, uid, clientID, roleName)
		require.NoError(t, err)
	}
}
