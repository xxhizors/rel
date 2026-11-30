package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"go.uber.org/zap"
)

// AdminClient provides minimal Keycloak Admin REST operations needed by the app.
type AdminClient struct {
	cfg        KeycloakConfig
	httpClient *http.Client

	mu           sync.RWMutex
	accessToken  string
	refreshToken string
	expiry       time.Time
	authMode     string // "password" or "client_credentials"
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	ExpiresIn        int    `json:"expires_in"`
	RefreshExpiresIn int    `json:"refresh_expires_in"`
	RefreshToken     string `json:"refresh_token"`
	TokenType        string `json:"token_type"`
	Scope            string `json:"scope"`
}

// User is a subset of Keycloak user representation
type User struct {
	ID            string              `json:"id"`
	Username      string              `json:"username"`
	Email         string              `json:"email"`
	FirstName     string              `json:"firstName"`
	LastName      string              `json:"lastName"`
	Enabled       bool                `json:"enabled"`
	EmailVerified bool                `json:"emailVerified"`
	Attributes    map[string][]string `json:"attributes,omitempty"`
}

// Role is a realm role representation
type Role struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Composite   bool   `json:"composite"`
	ClientRole  bool   `json:"clientRole"`
	ContainerID string `json:"containerId"`
}

// Client is a minimal Keycloak client representation
type Client struct {
	ID       string `json:"id"`
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
}

// NewAdminClient constructs a new AdminClient.
func NewAdminClient(cfg KeycloakConfig) *AdminClient {
	return &AdminClient{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *AdminClient) tokenURL() string {
	return fmt.Sprintf("%s/realms/%s/protocol/openid-connect/token", c.cfg.ServerURL, c.cfg.Realm)
}

func (c *AdminClient) adminBaseURL() string {
	return fmt.Sprintf("%s/admin/realms/%s", c.cfg.ServerURL, c.cfg.Realm)
}

// Authenticate obtains an admin access token via password grant and stores refresh token.
func (c *AdminClient) Authenticate(ctx context.Context) error {
	return c.AuthenticateWithPassword(ctx, c.cfg.AdminUsername, c.cfg.AdminPassword)
}

// AuthenticateWithPassword performs the Resource Owner Password Credentials grant.
// Matches curl semantics:
//
//	grant_type=password&client_id=...&client_secret=...&username=...&password=...
func (c *AdminClient) AuthenticateWithPassword(ctx context.Context, username, password string) error {
	data := url.Values{}
	data.Set("grant_type", "password")
	data.Set("client_id", c.cfg.ClientID)
	if c.cfg.ClientSecret != "" {
		data.Set("client_secret", c.cfg.ClientSecret)
	}
	data.Set("username", username)
	data.Set("password", password)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL(), strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create auth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to authenticate to keycloak: %w", err)
	}

	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("keycloak auth failed with status: %d", resp.StatusCode)
	}

	var tok tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return fmt.Errorf("failed to decode token response: %w", err)
	}

	c.mu.Lock()
	c.accessToken = tok.AccessToken
	c.refreshToken = tok.RefreshToken
	c.expiry = time.Now().Add(time.Duration(tok.ExpiresIn-10) * time.Second) // small buffer
	c.authMode = "password"
	c.mu.Unlock()
	return nil
}

// AuthenticateClientCredentials obtains an admin token using the client credentials grant
// (requires a confidential client with Service Accounts enabled and appropriate roles).
func (c *AdminClient) AuthenticateClientCredentials(ctx context.Context) error {
	data := url.Values{}
	data.Set("grant_type", "client_credentials")
	data.Set("client_id", c.cfg.ClientID)
	if c.cfg.ClientSecret == "" {
		return fmt.Errorf("client secret required for client_credentials grant")
	}
	data.Set("client_secret", c.cfg.ClientSecret)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL(), strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create client_credentials request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to authenticate (client_credentials): %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("keycloak client_credentials failed with status: %d", resp.StatusCode)
	}

	var tok tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return fmt.Errorf("failed to decode token response: %w", err)
	}

	c.mu.Lock()
	c.accessToken = tok.AccessToken
	c.refreshToken = "" // service accounts typically don't return refresh tokens
	c.expiry = time.Now().Add(time.Duration(tok.ExpiresIn-10) * time.Second)
	c.authMode = "client_credentials"
	c.mu.Unlock()
	return nil
}

