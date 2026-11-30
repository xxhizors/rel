package keycloak

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/auth"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
)

// generateKeyPair creates an RSA key pair for testing JWT operations.
func generateKeyPair(t *testing.T) ([]byte, *rsa.PrivateKey) {
	t.Helper()
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	assert.NoError(t, err)

	// Marshal public key in PKIX, ASN.1 DER form
	pkixBytes, err := x509.MarshalPKIXPublicKey(&privKey.PublicKey)
	assert.NoError(t, err)

	// Encode to PEM
	pubPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pkixBytes,
	})
	return pubPEM, privKey
}

func TestValidateJWTOffline_Success(t *testing.T) {
	// Arrange: generate keys and a valid token
	pubPEM, privKey := generateKeyPair(t)
	exp := time.Now().Add(time.Hour).Unix()
	iat := time.Now().Unix()
	claims := jwt.MapClaims{
		"sub":                "user1",
		"iss":                "issuer",
		"exp":                float64(exp),
		"iat":                float64(iat),
		"preferred_username": "user1",
		"email":              "user@example.com",
		"email_verified":     true,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tokenString, err := token.SignedString(privKey)
	assert.NoError(t, err)

	// Act: validate offline using the public key
	cfg := KeycloakConfig{PublicKey: string(pubPEM)}
	kc := NewKeycloakClient(cfg)
	resp, err := kc.ValidateJWTOffline(tokenString)

	// Assert
	assert.NoError(t, err)
	assert.Equal(t, "user1", resp.Sub)
	assert.Equal(t, "issuer", resp.Iss)
	assert.Equal(t, int64(exp), resp.Exp)
	assert.Equal(t, int64(iat), resp.Iat)
	assert.Equal(t, "user@example.com", resp.Email)
	assert.Equal(t, "user1", resp.PreferredUsername)
	assert.True(t, resp.EmailVerified)
}

func TestValidateJWTOffline_InvalidKeyOrToken(t *testing.T) {
	// Invalid public key should error
	cfg := KeycloakConfig{PublicKey: "not-a-key"}
	kc := NewKeycloakClient(cfg)
	_, err := kc.ValidateJWTOffline("invalid-token")
	assert.Error(t, err)
}

func TestValidateToken_Success(t *testing.T) {
	// Prepare a mock introspection server
	expected := IntrospectResponse{
		Active:            true,
		Sub:               "user2",
		Iss:               "issuer2",
		Exp:               time.Now().Add(time.Hour).Unix(),
		Iat:               time.Now().Unix(),
		PreferredUsername: "user2",
		Email:             "foo@bar.com",
		EmailVerified:     false,
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Validate form parameters
		err := r.ParseForm()
		assert.NoError(t, err)
		assert.Equal(t, "dummy-token", r.FormValue("token"))

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(expected); err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}))
	defer ts.Close()

	// Act: hit the mock server
	cfg := KeycloakConfig{
		ServerURL:    ts.URL,
		Realm:        "realm",
		ClientID:     "id",
		ClientSecret: "secret",
	}
	kc := NewKeycloakClient(cfg)
	kc.httpClient = ts.Client()

	resp, err := kc.ValidateToken(context.Background(), "dummy-token")

	// Assert
	assert.NoError(t, err)
	assert.True(t, resp.Active)
	assert.Equal(t, expected.Sub, resp.Sub)
}

func TestValidateToken_InactiveOrError(t *testing.T) {
	// Inactive token scenario
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(IntrospectResponse{Active: false}); err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}))
	defer ts.Close()

	cfg := KeycloakConfig{ServerURL: ts.URL, Realm: "r", ClientID: "", ClientSecret: ""}
	kc := NewKeycloakClient(cfg)
	kc.httpClient = ts.Client()

	_, err := kc.ValidateToken(context.Background(), "tok")
	assert.Error(t, err)
}

func TestGetUserInfo_SuccessAndErrors(t *testing.T) {
	userData := KeycloakUser{
		ID:            "u1",
		Username:      "user1",
		Email:         "u1@example.com",
		FirstName:     "First",
		LastName:      "Last",
		Enabled:       true,
		EmailVerified: true,
		Attributes:    map[string][]string{"attr": {"v1", "v2"}},
	}
	// Successful response
	tsOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer valid-token", auth)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(userData); err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}))
	defer tsOK.Close()

	cfgOK := KeycloakConfig{ServerURL: tsOK.URL, Realm: "r"}
	kcOK := NewKeycloakClient(cfgOK)
	kcOK.httpClient = tsOK.Client()

	u, err := kcOK.GetUserInfo(context.Background(), "valid-token")
	assert.NoError(t, err)
	assert.Equal(t, userData.ID, u.ID)
	assert.Equal(t, userData.Email, u.Email)
	assert.Equal(t, userData.FirstName, u.FirstName)

	// Error status code
	tsErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer tsErr.Close()

	cfgErr := KeycloakConfig{ServerURL: tsErr.URL, Realm: "r"}
	kcErr := NewKeycloakClient(cfgErr)
	kcErr.httpClient = tsErr.Client()

	_, err = kcErr.GetUserInfo(context.Background(), "any")
	assert.Error(t, err)
}

func TestSyncUserToLocal(t *testing.T) {
	kc := NewKeycloakClient(KeycloakConfig{})
	kcUser := &KeycloakUser{
		ID:         "id1",
		Email:      "a@b.com",
		FirstName:  "A",
		LastName:   "B",
		RealmRoles: []string{"role1", "role2"},
	}
	local, err := kc.SyncUserToLocal(kcUser)
	assert.NoError(t, err)
	assert.Equal(t, "id1", local.ID)
	assert.Equal(t, "A B", local.Name)
	assert.Equal(t, auth.UserStateActive, local.State)
	assert.Len(t, local.Permissions, 2)
	assert.Equal(t, "role1", local.Permissions[0].ID)
	assert.Equal(t, auth.PermissionTypeRead, local.Permissions[0].PermissionType)
}
