package jsonmodels

import (
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Configuration is the response view of a configuration snapshot of the device repository. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Configuration struct {
	jsondoc.Facade
}

// NewConfiguration wraps the JSON document b as a Configuration.
func NewConfiguration(b []byte) Configuration {
	return Configuration{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewConfigurationWithOptions returns a configuration snapshot document of the
// c8y_ConfigurationDump type with the name and configuration type (omitted when empty).
func NewConfigurationWithOptions(name, configurationType string) Configuration {
	data := map[string]any{
		"type": "c8y_ConfigurationDump",
	}
	if name != "" {
		data["name"] = name
	}
	if configurationType != "" {
		data["configurationType"] = configurationType
	}
	b, _ := json.Marshal(data)
	return Configuration{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (c Configuration) ID() string {
	return c.Get("id").String()
}

// Name returns the "name" property.
func (c Configuration) Name() string {
	return c.Get("name").String()
}

// Type returns the "type" property.
func (c Configuration) Type() string {
	return c.Get("type").String()
}

// ConfigurationType returns the "configurationType" property.
func (c Configuration) ConfigurationType() string {
	return c.Get("configurationType").String()
}

// Description returns the "description" property.
func (c Configuration) Description() string {
	return c.Get("description").String()
}

// URL returns the "url" property.
func (c Configuration) URL() string {
	return c.Get("url").String()
}

// Self returns the "self" property.
func (c Configuration) Self() string {
	return c.Get("self").String()
}

// DeviceType returns the device type filter
func (c Configuration) DeviceType() string {
	return c.Get("deviceType").String()
}

// Owner returns the "owner" property.
func (c Configuration) Owner() string {
	return c.Get("owner").String()
}

// CreationTime returns the "creationTime" property.
func (c Configuration) CreationTime() time.Time {
	return c.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (c Configuration) LastUpdated() time.Time {
	return c.Get("lastUpdated").Time()
}
