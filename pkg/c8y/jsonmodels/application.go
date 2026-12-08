package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Application is the response view of an application. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Application struct {
	jsondoc.Facade
}

// NewApplication wraps the JSON document b as an Application.
func NewApplication(b []byte) Application {
	return Application{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (a Application) ID() string {
	return a.Get("id").String()
}

// Name returns the "name" property.
func (a Application) Name() string {
	return a.Get("name").String()
}

// Key returns the "key" property.
func (a Application) Key() string {
	return a.Get("key").String()
}

// Type returns the "type" property.
func (a Application) Type() types.ApplicationType {
	return types.ApplicationType(a.Get("type").String())
}

// Availability returns the "availability" property.
func (a Application) Availability() string {
	return a.Get("availability").String()
}

// Self returns the "self" property.
func (a Application) Self() string {
	return a.Get("self").String()
}

// CreationTime returns the "creationTime" property.
func (a Application) CreationTime() time.Time {
	return a.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (a Application) LastUpdated() time.Time {
	return a.Get("lastUpdated").Time()
}

// ContextPath is the path under which a hosted application is served
// (/apps/<contextPath>).
func (a Application) ContextPath() string {
	return a.Get("contextPath").String()
}

// OwnerTenantID is the id of the tenant which owns the application.
func (a Application) OwnerTenantID() string {
	return a.Get("owner.tenant.id").String()
}
