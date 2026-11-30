package auth

import (
	"context"
	"fmt"

	"github.com/xxhizors/rel/pkg/filter"
	"github.com/xxhizors/rel/pkg/lib"
)

type OpaResult struct {
	Allow      bool            `json:"allow"`
	Conditions []filter.Filter `json:"conditions"`
	Reason     string          `json:"reason"`
}

type Resource struct {
	Type    string `json:"type"`
	Action  string `json:"action"`
	Account string `json:"account"`
}

type OpaAuthorizationInput struct {
	AccessToken string    `json:"access_token"`
	Resource    *Resource `json:"resource"`
}

type BaseAuthService interface {
	ValidateToken(token string) (*Claims, error)
	GenerateToken(user *User) (string, error)
	CheckAllowedAndGetConditions(input *OpaAuthorizationInput) (*OpaResult, error)
}

type UserState string

const (
	UserStateActive  UserState = "active"
	UserStateBlocked UserState = "blocked"
	UserStatePending UserState = "pending"
)

type PermissionType string

const (
	PermissionTypeRead  PermissionType = "read"
	PermissionTypeWrite PermissionType = "write"
	PermissionTypeAdmin PermissionType = "all"
)

type Permission struct {
	ID             string         `json:"id" bson:"id"`
	Name           string         `json:"name,omitempty" bson:"name,omitempty"`
	PermissionType PermissionType `json:"permissionType,omitempty" bson:"permissionType,omitempty"`
	Module         string         `json:"module,omitempty" bson:"module,omitempty"`
	Resource       string         `json:"resource,omitempty" bson:"resource,omitempty"`
	Action         string         `json:"action,omitempty" bson:"action,omitempty"`
}

func (p *Permission) GetID() string {
	return fmt.Sprintf("M=%s:R=%s:A=%s:P=%s", p.Module, p.Resource, p.Action, p.PermissionType)
}

func (p *Permission) Validate(ctx context.Context) error {
	if lib.IsBlank(p.Module) {
		return fmt.Errorf("module is required")
	}
	if lib.IsBlank(p.Resource) && !lib.IsBlank(p.Action) {
		return fmt.Errorf("resource is required for action %s", p.Action)
	}
	if lib.IsBlank(string(p.PermissionType)) {
		return fmt.Errorf("permission type is required")
	}
	return nil
}

type User struct {
	DbId                    string        `json:"-" bson:"_id,omitempty"`
	ID                      string        `json:"id" bson:"id"`
	Name                    string        `json:"name,omitempty" bson:"name,omitempty"`
	Email                   string        `json:"email,omitempty" bson:"email,omitempty"`
	Phone                   string        `json:"phone,omitempty" bson:"phone,omitempty"`
	Password                string        `json:"password,omitempty" bson:"password,omitempty"`
	Role                    *Role         `json:"role,omitempty" bson:"role,omitempty"`
	Permissions             []*Permission `json:"permissions,omitempty" bson:"permissions,omitempty"`
	State                   UserState     `json:"state,omitempty" bson:"state,omitempty"`
	VerificationToken       string        `json:"token,omitempty" bson:"token,omitempty"`
	VerificationTokenExpiry int64         `json:"token_expiry,omitempty" bson:"token_expiry,omitempty"`
}

type Role struct {
	DbId        string        `json:"-" bson:"_id,omitempty"`
	ID          string        `json:"id" bson:"id"`
	Name        string        `json:"name,omitempty" bson:"name,omitempty"`
	Permissions []*Permission `json:"permissions,omitempty" bson:"permissions,omitempty"`
}

func (r *Role) IsEmpty() bool {
	return r == nil || (lib.IsBlank(r.ID) || len(r.Permissions) == 0)
}

func (u *User) IsEmpty() bool {
	return u == nil || (lib.IsBlank(u.ID) && lib.IsBlank(u.Email))
}
