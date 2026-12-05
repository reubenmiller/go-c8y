package jsonmodels

import (
	"encoding/json"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// SoftwareVersion is the response view of a software version. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type SoftwareVersion struct {
	jsondoc.Facade
}

// NewSoftwareVersion wraps the JSON document b as a SoftwareVersion.
func NewSoftwareVersion(b []byte) SoftwareVersion {
	return SoftwareVersion{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewSoftwareVersionWithOptions returns a software version document with the
// version and the url of the binary (omitted when empty).
func NewSoftwareVersionWithOptions(version, url string) SoftwareVersion {
	data := map[string]any{
		"type": "c8y_SoftwareBinary",
		"c8y_Software": map[string]any{
			"version": version,
		},
	}
	if url != "" {
		data["c8y_Software"].(map[string]any)["url"] = url
	}
	b, _ := json.Marshal(data)
	return SoftwareVersion{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (sv SoftwareVersion) ID() string {
	return sv.Get("id").String()
}

// Type returns the "type" property.
func (sv SoftwareVersion) Type() string {
	return sv.Get("type").String()
}

// Version returns the "c8y_Software.version" property.
func (sv SoftwareVersion) Version() string {
	return sv.Get("c8y_Software.version").String()
}

// URL returns the "c8y_Software.url" property.
func (sv SoftwareVersion) URL() string {
	return sv.Get("c8y_Software.url").String()
}

// Owner returns the "owner" property.
func (sv SoftwareVersion) Owner() string {
	return sv.Get("owner").String()
}

// CreationTime returns the "creationTime" property.
func (sv SoftwareVersion) CreationTime() time.Time {
	return sv.Get("creationTime").Time()
}

// LastUpdated returns the "lastUpdated" property.
func (sv SoftwareVersion) LastUpdated() time.Time {
	return sv.Get("lastUpdated").Time()
}

// SoftwareID returns the id of the software item the version belongs to.
func (sv SoftwareVersion) SoftwareID() string {
	return sv.Get(`additionParents.references.#(managedObject.type=="c8y_Software").managedObject.id`).String()
}

// SoftwareName returns the name of the software item the version belongs to.
func (sv SoftwareVersion) SoftwareName() string {
	return sv.Get(`additionParents.references.#(managedObject.type=="c8y_Software").managedObject.name`).String()
}

// SoftwareSelf returns the self link of the software item the version belongs to.
func (sv SoftwareVersion) SoftwareSelf() string {
	return sv.Get(`additionParents.references.#(managedObject.type=="c8y_Software").managedObject.self`).String()
}

// SoftwareType returns the type of the software item the version belongs to.
func (sv SoftwareVersion) SoftwareType() string {
	return sv.Get(`additionParents.references.#(managedObject.type=="c8y_Software").managedObject.type`).String()
}
