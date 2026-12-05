package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// DatabrokerConnector is a Cumulocity data-broker connector.
type DatabrokerConnector struct {
	jsondoc.Facade
}

// NewDatabrokerConnector wraps the JSON document b as a DatabrokerConnector.
func NewDatabrokerConnector(b []byte) DatabrokerConnector {
	return DatabrokerConnector{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (c DatabrokerConnector) ID() string {
	return c.Get("id").String()
}

// Name returns the "name" property.
func (c DatabrokerConnector) Name() string {
	return c.Get("name").String()
}

// Status returns the "status" property.
func (c DatabrokerConnector) Status() string {
	return c.Get("status").String()
}
