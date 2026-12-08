package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Microservice is the response view of a microservice. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Microservice struct {
	jsondoc.Facade
}

// NewMicroservice wraps the JSON document b as a Microservice.
func NewMicroservice(b []byte) Microservice {
	return Microservice{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (m Microservice) ID() string {
	return m.Get("id").String()
}

// Name returns the "name" property.
func (m Microservice) Name() string {
	return m.Get("name").String()
}

// Key returns the "key" property.
func (m Microservice) Key() string {
	return m.Get("key").String()
}

// Type returns the "type" property.
func (m Microservice) Type() types.ApplicationType {
	return types.ApplicationType(m.Get("type").String())
}

// Owner returns the "owner.tenant.id" property.
func (m Microservice) Owner() string {
	return m.Get("owner.tenant.id").String()
}

// Availability returns the "availability" property.
func (m Microservice) Availability() string {
	return m.Get("availability").String()
}

// RequiredRoles returns the roles which the microservice needs.
func (m Microservice) RequiredRoles() []string {
	node := m.Get("requiredRoles").Array()
	items := make([]string, 0, len(node))
	for _, item := range node {
		items = append(items, item.String())
	}
	return items
}

// Roles returns the roles which the microservice provides.
func (m Microservice) Roles() []string {
	node := m.Get("roles").Array()
	items := make([]string, 0, len(node))
	for _, item := range node {
		items = append(items, item.String())
	}
	return items
}

// ContextPath returns the "contextPath" property.
func (m Microservice) ContextPath() string {
	return m.Get("contextPath").String()
}

// Manifest returns the manifest of the microservice.
func (m Microservice) Manifest() jsondoc.JSONDoc {
	return jsondoc.New([]byte(m.Get("manifest").Raw))
}

// Self returns the "self" property.
func (m Microservice) Self() string {
	return m.Get("self").String()
}