// Refresh uses the stored refresh token to get a new access token.
func (c *AdminClient) Refresh(ctx context.Context) error {
	c.mu.RLock()
	rt := c.refreshToken
	c.mu.RUnlock()
	if rt == "" {
		return fmt.Errorf("no refresh token available; call Authenticate first")
	}

	data := url.Values{}
	data.Set("grant_type", "refresh_token")
	data.Set("client_id", c.cfg.ClientID)
	if c.cfg.ClientSecret != "" {
		data.Set("client_secret", c.cfg.ClientSecret)
	}
	data.Set("refresh_token", rt)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL(), strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create refresh request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to refresh token: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("keycloak refresh failed with status: %d", resp.StatusCode)
	}

	var tok tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return fmt.Errorf("failed to decode refresh response: %w", err)
	}

	c.mu.Lock()
	c.accessToken = tok.AccessToken
	c.refreshToken = tok.RefreshToken
	c.expiry = time.Now().Add(time.Duration(tok.ExpiresIn-10) * time.Second)
	c.mu.Unlock()
	return nil
}

// AccessToken returns the current access token if valid; otherwise attempts refresh/auth.
func (c *AdminClient) AccessToken(ctx context.Context) (string, error) {
	c.mu.RLock()
	token := c.accessToken
	exp := c.expiry
	c.mu.RUnlock()

	if token != "" && time.Now().Before(exp) {
		return token, nil
	}

	// Try refresh first; if that fails, authenticate using the last auth mode
	if err := c.Refresh(ctx); err != nil {
		// Fall back to whichever auth mode was used, or prefer client_credentials if secret is configured
		c.mu.RLock()
		mode := c.authMode
		c.mu.RUnlock()
		var aerr error
		switch mode {
		case "client_credentials":
			aerr = c.AuthenticateClientCredentials(ctx)
		case "password":
			aerr = c.Authenticate(ctx)
		default:
			if c.cfg.ClientSecret != "" {
				aerr = c.AuthenticateClientCredentials(ctx)
			} else {
				aerr = c.Authenticate(ctx)
			}
		}
		if aerr != nil {
			return "", aerr
		}
	}

	c.mu.RLock()
	token = c.accessToken
	c.mu.RUnlock()
	if token == "" {
		return "", fmt.Errorf("no access token available")
	}
	return token, nil
}

// ListUsers returns a page of realm users, optionally filtered by search string.
func (c *AdminClient) ListUsers(ctx context.Context, first, max int, search string) ([]User, error) {
	token, err := c.AccessToken(ctx)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse(c.adminBaseURL() + "/users")
	q := u.Query()
	if first > 0 {
		q.Set("first", strconv.Itoa(first))
	}
	if max > 0 {
		q.Set("max", strconv.Itoa(max))
	}
	if strings.TrimSpace(search) != "" {
		q.Set("search", search)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create users request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list users failed with status: %d", resp.StatusCode)
	}

	var users []User
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		return nil, fmt.Errorf("failed to decode users: %w", err)
	}
	return users, nil
}

// GetUser fetches user details by ID.
func (c *AdminClient) GetUser(ctx context.Context, userID string) (*User, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("userID is required")
	}
	token, err := c.AccessToken(ctx)
	if err != nil {
		return nil, err
	}

	urlStr := fmt.Sprintf("%s/users/%s", c.adminBaseURL(), userID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create user request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get user failed with status: %d", resp.StatusCode)
	}

	var u User
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return nil, fmt.Errorf("failed to decode user: %w", err)
	}
	return &u, nil
}

// ListRealmRoles returns all realm roles (paginated is not supported by KC API at time of writing).
func (c *AdminClient) ListRealmRoles(ctx context.Context) ([]Role, error) {
	token, err := c.AccessToken(ctx)
	if err != nil {
		return nil, err
	}

	urlStr := c.adminBaseURL() + "/roles"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create roles request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list roles: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list roles failed with status: %d", resp.StatusCode)
	}

	var roles []Role
	if err := json.NewDecoder(resp.Body).Decode(&roles); err != nil {
		return nil, fmt.Errorf("failed to decode roles: %w", err)
	}
	return roles, nil
}

// ListRoleUsers returns users who have the given realm role.
func (c *AdminClient) ListRoleUsers(ctx context.Context, roleName string, first, max int) ([]User, error) {
	if strings.TrimSpace(roleName) == "" {
		return nil, fmt.Errorf("role name is required")
	}
	token, err := c.AccessToken(ctx)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse(fmt.Sprintf("%s/roles/%s/users", c.adminBaseURL(), url.PathEscape(roleName)))
	q := u.Query()
	if first > 0 {
		q.Set("first", strconv.Itoa(first))
	}
	if max > 0 {
		q.Set("max", strconv.Itoa(max))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create role users request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list users for role: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list users for role failed with status: %d", resp.StatusCode)
	}

	var users []User
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		return nil, fmt.Errorf("failed to decode role users: %w", err)
	}
	return users, nil
}

