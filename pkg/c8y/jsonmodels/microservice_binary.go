package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// MicroserviceBinary is the response view of the binary of a microservice. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type MicroserviceBinary struct {
	jsondoc.JSONDoc
}

// NewMicroserviceBinary wraps the JSON document b as a MicroserviceBinary.
func NewMicroserviceBinary(b []byte) MicroserviceBinary {
	return MicroserviceBinary{jsondoc.New(b)}
}

// ID returns the unique identifier of the microservice binary
func (m MicroserviceBinary) ID() string {
	return m.Get("id").String()
}

// Name returns the name of the microservice binary
func (m MicroserviceBinary) Name() string {
	return m.Get("name").String()
}

// Self returns the URL to this resource
func (m MicroserviceBinary) Self() string {
	return m.Get("self").String()
}

// Type returns the type of the managed object
func (m MicroserviceBinary) Type() string {
	return m.Get("type").String()
}
