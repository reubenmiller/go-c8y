package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// RetentionRule is the response view of a retention rule. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type RetentionRule struct {
	jsondoc.Facade
}

// NewRetentionRule wraps the JSON document b as a RetentionRule.
func NewRetentionRule(b []byte) RetentionRule {
	return RetentionRule{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (r RetentionRule) ID() string {
	return r.Get("id").String()
}

// DataType returns the "dataType" property.
func (r RetentionRule) DataType() string {
	return r.Get("dataType").String()
}

// FragmentType returns the "fragmentType" property.
func (r RetentionRule) FragmentType() string {
	return r.Get("fragmentType").String()
}

// MaximumAge returns the "maximumAge" property.
func (r RetentionRule) MaximumAge() int64 {
	return r.Get("maximumAge").Int()
}

// Editable returns the "editable" property.
func (r RetentionRule) Editable() bool {
	return r.Get("editable").Bool()
}

// Self returns the "self" property.
func (r RetentionRule) Self() string {
	return r.Get("self").String()
}
