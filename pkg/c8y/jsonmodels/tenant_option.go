package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// TenantOption is the response view of a tenant option. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type TenantOption struct {
	jsondoc.JSONDoc
}

// NewTenantOption wraps the JSON document b as a TenantOption.
func NewTenantOption(b []byte) TenantOption {
	return TenantOption{jsondoc.New(b)}
}

// Self returns the URL to this resource
func (o TenantOption) Self() string {
	return o.Get("self").String()
}

// Category returns the category of the tenant option
func (o TenantOption) Category() string {
	return o.Get("category").String()
}

// Key returns the key of the tenant option
func (o TenantOption) Key() string {
	return o.Get("key").String()
}

// Value returns the value of the tenant option
func (o TenantOption) Value() string {
	return o.Get("value").String()
}
