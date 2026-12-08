package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// UIPlugin is the response view of a UI plugin. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type UIPlugin struct {
	jsondoc.Facade
}

// NewUIPlugin wraps the JSON document b as an UIPlugin.
func NewUIPlugin(data []byte) UIPlugin {
	return UIPlugin{jsondoc.Facade{JSONDoc: jsondoc.New(data)}}
}

// ID returns the "id" property.
func (a *UIPlugin) ID() string {
	return a.Get("id").String()
}

// Self returns the "self" property.
func (a *UIPlugin) Self() string {
	return a.Get("self").String()
}

// Name returns the "name" property.
func (a *UIPlugin) Name() string {
	return a.Get("name").String()
}

// Key returns the "key" property.
func (a *UIPlugin) Key() string {
	return a.Get("key").String()
}

// Type returns the "type" property.
func (a *UIPlugin) Type() types.ApplicationType {
	return types.ApplicationType(a.Get("type").String())
}

// ContextPath returns the "contextPath" property.
func (a *UIPlugin) ContextPath() string {
	return a.Get("contextPath").String()
}

// Availability returns the "availability" property.
func (a *UIPlugin) Availability() string {
	return a.Get("availability").String()
}

// Manifest returns the manifest of the plugin.
func (a *UIPlugin) Manifest() jsondoc.JSONDoc {
	return jsondoc.New([]byte(a.Get("manifest").Raw))
}

// ActiveVersionID returns the "activeVersionId" property.
func (a *UIPlugin) ActiveVersionID() string {
	return a.Get("activeVersionId").String()
}

// Owner returns the owner of the plugin.
func (a *UIPlugin) Owner() jsondoc.JSONDoc {
	return jsondoc.New([]byte(a.Get("owner").Raw))
}
