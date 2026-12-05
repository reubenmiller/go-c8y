package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Feature is the response view of a feature toggle. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Feature struct {
	jsondoc.Facade
}

// NewFeature wraps the JSON document b as a Feature.
func NewFeature(b []byte) Feature {
	return Feature{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Key returns the "key" property.
func (f Feature) Key() string {
	return f.Get("key").String()
}

// Phase returns the "phase" property.
func (f Feature) Phase() string {
	return f.Get("phase").String()
}

// Active returns the "active" property.
func (f Feature) Active() bool {
	return f.Get("active").Bool()
}

// Strategy returns the "strategy" property.
func (f Feature) Strategy() string {
	return f.Get("strategy").String()
}

// TenantID returns the "tenantId" property.
func (f Feature) TenantID() string {
	return f.Get("tenantId").String()
}