// UserHasRealmRole checks if a user has the specified realm role.
func (c *AdminClient) UserHasRealmRole(ctx context.Context, userID, roleName string) (bool, error) {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(roleName) == "" {
		return false, fmt.Errorf("userID and roleName are required")
	}
	token, err := c.AccessToken(ctx)
	if err != nil {
		return false, err
	}
	urlStr := fmt.Sprintf("%s/users/%s/role-mappings/realm", c.adminBaseURL(), userID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return false, fmt.Errorf("failed to create user roles request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("failed to get user realm roles: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("get user realm roles failed with status: %d", resp.StatusCode)
	}

	var roles []Role
	if err := json.NewDecoder(resp.Body).Decode(&roles); err != nil {
		return false, fmt.Errorf("failed to decode user roles: %w", err)
	}
	for _, r := range roles {
		if r.Name == roleName {
			return true, nil
		}
	}
	return false, nil
}

// --- Client role helpers ---

// getClientByClientID resolves a client's internal ID from its clientId
func (c *AdminClient) getClientByClientID(ctx context.Context, clientID string) (*Client, error) {
	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("clientID is required")
	}
	token, err := c.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(c.adminBaseURL() + "/clients")
	q := u.Query()
	q.Set("clientId", clientID)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create clients request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get client by clientId: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get client by clientId failed with status: %d", resp.StatusCode)
	}
	var list []Client
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("failed to decode clients: %w", err)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("client not found: %s", clientID)
	}
	return &list[0], nil
}

// ListClientRoles lists roles for a given clientId (external name).
func (c *AdminClient) ListClientRoles(ctx context.Context, clientID string) ([]Role, error) {
	cl, err := c.getClientByClientID(ctx, clientID)
	if err != nil {
		return nil, err
	}
	token, err := c.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	urlStr := fmt.Sprintf("%s/clients/%s/roles", c.adminBaseURL(), cl.ID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create client roles request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list client roles: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list client roles failed with status: %d", resp.StatusCode)
	}
	var roles []Role
	if err := json.NewDecoder(resp.Body).Decode(&roles); err != nil {
		return nil, fmt.Errorf("failed to decode client roles: %w", err)
	}
	return roles, nil
}

// ListClientRoleUsers returns users who have a specific client role.
func (c *AdminClient) ListClientRoleUsers(ctx context.Context, clientID, roleName string, first, max int) ([]User, error) {
	cl, err := c.getClientByClientID(ctx, clientID)
	if err != nil {
		return nil, err
	}
	token, err := c.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(fmt.Sprintf("%s/clients/%s/roles/%s/users", c.adminBaseURL(), cl.ID, url.PathEscape(roleName)))
	q := u.Query()
	if first > 0 {
		q.Set("first", strconv.Itoa(first))
	}
	if max > 0 {
		q.Set("max", strconv.Itoa(max))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create client role users request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list users for client role: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list users for client role failed with status: %d", resp.StatusCode)
	}
	var users []User
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		return nil, fmt.Errorf("failed to decode client role users: %w", err)
	}
	return users, nil
}

// UserHasClientRole checks if a user has a client role.
func (c *AdminClient) UserHasClientRole(ctx context.Context, userID, clientID, roleName string) (bool, error) {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(clientID) == "" || strings.TrimSpace(roleName) == "" {
		return false, fmt.Errorf("userID, clientID and roleName are required")
	}
	cl, err := c.getClientByClientID(ctx, clientID)
	if err != nil {
		return false, err
	}
	token, err := c.AccessToken(ctx)
	if err != nil {
		return false, err
	}
	urlStr := fmt.Sprintf("%s/users/%s/role-mappings/clients/%s", c.adminBaseURL(), userID, cl.ID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return false, fmt.Errorf("failed to create user client roles request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("failed to get user client roles: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("get user client roles failed with status: %d", resp.StatusCode)
	}
	var roles []Role
	if err := json.NewDecoder(resp.Body).Decode(&roles); err != nil {
		return false, fmt.Errorf("failed to decode user client roles: %w", err)
	}
	for _, r := range roles {
		if r.Name == roleName {
			return true, nil
		}
	}
	return false, nil
}
