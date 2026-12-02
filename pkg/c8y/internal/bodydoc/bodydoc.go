// Package bodydoc builds the request body of the create and update calls which
// take a pre-built body (Options.Body) and typed fields (Source, Type, Text,
// ...) in the same options struct.
package bodydoc

import (
	"encoding/json"
	"reflect"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/tidwall/sjson"
)

// Value is one typed field of the options: the JSON path of the key it sets
// (a dotted path such as "source.id") and its value.
type Value struct {
	Path  string
	Value any
}

// Apply returns body with the typed values and the fragments applied over it.
//
// A Value which is empty is skipped: nil, the zero value of its type, or a
// value whose IsZero method reports true (a time.Time, also one with a
// location, as the typed create paths check it). The values are set in
// the order given, then each fragment is deep-merged under its key, so a
// later entry wins. A nil body starts from an empty object.
//
// When nothing is set (no value and no fragment) body is returned as it is, the
// same value and not a copy, so a raw body is sent byte for byte. Otherwise the
// result is a json.RawMessage and body is not modified.
func Apply(body any, values []Value, fragments []model.Fragment) (any, error) {
	set := make([]Value, 0, len(values))
	for _, v := range values {
		if !isZero(v.Value) {
			set = append(set, v)
		}
	}
	if len(set) == 0 && len(fragments) == 0 {
		return body, nil
	}

	raw := []byte("{}")
	if body != nil {
		var err error
		if raw, err = rawJSON(body); err != nil {
			return nil, err
		}
	}
	for _, v := range set {
		encoded, err := json.Marshal(v.Value)
		if err != nil {
			return nil, err
		}
		if raw, err = sjson.SetRawBytes(raw, v.Path, encoded); err != nil {
			return nil, err
		}
	}
	raw, err := model.MergeFragments(raw, fragments)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// rawJSON returns the JSON encoding of body without modifying it.
func rawJSON(body any) ([]byte, error) {
	switch b := body.(type) {
	case json.RawMessage:
		return append([]byte(nil), b...), nil
	case []byte:
		return append([]byte(nil), b...), nil
	case string:
		return []byte(b), nil
	default:
		return json.Marshal(body)
	}
}

// isZero reports whether v is empty: nil, a value with an IsZero method which
// returns true, or the zero value of its type.
func isZero(v any) bool {
	if v == nil {
		return true
	}
	if z, ok := v.(interface{ IsZero() bool }); ok {
		return z.IsZero()
	}
	return reflect.ValueOf(v).IsZero()
}
