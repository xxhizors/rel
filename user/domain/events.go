package domain

// Domain events published by the user service.

// UserRegistered: a new user was created.
type UserRegistered struct {
	UserID       string `json:"userId"`
	Roles        []Role `json:"roles"`
	RegisteredAt int64  `json:"registeredAt"`
}

// RoleGranted: a user gained a role.
type RoleGranted struct {
	UserID    string `json:"userId"`
	Role      Role   `json:"role"`
	GrantedBy string `json:"grantedBy"`
	At        int64  `json:"at"`
}

// RoleRevoked: a user lost a role.
type RoleRevoked struct {
	UserID    string `json:"userId"`
	Role      Role   `json:"role"`
	RevokedBy string `json:"revokedBy"`
	At        int64  `json:"at"`
}
