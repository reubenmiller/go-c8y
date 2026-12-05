package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// ManagedObjectUser is the response view of the user of a managed object. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type ManagedObjectUser struct {
	jsondoc.Facade
}

// NewManagedObjectUser wraps the JSON document b as a ManagedObjectUser.
func NewManagedObjectUser(b []byte) ManagedObjectUser {
	return ManagedObjectUser{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Username returns the username of the device's owner.
func (m ManagedObjectUser) Username() string {
	return m.Get("userName").String()
}

// Enabled reports whether the device owner's account is enabled.
func (m ManagedObjectUser) Enabled() bool {
	return m.Get("enabled").Bool()
}

// Self returns the self link of this resource.
func (m ManagedObjectUser) Self() string {
	return m.Get("self").String()
}
