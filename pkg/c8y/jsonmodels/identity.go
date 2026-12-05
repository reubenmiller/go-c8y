package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Identity is the response view of an external id. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Identity struct {
	jsondoc.Facade
}

// NewIdentity wraps the JSON document b as an Identity.
func NewIdentity(b []byte) Identity {
	return Identity{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ExternalID returns the "externalId" property.
func (i Identity) ExternalID() string {
	return i.Get("externalId").String()
}

// Type returns the "type" property.
func (i Identity) Type() string {
	return i.Get("type").String()
}

// Self returns the "self" property.
func (i Identity) Self() string {
	return i.Get("self").String()
}

// ManagedObjectID returns the "managedObject.id" property.
func (i Identity) ManagedObjectID() string {
	return i.Get("managedObject.id").String()
}

// ManagedObjectSelf returns the "managedObject.self" property.
func (i Identity) ManagedObjectSelf() string {
	return i.Get("managedObject.self").String()
}
