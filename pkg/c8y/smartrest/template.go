package smartrest

import (
	"slices"
	"strings"
)

//go:generate go run ./internal/gencatalog

// FieldType is the type of a field of a template.
type FieldType string

// The types of fields.
const (
	TypeString  FieldType = "string"
	TypeNumber  FieldType = "number"
	TypeInteger FieldType = "integer"
	TypeBoolean FieldType = "boolean"
	// TypeDate is an RFC 3339 date and time.
	TypeDate FieldType = "date"
	// TypeGroup is a set of fields which is repeated together.
	TypeGroup FieldType = "group"
)

// Direction says who sends a template.
type Direction string

// The directions of templates.
const (
	// Upstream is from a device to the platform.
	Upstream Direction = "upstream"
	// Downstream is from the platform to a device.
	Downstream Direction = "downstream"
)

// Field describes one value of a template.
type Field struct {
	Name     string    `json:"name"`
	Type     FieldType `json:"type"`
	Required bool      `json:"required,omitempty"`
	// Repeated is only set on the last field: the row has any number of its
	// values, or of its groups.
	Repeated bool `json:"repeated,omitempty"`
	// Default is what the platform uses when the value is empty.
	Default     string `json:"default,omitempty"`
	Description string `json:"description,omitempty"`
	// Fields of a group.
	Fields []Field `json:"fields,omitempty"`
}

// Template describes one static template.
type Template struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Direction   Direction `json:"direction"`
	Fields      []Field   `json:"fields,omitempty"`
	// Reply is the ID of the template which answers.
	Reply string `json:"reply,omitempty"`
	// Example is a row of the template.
	Example string `json:"example,omitempty"`
}

// Templates returns the static templates, ordered by their numbers. The result
// is a copy which the caller can change.
func Templates() []Template {
	templates := make([]Template, len(catalog))
	for i := range catalog {
		templates[i] = catalog[i].clone()
	}
	return templates
}

// LookupTemplate returns the template with the number or the name. The name
// ignores case. The result is a copy which the caller can change.
func LookupTemplate(idOrName string) (Template, bool) {
	t := findTemplate(idOrName)
	if t == nil {
		return Template{}, false
	}
	return t.clone(), true
}

func (t *Template) clone() Template {
	c := *t
	c.Fields = cloneFields(t.Fields)
	return c
}

func cloneFields(fields []Field) []Field {
	c := slices.Clone(fields)
	for i := range c {
		c[i].Fields = cloneFields(c[i].Fields)
	}
	return c
}

func templateByID(id string) *Template {
	for i := range catalog {
		if catalog[i].ID == id {
			return &catalog[i]
		}
	}
	return nil
}

// findTemplate looks up a number or a name.
func findTemplate(idOrName string) *Template {
	if t := templateByID(idOrName); t != nil {
		return t
	}
	for i := range catalog {
		if strings.EqualFold(catalog[i].Name, idOrName) {
			return &catalog[i]
		}
	}
	return nil
}
