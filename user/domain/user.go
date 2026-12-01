package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Role is what a user may do. One user can hold several roles.
type Role string

const (
	RoleCreator  Role = "creator"
	RoleViewer   Role = "viewer"
	RoleReviewer Role = "reviewer"
)

func (r Role) IsValid() bool {
	switch r {
	case RoleCreator, RoleViewer, RoleReviewer:
		return true
	default:
		return false
	}
}

// User is a person using REL. Identity (login) is handled by an external
// identity provider; IdentityID is the provider's subject id for this user.
type User struct {
	ID         string `json:"id" bson:"id"`
	IdentityID string `json:"identityId" bson:"identityId"`
	Name       string `json:"name" bson:"name"`
	Email      string `json:"email" bson:"email"`
	Roles      []Role `json:"roles" bson:"roles"`
	CreatedAt  int64  `json:"createdAt" bson:"createdAt"`
}

func (u *User) Validate() error {
	if u.ID == "" {
		return errors.New("user: id is required")
	}
	if u.IdentityID == "" {
		return fmt.Errorf("user %s: identity id is required", u.ID)
	}
	if strings.TrimSpace(u.Name) == "" {
		return fmt.Errorf("user %s: name is required", u.ID)
	}
	if !looksLikeEmail(u.Email) {
		return fmt.Errorf("user %s: email %q is not valid", u.ID, u.Email)
	}
	if len(u.Roles) == 0 {
		return fmt.Errorf("user %s: at least one role is required", u.ID)
	}
	seen := make(map[Role]bool, len(u.Roles))
	for _, r := range u.Roles {
		if !r.IsValid() {
			return fmt.Errorf("user %s: unknown role %q", u.ID, r)
		}
		if seen[r] {
			return fmt.Errorf("user %s: role %s appears more than once", u.ID, r)
		}
		seen[r] = true
	}
	return nil
}

// looksLikeEmail is a minimal shape check; the identity provider owns real
// email verification.
func looksLikeEmail(s string) bool {
	at := strings.Index(s, "@")
	return at > 0 && at < len(s)-1 && !strings.ContainsAny(s, " \t") && strings.Count(s, "@") == 1
}

func (u *User) HasRole(r Role) bool { return slices.Contains(u.Roles, r) }

// GrantRole returns a new copy of the user with role added; u itself is not
// modified. Granting a role the user already has returns an unchanged copy.
func GrantRole(u *User, r Role) (*User, error) {
	if u == nil {
		return nil, fmt.Errorf("grant role: user is required")
	}
	if !r.IsValid() {
		return nil, fmt.Errorf("user %s: unknown role %q", u.ID, r)
	}
	next := *u
	next.Roles = slices.Clone(u.Roles)
	if !u.HasRole(r) {
		next.Roles = append(next.Roles, r)
	}
	return &next, nil
}

// RevokeRole returns a new copy of the user with role removed; u itself is not
// modified. A user must keep at least one role, and the last reviewer cannot
// lose the reviewer role: reviewerCount is the number of users who currently
// hold it.
func RevokeRole(u *User, r Role, reviewerCount int) (*User, error) {
	if u == nil {
		return nil, fmt.Errorf("revoke role: user is required")
	}
	if !u.HasRole(r) {
		return nil, fmt.Errorf("user %s does not have role %s", u.ID, r)
	}
	if len(u.Roles) == 1 {
		return nil, fmt.Errorf("user %s: cannot remove their only role", u.ID)
	}
	if r == RoleReviewer && reviewerCount <= 1 {
		return nil, fmt.Errorf("user %s is the last reviewer; at least one reviewer must remain", u.ID)
	}
	next := *u
	next.Roles = slices.DeleteFunc(slices.Clone(u.Roles), func(x Role) bool { return x == r })
	return &next, nil
}
