package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// AuditRecord is the response view of an audit record. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type AuditRecord struct {
	jsondoc.Facade
}

// NewAuditRecord wraps the JSON document b as an AuditRecord.
func NewAuditRecord(b []byte) AuditRecord {
	return AuditRecord{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (a AuditRecord) ID() string {
	return a.Get("id").String()
}

// Type returns the "type" property.
func (a AuditRecord) Type() string {
	return a.Get("type").String()
}

// Activity returns the "activity" property.
func (a AuditRecord) Activity() string {
	return a.Get("activity").String()
}

// User returns the "user" property.
func (a AuditRecord) User() string {
	return a.Get("user").String()
}

// Application returns the "application" property.
func (a AuditRecord) Application() string {
	return a.Get("application").String()
}

// Time returns the "time" property.
func (a AuditRecord) Time() time.Time {
	return a.Get("time").Time()
}

// CreationTime returns the "creationTime" property.
func (a AuditRecord) CreationTime() time.Time {
	return a.Get("creationTime").Time()
}

// Self returns the "self" property.
func (a AuditRecord) Self() string {
	return a.Get("self").String()
}
