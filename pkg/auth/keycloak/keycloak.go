package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/xxhizors/rel/pkg/auth"
	"github.com/xxhizors/rel/pkg/log"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

type KeycloakClient struct {
	config       KeycloakConfig
	httpClient   *http.Client
	oauth2Config *oauth2.Config
}

type KeycloakUser struct {
	ID              string                 `json:"id"`
	Username        string                 `json:"username"`
	Email           string                 `json:"email"`
	FirstName       string                 `json:"firstName"`
	LastName        string                 `json:"lastName"`
	Enabled         bool                   `json:"enabled"`
	EmailVerified   bool                   `json:"emailVerified"`
	Attributes      map[string][]string    `json:"attributes,omitempty"`
	Groups          []string               `json:"groups,omitempty"`
	RealmRoles      []string               `json:"realmRoles,omitempty"`
	ClientRoles     map[string][]string    `json:"clientRoles,omitempty"`
	RequiredActions []string               `json:"requiredActions,omitempty"`
	Access          map[string]interface{} `json:"access,omitempty"`
}

type TokenResponse struct {
	AccessToken      string `json:"access_token"`
	ExpiresIn        int    `json:"expires_in"`
	RefreshExpiresIn int    `json:"refresh_expires_in"`
	RefreshToken     string `json:"refresh_token"`
	TokenType        string `json:"token_type"`
	Scope            string `json:"scope"`
}

type IntrospectResponse struct {
	Active         bool     `json:"active"`
	Exp            int64    `json:"exp"`
	Iat            int64    `json:"iat"`
	Jti            string   `json:"jti"`
	Iss            string   `json:"iss"`
	Aud            string   `json:"aud"`
	Sub            string   `json:"sub"`
	Typ            string   `json:"typ"`
	AuthTime       int64    `json:"auth_time"`
	SessionState   string   `json:"session_state"`
	Acr            string   `json:"acr"`
	AllowedOrigins []string `json:"allowed-origins"`
	RealmAccess    struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
	ResourceAccess map[string]struct {
		Roles []string `json:"roles"`
	} `json:"resource_access"`
	Scope             string `json:"scope"`
	Sid               string `json:"sid"`
	EmailVerified     bool   `json:"email_verified"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	GivenName         string `json:"given_name"`
	FamilyName        string `json:"family_name"`
	Email             string `json:"email"`
}

func NewKeycloakClient(config KeycloakConfig) *KeycloakClient {
	oauth2Config := &oauth2.Config{
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		Endpoint: oauth2.Endpoint{
			TokenURL: fmt.Sprintf("%s/realms/%s/protocol/openid-connect/token", config.ServerURL, config.Realm),
		},
	}

	return &KeycloakClient{
		config:       config,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		oauth2Config: oauth2Config,
	}
}

func (kc *KeycloakClient) ValidateJWTOffline(token string) (*IntrospectResponse, error) {
	// Check if public key is configured
	if kc.config.PublicKey == "" {
		return nil, fmt.Errorf("public key is not configured")
	}

	raw := kc.config.PublicKey
	pemKey := strings.Builder{}
	pemKey.WriteString("-----BEGIN PUBLIC KEY-----\n")
	pemKey.WriteString(raw)
	pemKey.WriteString("\n-----END PUBLIC KEY-----")
	// Parse the RSA256 public key
	publicKey, err := jwt.ParseRSAPublicKeyFromPEM([]byte(pemKey.String()))
	if err != nil {
		return nil, fmt.Errorf("failed to parse RSA256 public key: %w", err)
	}

	// Parse and validate the token
	parsedToken, err := jwt.Parse(token, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return publicKey, nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to validate token: %w", err)
	}

	if !parsedToken.Valid {
		return nil, fmt.Errorf("token is invalid")
	}

	// Extract claims
	claims, ok := parsedToken.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("invalid token claims")
	}

	// Convert claims to IntrospectResponse
	response := &IntrospectResponse{
		Active:            true,
		Sub:               claims["sub"].(string),
		Iss:               claims["iss"].(string),
		Exp:               int64(claims["exp"].(float64)),
		Iat:               int64(claims["iat"].(float64)),
		PreferredUsername: claims["preferred_username"].(string),
		Email:             claims["email"].(string),
		EmailVerified:     claims["email_verified"].(bool),
	}
	return response, nil
}

// ValidateToken validates a Keycloak JWT token by introspecting it
func (kc *KeycloakClient) ValidateToken(ctx context.Context, token string) (*IntrospectResponse, error) {
	introspectURL := fmt.Sprintf("%s/realms/%s/protocol/openid-connect/token/introspect",
		kc.config.ServerURL, kc.config.Realm)

	data := url.Values{}
	data.Set("token", token)
	data.Set("client_id", kc.config.ClientID)
	data.Set("client_secret", kc.config.ClientSecret)

	req, err := http.NewRequest("POST", introspectURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := kc.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to introspect token: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close introspect token response body", zap.Error(closeErr))
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token introspection failed with status: %d", resp.StatusCode)
	}

	var introspectResp IntrospectResponse
	if err := json.NewDecoder(resp.Body).Decode(&introspectResp); err != nil {
		return nil, fmt.Errorf("failed to decode introspection response: %w", err)
	}

	if !introspectResp.Active {
		return nil, fmt.Errorf("token is not active")
	}

	return &introspectResp, nil
}

// GetUserInfo retrieves user information from Keycloak
func (kc *KeycloakClient) GetUserInfo(ctx context.Context, token string) (*KeycloakUser, error) {
	userInfoURL := fmt.Sprintf("%s/realms/%s/protocol/openid-connect/userinfo",
		kc.config.ServerURL, kc.config.Realm)

	req, err := http.NewRequest("GET", userInfoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := kc.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get user info: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close user info response body", zap.Error(closeErr))
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get user info with status: %d", resp.StatusCode)
	}

	var keycloakUser KeycloakUser
	if err := json.NewDecoder(resp.Body).Decode(&keycloakUser); err != nil {
		return nil, fmt.Errorf("failed to decode user info: %w", err)
	}

	return &keycloakUser, nil
}

// SyncUserToLocal syncs a Keycloak user to the local user system
func (kc *KeycloakClient) SyncUserToLocal(keycloakUser *KeycloakUser) (*auth.User, error) {
	localUser := &auth.User{
		ID:    keycloakUser.ID,
		Email: keycloakUser.Email,
		Name:  fmt.Sprintf("%s %s", keycloakUser.FirstName, keycloakUser.LastName),
		State: auth.UserStateActive,
	}

	// Convert Keycloak roles to local permissions
	// TODO: integrate OPA for permissions
	var permissions []*auth.Permission
	for _, role := range keycloakUser.RealmRoles {
		permissions = append(permissions, &auth.Permission{
			ID:             role,
			Name:           role,
			PermissionType: auth.PermissionTypeRead, // Default to read, can be enhanced
		})
	}

	localUser.Permissions = permissions

	return localUser, nil
}
