package bodydoc

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// Doc is the request body of a create of a time series resource (an alarm, an
// event, a measurement or an operation) which has a pre-built Body and typed
// fields.
type Doc struct {
	// Resolver resolves the device references.
	Resolver *managedobjects.DeviceResolver

	// Body is the base document.
	Body any

	// RefPath is the JSON path of the device reference ("source.id" or
	// "deviceId") and Ref the typed reference which is set there once resolved.
	RefPath string
	Ref     string

	// BodyRefs are the JSON paths of Body which hold a device reference. A
	// reference at one of them is resolved to the device id, except at RefPath
	// when Ref is set (Ref replaces it).
	BodyRefs []string

	// Values and Fragments are the other typed fields.
	Values    []Value
	Fragments []model.Fragment
}

// Build returns the request body, the resolver metadata (the resolved id of
// Ref) and, when it fails, whether the failure is retryable. A Body which no
// typed field changes is sent as given, except for the resolved references.
func (d Doc) Build(ctx context.Context) (body any, meta map[string]any, retryable bool, err error) {
	meta = make(map[string]any)
	body = d.Body
	values := d.Values

	var paths []string
	for _, p := range d.BodyRefs {
		if p != d.RefPath || d.Ref == "" {
			paths = append(paths, p)
		}
	}
	if d.Ref != "" {
		id, err := ResolveRef(ctx, d.Resolver, d.Ref, meta)
		if err != nil {
			return nil, meta, core.IsTemporary(err), err
		}
		values = append(values[:len(values):len(values)], Value{Path: d.RefPath, Value: id})
	}
	if body, err = d.Resolver.ResolveBodyRefs(ctx, body, paths...); err != nil {
		return nil, meta, core.IsTemporary(err), err
	}
	body, err = Apply(body, values, d.Fragments)
	return body, meta, false, err
}

// ResolveRef resolves a device reference with r, records the id in meta and
// returns it. A nil resolver leaves the reference as it is (it is an id).
func ResolveRef(ctx context.Context, r *managedobjects.DeviceResolver, ref string, meta map[string]any) (string, error) {
	id := ref
	if r != nil {
		var err error
		if id, err = r.ResolveID(ctxhelpers.ResolutionContext(ctx), ref, meta); err != nil {
			return "", err
		}
	}
	meta["id"] = id
	return id, nil
}

// WithMeta adds the resolver metadata to the result.
func WithMeta[T any](result op.Result[T], meta map[string]any) op.Result[T] {
	if len(meta) == 0 {
		return result
	}
	if result.Meta == nil {
		result.Meta = make(map[string]any)
	}
	for k, v := range meta {
		result.Meta[k] = v
	}
	return result
}
