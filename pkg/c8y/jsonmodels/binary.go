package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Binary is the response view of a binary of the inventory repository. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Binary struct {
	jsondoc.Facade
}

// NewBinary wraps the JSON document b as a Binary.
func NewBinary(b []byte) Binary {
	return Binary{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (b Binary) ID() string {
	return b.Get("id").String()
}

// Name returns the "name" property.
func (b Binary) Name() string {
	return b.Get("name").String()
}

// Type returns the "type" property.
func (b Binary) Type() string {
	return b.Get("type").String()
}

// Self returns the "self" property.
func (b Binary) Self() string {
	return b.Get("self").String()
}

// CreationTime returns the "creationTime" property.
func (b Binary) CreationTime() time.Time {
	return b.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (b Binary) LastUpdated() time.Time {
	return b.Get("lastUpdated").Time()
}

// Length returns the "length" property.
func (b Binary) Length() int64 {
	return b.Get("length").Int()
}
