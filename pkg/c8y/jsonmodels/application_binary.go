package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// ApplicationBinary represents a binary attachment of an application.
type ApplicationBinary struct {
	jsondoc.Facade
}

// NewApplicationBinary wraps the JSON document b as an ApplicationBinary.
func NewApplicationBinary(data []byte) ApplicationBinary {
	return ApplicationBinary{jsondoc.Facade{JSONDoc: jsondoc.New(data)}}
}

// ID returns the "id" property.
func (b ApplicationBinary) ID() string {
	return b.Get("id").String()
}

// Name returns the "name" property.
func (b ApplicationBinary) Name() string {
	return b.Get("name").String()
}

// Version returns the "version" property.
func (b ApplicationBinary) Version() string {
	return b.Get("version").String()
}
