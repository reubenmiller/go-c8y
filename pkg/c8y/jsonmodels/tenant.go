package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Tenant is the response view of a tenant. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Tenant struct {
	jsondoc.Facade
}

// NewTenant wraps the JSON document b as a Tenant.
func NewTenant(b []byte) Tenant {
	return Tenant{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (t Tenant) ID() string {
	return t.Get("id").String()
}

// Name returns the "name" property.
func (t Tenant) Name() string {
	return t.Get("name").String()
}

// Domain returns the "domain" property.
func (t Tenant) Domain() string {
	return t.Get("domain").String()
}

// Company is the company name of the tenant.
func (t Tenant) Company() string {
	return t.Get("company").String()
}

// Self returns the "self" property.
func (t Tenant) Self() string {
	return t.Get("self").String()
}

// CreationTime returns the "creationTime" property.
func (t Tenant) CreationTime() time.Time {
	return t.Get("creationTime").Time()
}

// CurrentTenant is the response view of the current tenant. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type CurrentTenant struct {
	jsondoc.Facade
}

// NewCurrentTenant wraps the JSON document b as a CurrentTenant.
func NewCurrentTenant(b []byte) CurrentTenant {
	return CurrentTenant{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (t CurrentTenant) ID() string {
	return t.Get("id").String()
}

// Name returns the "name" property.
func (t CurrentTenant) Name() string {
	return t.Get("name").String()
}

// DomainName returns the "domainName" property.
func (t CurrentTenant) DomainName() string {
	return t.Get("domainName").String()
}

// Self returns the "self" property.
func (t CurrentTenant) Self() string {
	return t.Get("self").String()
}

// CreationTime returns the "creationTime" property.
func (t CurrentTenant) CreationTime() time.Time {
	return t.Get("creationTime").Time()
}
