package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// ApplicationVersion represents an application version
type ApplicationVersion struct {
	jsondoc.Facade
}

// NewApplicationVersion wraps the JSON document b as an ApplicationVersion.
func NewApplicationVersion(data []byte) ApplicationVersion {
	return ApplicationVersion{jsondoc.Facade{JSONDoc: jsondoc.New(data)}}
}

// Version returns the "version" property.
func (v ApplicationVersion) Version() string {
	return v.Get("version").String()
}

// BinaryID returns the "binaryId" property.
func (v ApplicationVersion) BinaryID() string {
	return v.Get("binaryId").String()
}

// Tags returns the tags of the version, for example "latest".
func (v ApplicationVersion) Tags() []string {
	tags := v.Get("tags").Array()
	result := make([]string, len(tags))
	for i, t := range tags {
		result[i] = t.String()
	}
	return result
}
