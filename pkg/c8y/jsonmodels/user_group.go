package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// UserGroup is the response view of a user group. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type UserGroup struct {
	jsondoc.Facade
}

// NewUserGroup wraps the JSON document b as an UserGroup.
func NewUserGroup(b []byte) UserGroup {
	return UserGroup{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (g UserGroup) ID() string {
	return g.Get("id").String()
}

// Name returns the "name" property.
func (g UserGroup) Name() string {
	return g.Get("name").String()
}

// Self returns the "self" property.
func (g UserGroup) Self() string {
	return g.Get("self").String()
}
