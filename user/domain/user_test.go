package domain

import (
	"slices"
	"testing"
)

func validUser() *User {
	return &User{ID: "u1", IdentityID: "kc-123", Name: "Asha", Email: "asha@example.com", Roles: []Role{RoleViewer}, CreatedAt: 1}
}

func TestUserValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*User)
		wantErr bool
	}{
		{"valid", func(*User) {}, false},
		{"several roles", func(u *User) { u.Roles = []Role{RoleCreator, RoleReviewer} }, false},
		{"missing id", func(u *User) { u.ID = "" }, true},
		{"missing identity id", func(u *User) { u.IdentityID = "" }, true},
		{"blank name", func(u *User) { u.Name = " " }, true},
		{"email without @", func(u *User) { u.Email = "asha.example.com" }, true},
		{"email ending in @", func(u *User) { u.Email = "asha@" }, true},
		{"email with two @", func(u *User) { u.Email = "a@b@c" }, true},
		{"email with space", func(u *User) { u.Email = "as ha@example.com" }, true},
		{"no roles", func(u *User) { u.Roles = nil }, true},
		{"unknown role", func(u *User) { u.Roles = []Role{"admin"} }, true},
		{"duplicate role", func(u *User) { u.Roles = []Role{RoleViewer, RoleViewer} }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := validUser()
			tt.mutate(u)
			if err := u.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGrantRole(t *testing.T) {
	u := validUser()
	got, err := GrantRole(u, RoleReviewer)
	if err != nil || !got.HasRole(RoleReviewer) || !got.HasRole(RoleViewer) {
		t.Fatalf("grant reviewer: %v %+v", err, got)
	}
	if u.HasRole(RoleReviewer) {
		t.Fatal("GrantRole must not modify its input")
	}
	again, err := GrantRole(got, RoleReviewer)
	if err != nil || len(again.Roles) != 2 {
		t.Fatalf("granting an existing role should be a no-op: %v %+v", err, again)
	}
	if _, err := GrantRole(u, "admin"); err == nil {
		t.Fatal("unknown role must be rejected")
	}
}

func TestRevokeRole(t *testing.T) {
	reviewer := validUser()
	reviewer.Roles = []Role{RoleCreator, RoleReviewer}
	tests := []struct {
		name          string
		user          *User
		role          Role
		reviewerCount int
		wantErr       bool
		wantRoles     []Role
	}{
		{"revoke one of several", reviewer, RoleCreator, 1, false, []Role{RoleReviewer}},
		{"revoke reviewer when others remain", reviewer, RoleReviewer, 2, false, []Role{RoleCreator}},
		{"cannot revoke the last reviewer", reviewer, RoleReviewer, 1, true, nil},
		{"cannot revoke the only role", validUser(), RoleViewer, 1, true, nil},
		{"role not held", validUser(), RoleCreator, 1, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := slices.Clone(tt.user.Roles)
			got, err := RevokeRole(tt.user, tt.role, tt.reviewerCount)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(tt.user.Roles, before) {
				t.Fatal("RevokeRole must not modify its input")
			}
			if err == nil && !slices.Equal(got.Roles, tt.wantRoles) {
				t.Fatalf("roles = %v, want %v", got.Roles, tt.wantRoles)
			}
		})
	}
}
