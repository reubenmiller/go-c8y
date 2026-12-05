package jsonmodels

import (
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// FirmwareVersion is the response view of a firmware version. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type FirmwareVersion struct {
	jsondoc.Facade
}

// NewFirmwareVersion wraps the JSON document b as a FirmwareVersion.
func NewFirmwareVersion(b []byte) FirmwareVersion {
	return FirmwareVersion{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewFirmwareVersionWithOptions returns a firmware version document with the
// version and the url of the binary (omitted when empty).
func NewFirmwareVersionWithOptions(version, url string) FirmwareVersion {
	data := map[string]any{
		"type": "c8y_FirmwareBinary",
		"c8y_Firmware": map[string]any{
			"version": version,
		},
	}
	if url != "" {
		data["c8y_Firmware"].(map[string]any)["url"] = url
	}
	b, _ := json.Marshal(data)
	return FirmwareVersion{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (fv FirmwareVersion) ID() string {
	return fv.Get("id").String()
}

// Type returns the "type" property.
func (fv FirmwareVersion) Type() string {
	return fv.Get("type").String()
}

// Version returns the "c8y_Firmware.version" property.
func (fv FirmwareVersion) Version() string {
	return fv.Get("c8y_Firmware.version").String()
}

// URL returns the "c8y_Firmware.url" property.
func (fv FirmwareVersion) URL() string {
	return fv.Get("c8y_Firmware.url").String()
}

// Owner returns the "owner" property.
func (fv FirmwareVersion) Owner() string {
	return fv.Get("owner").String()
}

// CreationTime returns the "creationTime" property.
func (fv FirmwareVersion) CreationTime() time.Time {
	return fv.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (fv FirmwareVersion) LastUpdated() time.Time {
	return fv.Get("lastUpdated").Time()
}

// FirmwareID returns the id of the firmware item the version belongs to.
func (fv FirmwareVersion) FirmwareID() string {
	return fv.Get(`additionParents.references.#(managedObject.type=="c8y_Firmware").managedObject.id`).String()
}

// FirmwareName returns the name of the firmware item the version belongs to.
func (fv FirmwareVersion) FirmwareName() string {
	return fv.Get(`additionParents.references.#(managedObject.type=="c8y_Firmware").managedObject.name`).String()
}

// FirmwareSelf returns the self link of the firmware item the version belongs to.
func (fv FirmwareVersion) FirmwareSelf() string {
	return fv.Get(`additionParents.references.#(managedObject.type=="c8y_Firmware").managedObject.self`).String()
}

// FirmwareType returns the type of the firmware item the version belongs to.
func (fv FirmwareVersion) FirmwareType() string {
	return fv.Get(`additionParents.references.#(managedObject.type=="c8y_Firmware").managedObject.type`).String()
}
