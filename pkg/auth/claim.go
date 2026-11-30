package auth

import "github.com/golang-jwt/jwt/v5"

type Claims struct {
	UserID   string `json:"user_id"`
	Email    string `json:"email"`
	TenantID string `json:"tenant_id,omitempty"` // Optional tenant ID
	OrgID    string `json:"org_id,omitempty"`    // Optional organization ID
	jwt.RegisteredClaims
}
