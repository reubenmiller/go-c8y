package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// SystemOption is the response view of a system option. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type SystemOption struct {
	jsondoc.JSONDoc
}

// NewSystemOption wraps the JSON document b as a SystemOption.
func NewSystemOption(b []byte) SystemOption {
	return SystemOption{jsondoc.New(b)}
}

// Category returns the category of the system option
func (o SystemOption) Category() string {
	return o.Get("category").String()
}

// Key returns the key of the system option
func (o SystemOption) Key() string {
	return o.Get("key").String()
}

// Value returns the value of the system option
func (o SystemOption) Value() string {
	return o.Get("value").String()
}
