package keycloak

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMockKeycloakServer(t *testing.T) (*httptest.Server, func()) {
	t.Helper()

	// Static fixtures
	users := []User{
		{ID: "u1", Username: "alice", Email: "alice@example.com", FirstName: "Alice", LastName: "A", Enabled: true, EmailVerified: true},
		{ID: "u2", Username: "bob", Email: "bob@example.com", FirstName: "Bob", LastName: "B", Enabled: true, EmailVerified: false},
	}
	userMap := map[string]User{"u1": users[0], "u2": users[1]}

	roles := []Role{
		{ID: "r1", Name: "admin", Description: "Administrator"},
		{ID: "r2", Name: "viewer", Description: "Viewer"},
	}

	// user -> realm roles mapping
	userRealmRoles := map[string][]Role{
		"u1": {roles[0]},
		"u2": {roles[1]},
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path

		// Token endpoint
		if strings.HasSuffix(path, "/protocol/openid-connect/token") && r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			gt := r.PostFormValue("grant_type")
			switch gt {
			case "password":
				username := r.PostFormValue("username")
				password := r.PostFormValue("password")
				if username != "admin" || password != "admin" {
					http.Error(w, "invalid creds", http.StatusUnauthorized)
					return
				}
				err := json.NewEncoder(w).Encode(map[string]any{
					"access_token":  "at1",
					"refresh_token": "rt1",
					// 1 second so client treats it as expired immediately (buffer -10)
					"expires_in": 1,
				})
				if err != nil {
					http.Error(w, "failed to encode response", http.StatusInternalServerError)
					return
				}
				return
			case "refresh_token":
				if r.PostFormValue("refresh_token") != "rt1" {
					http.Error(w, "bad refresh", http.StatusUnauthorized)
					return
				}
				err := json.NewEncoder(w).Encode(map[string]any{
					"access_token":  "at2",
					"refresh_token": "rt2",
					"expires_in":    60,
				})
				if err != nil {
					http.Error(w, "failed to encode response", http.StatusInternalServerError)
					return
				}
				return
			case "client_credentials":
				if r.PostFormValue("client_id") != "client" || r.PostFormValue("client_secret") == "" {
					http.Error(w, "invalid client creds", http.StatusUnauthorized)
					return
				}
				err := json.NewEncoder(w).Encode(map[string]any{
					"access_token": "at-cc",
					"expires_in":   60,
				})
				if err != nil {
					http.Error(w, "failed to encode response", http.StatusInternalServerError)
					return
				}
				return
			default:
				http.Error(w, "unsupported grant", http.StatusBadRequest)
				return
			}
		}

		// Require Authorization for admin endpoints
		if strings.Contains(path, "/admin/realms/") {
			auth := r.Header.Get("Authorization")
			if auth != "Bearer at1" && auth != "Bearer at2" && auth != "Bearer at-cc" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}

		// List users
		if strings.HasSuffix(path, "/admin/realms/r/users") && r.Method == http.MethodGet {
			// Simulate search filter by returning subset
			q := r.URL.Query().Get("search")
			if q != "" {
				var filtered []User
				for _, u := range users {
					if strings.Contains(u.Username, q) || strings.Contains(u.Email, q) {
						filtered = append(filtered, u)
					}
				}
				if err := json.NewEncoder(w).Encode(filtered); err != nil {
					return
				}
				return
			}
			if err := json.NewEncoder(w).Encode(users); err != nil {
				return
			}
			return
		}

		// Get user by ID
		if strings.HasPrefix(path, "/admin/realms/r/users/") && r.Method == http.MethodGet && !strings.Contains(path, "/role-mappings/") {
			id := path[strings.LastIndex(path, "/")+1:]
			u, ok := userMap[id]
			if !ok {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			if err := json.NewEncoder(w).Encode(u); err != nil {
				return
			}
			return
		}

		// List roles
		if strings.HasSuffix(path, "/admin/realms/r/roles") && r.Method == http.MethodGet {
			if err := json.NewEncoder(w).Encode(roles); err != nil {
				return
			}
			return
		}

		// Users by role
		if strings.HasPrefix(path, "/admin/realms/r/roles/") && strings.HasSuffix(path, "/users") && r.Method == http.MethodGet {
			// role name between .../roles/ and /users
			parts := strings.Split(path, "/")
			roleName := parts[len(parts)-2]
			var out []User
			switch roleName {
			case "admin":
				out = []User{users[0]}
			case url.PathEscape("viewer"):
				out = []User{users[1]}
			default:
				out = []User{}
			}
			if err := json.NewEncoder(w).Encode(out); err != nil {
				return
			}
			return
		}

		// Realm role mappings for a user
		if strings.HasSuffix(path, "/role-mappings/realm") && r.Method == http.MethodGet {
			// user id between .../users/ and /role-mappings
			parts := strings.Split(path, "/")
			var userID string
			for i, p := range parts {
				if p == "users" && i+1 < len(parts) {
					userID = parts[i+1]
					break
				}
			}
			if err := json.NewEncoder(w).Encode(userRealmRoles[userID]); err != nil {
				return
			}
			return
		}

		// --- Client lookup by clientId ---
		if strings.HasSuffix(path, "/admin/realms/r/clients") && r.Method == http.MethodGet {
			clientID := r.URL.Query().Get("clientId")
			if clientID == "client" || clientID == "client-app" {
				if err := json.NewEncoder(w).Encode([]Client{{ID: "cid1", ClientID: clientID, Name: "Client App"}}); err != nil {
					return
				}
				return
			}
			if err := json.NewEncoder(w).Encode([]Client{}); err != nil {
				return
			}
			return
		}

		// --- Client roles ---
		if strings.HasPrefix(path, "/admin/realms/r/clients/") && strings.HasSuffix(path, "/roles") && r.Method == http.MethodGet {
			if err := json.NewEncoder(w).Encode([]Role{{ID: "cr1", Name: "c-admin"}, {ID: "cr2", Name: "c-viewer"}}); err != nil {
				return
			}
			return
		}

		// --- Users by client role ---
		if strings.HasPrefix(path, "/admin/realms/r/clients/") && strings.Contains(path, "/roles/") && strings.HasSuffix(path, "/users") && r.Method == http.MethodGet {
			// for role c-admin, return alice; for c-viewer return bob
			if strings.Contains(path, "/roles/c-admin/") {
				if err := json.NewEncoder(w).Encode([]User{users[0]}); err != nil {
					return
				}
				return
			}
			if strings.Contains(path, "/roles/c-viewer/") {
				if err := json.NewEncoder(w).Encode([]User{users[1]}); err != nil {
					return
				}
				return
			}
			if err := json.NewEncoder(w).Encode([]User{}); err != nil {
				return
			}
			return
		}

		// --- User client role mappings ---
		if strings.HasPrefix(path, "/admin/realms/r/users/") && strings.Contains(path, "/role-mappings/clients/") && r.Method == http.MethodGet {
			// user u1 has c-admin, u2 has c-viewer
			if strings.Contains(path, "/users/u1/") {
				if err := json.NewEncoder(w).Encode([]Role{{ID: "cr1", Name: "c-admin"}}); err != nil {
					return
				}
				return
			}
			if strings.Contains(path, "/users/u2/") {
				if err := json.NewEncoder(w).Encode([]Role{{ID: "cr2", Name: "c-viewer"}}); err != nil {
					return
				}
				return
			}
			if err := json.NewEncoder(w).Encode([]Role{}); err != nil {
				return
			}
			return
		}

		http.NotFound(w, r)
	})

	ts := httptest.NewServer(handler)
	cleanup := func() { ts.Close() }
	return ts, cleanup
}

