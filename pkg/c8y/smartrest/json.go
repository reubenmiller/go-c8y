package smartrest

import (
	"bytes"
	"encoding/json"
	"strings"
)

// MarshalJSON writes an object with id, name (when the template is known) and
// the fields under their catalog names, in catalog order. Valid numbers,
// integers and booleans are JSON numbers and booleans, and a value which is not
// valid stays a string. Empty optional fields are left out. A repeated field is
// an array, and a repeated group an array of objects. Values for which the
// template has no field are in extra, and the values of an unknown template in
// values.
func (r Record) MarshalJSON() ([]byte, error) {
	o := object{}
	o.add("id", quoted(r.ID))
	t := templateByID(r.ID)
	if t == nil {
		if len(r.Fields) > 0 {
			o.add("values", stringArray(r.Fields))
		}
		return o.done(), nil
	}
	o.add("name", quoted(t.Name))
	l := t.layout(r.Fields)
	for i, f := range t.Fields {
		switch {
		case f.Repeated:
			if len(l.repeated) > 0 {
				o.add(f.Name, f.jsonArray(l.repeated))
			}
		case i < len(l.single):
			o.addValue(f, l.single[i])
		}
	}
	if len(l.extra) > 0 {
		o.add("extra", stringArray(l.extra))
	}
	return o.done(), nil
}

// jsonArray writes the values of a repeated field.
func (f Field) jsonArray(items [][]string) []byte {
	array := []byte{'['}
	for i, item := range items {
		if i > 0 {
			array = append(array, ',')
		}
		if f.Type != TypeGroup {
			array = append(array, f.jsonValue(item[0])...)
			continue
		}
		o := object{}
		for j, sub := range f.Fields {
			if j < len(item) {
				o.addValue(sub, item[j])
			}
		}
		array = append(array, o.done()...)
	}
	return append(array, ']')
}

// jsonValue writes a value with the type of the field. A number keeps its text.
func (f Field) jsonValue(value string) []byte {
	switch f.Type {
	case TypeNumber, TypeInteger:
		isNumber := value != "" && strings.IndexByte("-0123456789", value[0]) >= 0 &&
			value == strings.TrimSpace(value) && json.Valid([]byte(value))
		if isNumber && len(f.check(f.Name, value)) == 0 {
			return []byte(value)
		}
	case TypeBoolean:
		if strings.EqualFold(value, "true") {
			return []byte("true")
		}
		if strings.EqualFold(value, "false") {
			return []byte("false")
		}
	}
	return quoted(value)
}

// object writes a JSON object in the order of the calls.
type object struct{ buf bytes.Buffer }

func (o *object) add(name string, value []byte) {
	separator := byte(',')
	if o.buf.Len() == 0 {
		separator = '{'
	}
	o.buf.WriteByte(separator)
	o.buf.Write(quoted(name))
	o.buf.WriteByte(':')
	o.buf.Write(value)
}

// addValue adds the value of a field, unless it is empty and optional.
func (o *object) addValue(f Field, value string) {
	if value != "" || f.Required {
		o.add(f.Name, f.jsonValue(value))
	}
}

func (o *object) done() []byte {
	if o.buf.Len() == 0 {
		return []byte("{}")
	}
	o.buf.WriteByte('}')
	return o.buf.Bytes()
}

func quoted(s string) []byte {
	// a string always marshals
	data, _ := json.Marshal(s)
	return data
}

func stringArray(values []string) []byte {
	data, _ := json.Marshal(values)
	return data
}
