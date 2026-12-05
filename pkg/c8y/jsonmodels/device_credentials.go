package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// DeviceCredentials is the response view of the credentials of a registered device. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type DeviceCredentials struct {
	jsondoc.Facade
}

// NewDeviceCredentials wraps the JSON document b as a DeviceCredentials.
func NewDeviceCredentials(b []byte) DeviceCredentials {
	return DeviceCredentials{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (i DeviceCredentials) ID() string {
	return i.Get("id").String()
}

// TenantID returns the "tenantId" property.
func (i DeviceCredentials) TenantID() string {
	return i.Get("tenantId").String()
}

// Username returns the "username" property.
func (i DeviceCredentials) Username() string {
	return i.Get("username").String()
}

// Password returns the "password" property.
func (i DeviceCredentials) Password() string {
	return i.Get("password").String()
}

// Self returns the "self" property.
func (i DeviceCredentials) Self() string {
	return i.Get("self").String()
}
