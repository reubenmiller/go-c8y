package lookup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refkind"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// Family is the Get, Update, Delete and Create of the services whose resources
// are stored as managed objects (agents, device groups, smart groups and device
// profiles). A reference is resolved with the scoped lookup of the service and
// the request goes to the managed objects service.
type Family struct {
	// MO is the managed objects service the requests go to.
	MO *managedobjects.Service

	// Resolve resolves a reference of the service to an id.
	Resolve func(ctx context.Context, ref string, meta map[string]any) (string, error)
}

// Get returns the managed object a reference names.
func (f Family) Get(ctx context.Context, ref string, opt managedobjects.GetOptions) op.Result[jsonmodels.ManagedObject] {
	id, err := f.Resolve(ctx, ref, nil)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.ManagedObject](err)
	}
	return f.MO.Get(ctx, id, opt)
}

// Update updates the managed object a reference names.
func (f Family) Update(ctx context.Context, ref string, opt managedobjects.UpdateOptions) op.Result[jsonmodels.ManagedObject] {
	id, err := f.Resolve(ctx, ref, nil)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.ManagedObject](err)
	}
	return f.MO.Update(ctx, id, opt)
}

// Delete deletes the managed object a reference names.
func (f Family) Delete(ctx context.Context, ref string, opt managedobjects.DeleteOptions) op.Result[core.NoContent] {
	id, err := f.Resolve(ctx, ref, nil)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return f.MO.Delete(ctx, id, opt)
}

// Create creates a managed object from opt (see managedobjects.CreateOptions).
// When the document is a map or empty, defaults adds the keys of the kind of
// resource which the document does not set, on a copy: the map of the caller
// is not modified. A document of another kind (for example a json.RawMessage
// built by a template) is sent as it is, so the caller is responsible for
// including them.
func (f Family) Create(ctx context.Context, opt managedobjects.CreateOptions, defaults func(map[string]any)) op.Result[jsonmodels.ManagedObject] {
	body, err := opt.Document()
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](err, false)
	}
	switch b := body.(type) {
	case nil:
		m := map[string]any{}
		defaults(m)
		body = m
	case map[string]any:
		m := maps.Clone(b)
		defaults(m)
		body = m
	}
	return f.MO.Create(ctx, managedobjects.CreateOptions{Body: body})
}

// GetOrCreate returns the managed object a reference names and creates one
// from opt, with the defaults of the kind of resource, when the reference finds
// nothing. Only a not found error creates; any other error ends the call.
//
// The result has Status [op.StatusCreated] when it created the object and
// [op.StatusOK] when it found one, and Meta["found"] is a bool (true when it
// found one). In a dry run the lookup and the read are sent and the create is
// not: its result has ID() == core.DryRunID, so test Result.DryRun before you
// use the id.
//
// The lookup and the create are two requests, so two callers which look up the
// same name at the same time can both create one.
func (f Family) GetOrCreate(ctx context.Context, ref string, opt managedobjects.CreateOptions, defaults func(map[string]any)) op.Result[jsonmodels.ManagedObject] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.ManagedObject]{}, func(execCtx context.Context) op.Result[jsonmodels.ManagedObject] {
		if err := NoExternalCreate(ref); err != nil {
			return op.Failed[jsonmodels.ManagedObject](err, false)
		}
		// The lookup and the read of the found object are sent in a dry run:
		// only the create is not.
		found := f.Get(contexthelpers.ResolutionContext(execCtx), ref, managedobjects.GetOptions{})
		if found.Err == nil {
			found.Meta = withFound(found.Meta, true)
			return found
		}
		if !core.IsNotFound(found.Err) {
			found.Err = fmt.Errorf("getOrCreate %q: %w", ref, found.Err)
			return found
		}
		created := f.Create(execCtx, opt, defaults)
		created.Meta = withFound(created.Meta, false)
		return created
	}), "operation", "getOrCreate"))
}

// Upsert updates the resource which ref names, or creates it with the defaults of
// Create. It follows the rules of managedobjects.Service.Upsert. The defaults can
// refuse a document which is not enough to create the resource.
func (f Family) Upsert(ctx context.Context, ref string, opt managedobjects.UpsertOptions, kind refkind.Kind, defaults func(map[string]any) error) op.Result[jsonmodels.ManagedObject] {
	fail := func(err error) op.Result[jsonmodels.ManagedObject] {
		return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("upsert %q: %w", ref, err), false)
	}
	body, err := opt.Document()
	if err != nil {
		return fail(err)
	}
	if body == nil {
		body = map[string]any{}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fail(err)
	}
	return upsert.Request[jsonmodels.ManagedObject]{
		Ref:          ref,
		Body:         body,
		Raw:          raw,
		KeepExisting: opt.KeepExisting,
		Kind:         kind,
		Get: func(ctx context.Context, ref string) op.Result[jsonmodels.ManagedObject] {
			return f.Get(ctx, ref, managedobjects.GetOptions{})
		},
		CreateBody: func(name string) (any, error) {
			document, err := upsert.DecodeObject(raw)
			if err != nil {
				return nil, err
			}
			if document == nil { // a nil map as Body
				document = map[string]any{}
			}
			if name != "" {
				document["name"] = name
			}
			// the fragments of the caller go before the defaults
			merged, err := managedobjects.CreateOptions{Body: document, Fragments: opt.CreateFragments}.Document()
			if err != nil {
				return nil, err
			}
			if m, ok := merged.(map[string]any); ok {
				return m, defaults(m)
			}
			return merged, nil
		},
		Create: func(ctx context.Context, body any) op.Result[jsonmodels.ManagedObject] {
			return f.MO.Create(ctx, managedobjects.CreateOptions{Body: body})
		},
		GetOrCreateExternal: func(ctx context.Context, typ, externalID string, body any) op.Result[jsonmodels.ManagedObject] {
			found := f.MO.GetOrCreate(ctx, managedobjects.ByExternalID(typ, externalID), managedobjects.CreateOptions{Body: body})
			found.Err = WithoutGetOrCreate(found.Err)
			return found
		},
		Update: func(ctx context.Context, id string, body any) op.Result[jsonmodels.ManagedObject] {
			return f.MO.Update(ctx, id, managedobjects.UpdateOptions{Body: body})
		},
	}.Run(ctx)
}

// WithoutGetOrCreate drops the "getOrCreate" prefix of an error of a
// get-or-create which is part of an upsert: the error names the upsert.
func WithoutGetOrCreate(err error) error {
	if cause := errors.Unwrap(err); cause != nil && strings.HasPrefix(err.Error(), "getOrCreate ") {
		return cause
	}
	return err
}

// NoExternalCreate returns an error for an "ext:" reference of a get-or-create
// which does not bind the external id to the object it creates: each call would
// create one more object.
func NoExternalCreate(ref string) error {
	if refkind.IsExternal(ref) {
		return fmt.Errorf("getOrCreate %q: the created object would not get the external id. Use ManagedObjects.GetOrCreate, or a name", ref)
	}
	return nil
}

func withFound(meta map[string]any, found bool) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["found"] = found
	return meta
}

// SetDefault sets key to value when the map does not have the key.
func SetDefault(m map[string]any, key string, value any) {
	if _, ok := m[key]; !ok {
		m[key] = value
	}
}
