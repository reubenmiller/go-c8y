package jsonmodels

import (
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// ManagedObject is the response view of a managed object of the inventory. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type ManagedObject struct {
	jsondoc.Facade
}

// NewManagedObject wraps the JSON document b as a ManagedObject.
func NewManagedObject(b []byte) ManagedObject {
	return ManagedObject{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewManagedObjectWithOptions builds a managed object with the given name and type. An empty value is left out.
func NewManagedObjectWithOptions(name, deviceType string) ManagedObject {
	data := map[string]any{}
	if name != "" {
		data["name"] = name
	}
	if deviceType != "" {
		data["type"] = deviceType
	}
	b, _ := json.Marshal(data)
	return ManagedObject{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}

}

// NewDevice creates a new device managed object with the c8y_IsDevice fragment.
// This ensures the object is properly marked as a device in Cumulocity.
func NewDevice(name string) ManagedObject {
	data := map[string]any{
		"name":         name,
		"c8y_IsDevice": map[string]any{},
	}
	b, _ := json.Marshal(data)
	return ManagedObject{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewDeviceWithType creates a new device with both name and type.
func NewDeviceWithType(name, deviceType string) ManagedObject {
	data := map[string]any{
		"name":         name,
		"type":         deviceType,
		"c8y_IsDevice": map[string]any{},
	}
	b, _ := json.Marshal(data)
	return ManagedObject{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewAgent creates a new agent managed object. An agent is a device that also
// carries the com_cumulocity_model_Agent fragment, so both that and c8y_IsDevice
// are set.
func NewAgent(name string) ManagedObject {
	data := map[string]any{
		"name":                       name,
		"c8y_IsDevice":               map[string]any{},
		"com_cumulocity_model_Agent": map[string]any{},
	}
	b, _ := json.Marshal(data)
	return ManagedObject{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (m ManagedObject) ID() string {
	return m.Get("id").String()
}

// Type returns the "type" property.
func (m ManagedObject) Type() string {
	return m.Get("type").String()
}

// Owner returns the "owner" property.
func (m ManagedObject) Owner() string {
	return m.Get("owner").String()
}

// Self returns the "self" property.
func (m ManagedObject) Self() string {
	return m.Get("self").String()
}

// CreationTime returns the "creationTime" property.
func (m ManagedObject) CreationTime() time.Time {
	return m.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (m ManagedObject) LastUpdated() time.Time {
	return m.Get("lastUpdated").Time()
}

// Name returns the "name" property.
func (m ManagedObject) Name() string {
	return m.Get("name").String()
}

// WithName returns a copy of the managed object with the name set.
func (m ManagedObject) WithName(name string) (ManagedObject, error) {
	doc, err := m.Set("name", name)
	return ManagedObject{jsondoc.Facade{JSONDoc: doc}}, err
}