func TestAdminClient_AuthenticateAndRefresh(t *testing.T) {
	ts, done := newMockKeycloakServer(t)
	defer done()

	cfg := KeycloakConfig{
		ServerURL:     ts.URL,
		Realm:         "r",
		ClientID:      "client",
		ClientSecret:  "secret",
		AdminUsername: "admin",
		AdminPassword: "admin",
	}

	c := NewAdminClient(cfg)
	c.httpClient = ts.Client()

	ctx := context.Background()

	// Authenticate should succeed
	err := c.Authenticate(ctx)
	require.NoError(t, err)

	// AccessToken should immediately trigger refresh (expires_in=1 with -10s buffer)
	tok, err := c.AccessToken(ctx)
	require.NoError(t, err)
	assert.Equal(t, "at2", tok)

	// Subsequent call should reuse cached valid token
	tok2, err := c.AccessToken(ctx)
	require.NoError(t, err)
	assert.Equal(t, "at2", tok2)
}

func TestAdminClient_ListUsersAndGetUser(t *testing.T) {
	ts, done := newMockKeycloakServer(t)
	defer done()

	cfg := KeycloakConfig{
		ServerURL:     ts.URL,
		Realm:         "r",
		ClientID:      "client",
		AdminUsername: "admin",
		AdminPassword: "admin",
	}
	c := NewAdminClient(cfg)
	c.httpClient = ts.Client()
	ctx := context.Background()

	require.NoError(t, c.Authenticate(ctx))

	// List all users
	list, err := c.ListUsers(ctx, 0, 0, "")
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "alice", list[0].Username)

	// Filtered search
	list2, err := c.ListUsers(ctx, 0, 0, "bob")
	require.NoError(t, err)
	require.Len(t, list2, 1)
	assert.Equal(t, "bob", list2[0].Username)

	// Get user by ID
	u, err := c.GetUser(ctx, "u1")
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", u.Email)
}

