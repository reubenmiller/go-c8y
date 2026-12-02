package managedobjects

import (
	"encoding/json"
	"maps"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/tidwall/sjson"
)

// CreateOptions are the options to create a managed object.
//
// Body is the base document of the request: a map, a json.RawMessage, a
// jsonmodels value or any value which marshals to a JSON object. The typed
// fields which are not empty (Name, Type and Fragments) are applied over it:
// Name and Type set their keys, and each of the Fragments is deep-merged under
// its key. When only Body is set, the request body is Body unchanged.
//
//	client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{
//	    Name:      "dev01",
//	    Type:      "c8y_Device",
//	    Fragments: []model.Fragment{model.Frag("c8y_IsDevice", map[string]any{})},
//	})
//
//	client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: body})
type CreateOptions struct {
	// Body is the base document of the request. Nil starts from an empty object
	// when a typed field is set.
	Body any

	// Name of the managed object (the "name" key).
	Name string

	// Type of the managed object (the "type" key).
	Type string

	// Fragments are custom top-level fields. Each is serialised under its
	// FragmentKey() and deep-merged into the body; later entries win.
	Fragments []model.Fragment
}

// Document returns the request body: Body with the typed fields applied. A
// Body which no typed field changes is returned as it is (the same value, not a
// copy); otherwise the result is a new map (when Body is nil or a map) or a
// json.RawMessage (any other Body), and Body is not modified.
func (opt CreateOptions) Document() (any, error) {
	return document(opt.Body, opt.Name, opt.Type, opt.Fragments)
}

// UpdateOptions are the options to update a managed object. The fields work as
// those of CreateOptions: the update sends Body with the typed fields applied
// over it.
type UpdateOptions struct {
	// Body is the base document of the request.
	Body any

	// Name sets the "name" key when it is not empty.
	Name string

	// Type sets the "type" key when it is not empty.
	Type string

	// Fragments are custom top-level fields, deep-merged into the body.
	Fragments []model.Fragment
}

// Document returns the request body: Body with the typed fields applied (see
// CreateOptions.Document).
func (opt UpdateOptions) Document() (any, error) {
	return document(opt.Body, opt.Name, opt.Type, opt.Fragments)
}

// document applies the typed fields over body.
func document(body any, name, typ string, fragments []model.Fragment) (any, error) {
	if name == "" && typ == "" && len(fragments) == 0 {
		return body, nil
	}

	var m map[string]any
	switch b := body.(type) {
	case nil:
		m = map[string]any{}
	case map[string]any:
		m = make(map[string]any, len(b)+2)
		maps.Copy(m, b)
	}
	if m != nil {
		if name != "" {
			m["name"] = name
		}
		if typ != "" {
			m["type"] = typ
		}
		if len(fragments) == 0 {
			return m, nil
		}
		return model.ApplyFragments(m, fragments)
	}

	raw, err := rawJSON(body)
	if err != nil {
		return nil, err
	}
	// name before type, so a raw body which has neither gets them in a fixed order
	for _, kv := range [...][2]string{{"name", name}, {"type", typ}} {
		if kv[1] == "" {
			continue
		}
		if raw, err = sjson.SetBytes(raw, kv[0], kv[1]); err != nil {
			return nil, err
		}
	}
	if raw, err = model.MergeFragments(raw, fragments); err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// rawJSON returns the JSON encoding of body.
func rawJSON(body any) ([]byte, error) {
	switch b := body.(type) {
	case json.RawMessage:
		return b, nil
	case []byte:
		return b, nil
	default:
		return json.Marshal(body)
	}
}
