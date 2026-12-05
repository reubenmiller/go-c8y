package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// ApplicationReference is the response view of a reference to an application. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type ApplicationReference struct {
	jsondoc.Facade
}

// NewApplicationReference wraps the JSON document b as an ApplicationReference.
func NewApplicationReference(b []byte) ApplicationReference {
	return ApplicationReference{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Self returns the "self" property.
func (a ApplicationReference) Self() string {
	return a.Get("self").String()
}

// Application returns the referenced application.
func (a ApplicationReference) Application() Application {
	return NewApplication([]byte(a.Get("application").Raw))
}
