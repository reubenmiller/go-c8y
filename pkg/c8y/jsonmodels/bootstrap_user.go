package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// BootstrapUser is the response view of the bootstrap user of a microservice. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type BootstrapUser struct {
	jsondoc.JSONDoc
}

// NewBootstrapUser wraps the JSON document b as a BootstrapUser.
func NewBootstrapUser(b []byte) BootstrapUser {
	return BootstrapUser{jsondoc.New(b)}
}

// Username returns the username of the bootstrap user
func (u BootstrapUser) Username() string {
	return u.Get("name").String()
}

// Password returns the password of the bootstrap user
func (u BootstrapUser) Password() string {
	return u.Get("password").String()
}

// Tenant returns the tenant of the bootstrap user
func (u BootstrapUser) Tenant() string {
	return u.Get("tenant").String()
}
