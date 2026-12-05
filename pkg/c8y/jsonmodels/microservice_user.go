package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/tidwall/gjson"
)

// MicroserviceUser is the response view of the service user of a microservice. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type MicroserviceUser struct {
	jsondoc.JSONDoc
}

// NewMicroserviceUser wraps the JSON document b as a MicroserviceUser.
func NewMicroserviceUser(b []byte) MicroserviceUser {
	return MicroserviceUser{jsondoc.New(b)}
}

// Username returns the username of the microservice user
func (u MicroserviceUser) Username() string {
	return u.Get("name").String()
}

// Password returns the password of the microservice user
func (u MicroserviceUser) Password() string {
	return u.Get("password").String()
}

// Tenant returns the tenant of the microservice user
func (u MicroserviceUser) Tenant() string {
	return u.Get("tenant").String()
}

// MicroserviceSetting is the response view of a setting of a microservice. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type MicroserviceSetting struct {
	jsondoc.JSONDoc
}

// NewMicroserviceSetting wraps the JSON of a microservice setting.
func NewMicroserviceSetting(b []byte) MicroserviceSetting {
	return MicroserviceSetting{jsondoc.New(b)}
}

// Key returns the key of the setting
func (s MicroserviceSetting) Key() string {
	return s.Get("key").String()
}

// DefaultValue returns the default value of the setting
func (s MicroserviceSetting) DefaultValue() string {
	return s.Get("defaultValue").String()
}

// Editable returns whether the setting is editable
func (s MicroserviceSetting) Editable() bool {
	return s.Get("editable").Bool()
}

// InheritFromOwner returns whether the setting inherits from owner
func (s MicroserviceSetting) InheritFromOwner() bool {
	return s.Get("inheritFromOwner").Bool()
}

// MicroserviceSettings is the flat key/value map returned by
// GET /application/currentApplication/settings, e.g. {"key1":"v1","key2":"v2"}.
type MicroserviceSettings struct {
	jsondoc.JSONDoc
}

// NewMicroserviceSettings wraps the JSON document b as a MicroserviceSettings.
func NewMicroserviceSettings(b []byte) MicroserviceSettings {
	return MicroserviceSettings{jsondoc.New(b)}
}

// Map returns all settings as a key/value map. Non-string values are
// returned in their raw JSON form.
func (s MicroserviceSettings) Map() map[string]string {
	out := map[string]string{}
	s.Get().ForEach(func(k, v gjson.Result) bool {
		out[k.String()] = v.String()
		return true
	})
	return out
}

// Value returns the value of the given setting and whether it exists.
// The key is matched literally (it may contain dots).
func (s MicroserviceSettings) Value(key string) (string, bool) {
	v, ok := s.Map()[key]
	return v, ok
}
