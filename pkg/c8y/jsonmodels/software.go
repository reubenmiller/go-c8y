package jsonmodels

import (
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Software is the response view of a software item. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Software struct {
	jsondoc.Facade
}

// NewSoftware wraps the JSON document b as a Software.
func NewSoftware(b []byte) Software {
	return Software{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewSoftwareWithOptions returns a software item document with the name and
// software type (omitted when empty).
func NewSoftwareWithOptions(name, softwareType string) Software {
	data := map[string]any{
		"type": "c8y_Software",
	}
	if name != "" {
		data["name"] = name
	}
	if softwareType != "" {
		data["softwareType"] = softwareType
	}
	b, _ := json.Marshal(data)
	return Software{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (s Software) ID() string {
	return s.Get("id").String()
}

// Name returns the "name" property.
func (s Software) Name() string {
	return s.Get("name").String()
}

// Type returns the "type" property.
func (s Software) Type() string {
	return s.Get("type").String()
}

// SoftwareType returns the "softwareType" property.
func (s Software) SoftwareType() string {
	return s.Get("softwareType").String()
}

// Description returns the "description" property.
func (s Software) Description() string {
	return s.Get("description").String()
}

// Owner returns the "owner" property.
func (s Software) Owner() string {
	return s.Get("owner").String()
}

// CreationTime returns the "creationTime" property.
func (s Software) CreationTime() time.Time {
	return s.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (s Software) LastUpdated() time.Time {
	return s.Get("lastUpdated").Time()
}

// FilterType returns the "c8y_Filter.type" property.
func (s Software) FilterType() string {
	return s.Get("c8y_Filter.type").String()
}
