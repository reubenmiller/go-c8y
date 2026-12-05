package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Role is the response view of a user role. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Role struct {
	jsondoc.Facade
}

// NewRole wraps the JSON document b as a Role.
func NewRole(b []byte) Role {
	return Role{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (r Role) ID() string {
	return r.Get("id").String()
}

// Name returns the "name" property.
func (r Role) Name() string {
	return r.Get("name").String()
}

// Self returns the "self" property.
func (r Role) Self() string {
	return r.Get("self").String()
}
