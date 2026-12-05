package model

// UserRoleReference is a reference to a role, for example the role of a user.
type UserRoleReference struct {
	Self string   `json:"self,omitempty"`
	Role UserRole `json:"role"`
}

// UserRole is a user role.
type UserRole struct {
	Self string `json:"self,omitempty"`
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// UserRoleReferenceCollection is a list of references to roles.
type UserRoleReferenceCollection struct {
	Self       string              `json:"self,omitempty"`
	References []UserRoleReference `json:"references,omitempty"`
}

// UserRoleCollection is the response of a role list.
type UserRoleCollection struct {
	*BaseResponse

	Roles []UserRole `json:"roles"`
}