func TestAdminClient_RolesAndUsersByRole(t *testing.T) {
	ts, done := newMockKeycloakServer(t)
	defer done()

	cfg := KeycloakConfig{
		ServerURL:     ts.URL,
		Realm:         "r",
		ClientID:      "client",
		AdminUsername: "admin",
		AdminPassword: "admin",
	}
	c := NewAdminClient(cfg)
	c.httpClient = ts.Client()
	ctx := context.Background()

	require.NoError(t, c.Authenticate(ctx))

	rs, err := c.ListRealmRoles(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(rs), 2)

	ru, err := c.ListRoleUsers(ctx, "admin", 0, 0)
	require.NoError(t, err)
	require.Len(t, ru, 1)
	assert.Equal(t, "alice", ru[0].Username)

	has, err := c.UserHasRealmRole(ctx, "u1", "admin")
	require.NoError(t, err)
	assert.True(t, has)

	has2, err := c.UserHasRealmRole(ctx, "u2", "admin")
	require.NoError(t, err)
	assert.False(t, has2)
}

func TestAdminClient_ClientRoleHelpers(t *testing.T) {
	ts, done := newMockKeycloakServer(t)
	defer done()

	cfg := KeycloakConfig{
		ServerURL:     ts.URL,
		Realm:         "r",
		ClientID:      "client",
		ClientSecret:  "secret",
		AdminUsername: "admin",
		AdminPassword: "admin",
	}
	c := NewAdminClient(cfg)
	c.httpClient = ts.Client()
	ctx := context.Background()

	// Authenticate via service account mode
	require.NoError(t, c.AuthenticateClientCredentials(ctx))

	// List client roles
	cr, err := c.ListClientRoles(ctx, "client")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cr), 2)

	// Users in a client role
	cu, err := c.ListClientRoleUsers(ctx, "client", "c-admin", 0, 10)
	require.NoError(t, err)
	require.Len(t, cu, 1)
	assert.Equal(t, "alice", cu[0].Username)

	// Check membership
	has, err := c.UserHasClientRole(ctx, "u1", "client", "c-admin")
	require.NoError(t, err)
	assert.True(t, has)

	has2, err := c.UserHasClientRole(ctx, "u2", "client", "c-admin")
	require.NoError(t, err)
	assert.False(t, has2)
}

func TestAdminClient_ErrorFlows(t *testing.T) {
	// Server that returns 400 for users to exercise error paths
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/protocol/openid-connect/token"):
			_ = r.ParseForm()
			// Only password grant ok
			if r.PostFormValue("grant_type") == "password" {
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "refresh_token": "rt", "expires_in": 60})
				return
			}
			http.Error(w, "bad grant", http.StatusBadRequest)
			return
		case strings.HasSuffix(r.URL.Path, "/admin/realms/r/users"):
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		case strings.HasSuffix(r.URL.Path, "/admin/realms/r/roles"):
			http.Error(w, "no", http.StatusInternalServerError)
			return
		case strings.Contains(r.URL.Path, "/admin/realms/r/users/") && strings.HasSuffix(r.URL.Path, "/role-mappings/realm"):
			http.Error(w, "no", http.StatusBadRequest)
			return
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	cfg := KeycloakConfig{ServerURL: ts.URL, Realm: "r", ClientID: "c", AdminUsername: "admin", AdminPassword: "admin"}
	c := NewAdminClient(cfg)
	c.httpClient = ts.Client()
	ctx := context.Background()

	require.NoError(t, c.Authenticate(ctx))

	_, err := c.ListUsers(ctx, 0, 0, "")
	assert.Error(t, err)

	_, err = c.ListRealmRoles(ctx)
	assert.Error(t, err)

	// Force refresh without refresh token
	c.mu.Lock()
	c.refreshToken = ""
	c.mu.Unlock()
	err = c.Refresh(ctx)
	assert.Error(t, err)
}
