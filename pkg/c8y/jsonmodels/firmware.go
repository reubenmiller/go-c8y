package jsonmodels

import (
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Firmware is the response view of a firmware item. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Firmware struct {
	jsondoc.Facade
}

// NewFirmware wraps the JSON document b as a Firmware.
func NewFirmware(b []byte) Firmware {
	return Firmware{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewFirmwareWithOptions returns a firmware item document with the name
// (omitted when empty).
func NewFirmwareWithOptions(name string) Firmware {
	data := map[string]any{
		"type": "c8y_Firmware",
	}
	if name != "" {
		data["name"] = name
	}
	b, _ := json.Marshal(data)
	return Firmware{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (f Firmware) ID() string {
	return f.Get("id").String()
}

// Name returns the "name" property.
func (f Firmware) Name() string {
	return f.Get("name").String()
}

// Type returns the "type" property.
func (f Firmware) Type() string {
	return f.Get("type").String()
}

// Description returns the "description" property.
func (f Firmware) Description() string {
	return f.Get("description").String()
}

// URL returns the "url" property.
func (f Firmware) URL() string {
	return f.Get("url").String()
}

// Self returns the "self" property.
func (f Firmware) Self() string {
	return f.Get("self").String()
}

// DeviceType returns the device type filter from c8y_Filter.type
func (f Firmware) DeviceType() string {
	return f.Get("c8y_Filter.type").String()
}

// Owner returns the "owner" property.
func (f Firmware) Owner() string {
	return f.Get("owner").String()
}

// CreationTime returns the "creationTime" property.
func (f Firmware) CreationTime() time.Time {
	return f.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (f Firmware) LastUpdated() time.Time {
	return f.Get("lastUpdated").Time()
}
