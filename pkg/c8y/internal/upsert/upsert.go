// Package upsert holds the rules to create or update a managed object, which are
// the same for each kind of object. See managedobjects.Service.Upsert for them.
package upsert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refkind"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// DefaultExternalIDType is the type of an external id without one.
const DefaultExternalIDType = "c8y_Serial"

// Object is the data of a result, e.g. a jsonmodels.ManagedObject.
type Object interface {
	ID() string
	Bytes() []byte
}

// Request is an upsert of one managed object.
type Request[T Object] struct {
	// Ref names the object. Its scheme is "ext", "name", "nameType" (with a
	// TypeKey) or any other, which only updates.
	Ref string

	// TypeKey is the property which holds the type of a "nameType:" reference. A
	// Request without one only updates for such a reference.
	TypeKey string

	// Always sends the update of an existing object also when the body would
	// change nothing, e.g. because a file is uploaded with it.
	Always bool

	// Body is the wanted state, and Raw is the same as JSON.
	Body any
	Raw  []byte

	// KeepExisting returns an existing object as it is.
	KeepExisting bool

	// Kind is checked for the object of an external id. A Kind without Is accepts
	// each object.
	Kind refkind.Kind

	// Get reads the object of a reference.
	Get func(ctx context.Context, ref string) op.Result[T]

	// CreateBody returns the body of a new object. The name is the one of the
	// reference when the body has none, else it is empty. An error says that the
	// body is not enough for a new object.
	CreateBody func(name string) (any, error)

	// Create creates an object.
	Create func(ctx context.Context, body any) op.Result[T]

	// GetOrCreateExternal returns the object of an external id (the reference
	// "ext:<type>:<external id>"), or creates it together with the external id.
	GetOrCreateExternal func(ctx context.Context, typ, externalID string, body any) op.Result[T]

	// Update updates the object with the id.
	Update func(ctx context.Context, id string, body any) op.Result[T]
}

// Run creates or updates the object as one deferred operation.
func (r Request[T]) Run(ctx context.Context) op.Result[T] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[T]{}, func(execCtx context.Context) op.Result[T] {
		return r.run(namelookup.Strict(execCtx))
	}), "operation", "upsert"))
}

func (r Request[T]) run(ctx context.Context) op.Result[T] {
	if strings.TrimSpace(r.Ref) == "" {
		return r.fail(core.EmptyReference("managed object reference"))
	}
	wanted, err := DecodeObject(r.Raw)
	if err != nil {
		return r.fail(err)
	}
	scheme, value, _ := strings.Cut(r.Ref, ":")
	if scheme == refkind.Scheme {
		return r.external(ctx, value, wanted)
	}

	name := ""
	byName := scheme == "name"
	if scheme == refpart.TypedName && r.TypeKey != "" {
		var typ string
		var ok bool
		if value, typ, ok = refpart.SplitTypedName(value); !ok {
			return r.fail(errors.New("invalid reference format, expected nameType:type:name"))
		}
		if given, ok := wanted[r.TypeKey]; ok && typ != "" && given != typ {
			return r.fail(fmt.Errorf("the body has another %s (%v), so the object would not be found again", r.TypeKey, given))
		}
		if strings.Contains(typ, "*") {
			return r.fail(fmt.Errorf(`"*" is a wildcard and cannot be part of the %s`, r.TypeKey))
		}
		byName = true
	}
	if byName {
		if strings.TrimSpace(value) == "" {
			return r.fail(core.EmptyReference("managed object name"))
		}
		if strings.Contains(value, "*") {
			return r.fail(errors.New(`"*" is a wildcard and cannot be part of the name`))
		}
		if given, ok := wanted["name"]; !ok {
			name = value
		} else if given != value {
			return r.fail(fmt.Errorf("the body has another name (%v), so the object would not be found again. Use an external id or an id to rename it", given))
		}
	}

	existing := r.Get(contexthelpers.ResolutionContext(ctx), r.Ref)
	if existing.Err == nil {
		return r.update(ctx, existing, wanted)
	}
	if !byName || !core.IsNotFound(existing.Err) {
		existing.Err = r.wrap(existing.Err)
		return existing
	}
	body, err := r.CreateBody(name)
	if err != nil {
		return r.fail(err)
	}
	created := r.Create(ctx, body)
	created.Meta = withFound(created.Meta, false)
	return created
}

// external is the upsert for "<type>:<external id>". GetOrCreateExternal also
// returns the object when another client was first.
func (r Request[T]) external(ctx context.Context, value string, wanted map[string]any) op.Result[T] {
	typ, externalID, ok := strings.Cut(value, ":")
	if !ok {
		return r.fail(errors.New("invalid external ID format, expected ext:type:externalId"))
	}
	if strings.TrimSpace(externalID) == "" {
		return r.fail(core.EmptyReference("external ID"))
	}
	if typ = refpart.Unescape(typ); typ == "" {
		typ = DefaultExternalIDType
	}
	body, err := r.CreateBody("")
	if err != nil {
		// not enough for a new object, but maybe for an update
		if found := r.Get(contexthelpers.ResolutionContext(ctx), r.Ref); !core.IsNotFound(found.Err) {
			if found.Err != nil {
				return r.fail(found.Err)
			}
			return r.update(ctx, found, wanted)
		}
		return r.fail(err)
	}
	found := r.GetOrCreateExternal(ctx, typ, externalID, body)
	if found.Err != nil {
		found.Err = r.wrap(found.Err)
		return found
	}
	if found.DryRun || found.Status == op.StatusCreated {
		return found
	}
	if r.Kind.Is != nil && !contexthelpers.IsMockResponses(ctx) && !r.Kind.Is(jsonmodels.NewManagedObject(found.Data.Bytes())) {
		return r.fail(&core.WrongKindError{Resource: r.Kind.Name, Reference: r.Ref, ID: found.Data.ID()})
	}
	return r.update(ctx, found, wanted)
}

// update updates the found object, unless that would change nothing.
func (r Request[T]) update(ctx context.Context, existing op.Result[T], wanted map[string]any) op.Result[T] {
	current, err := DecodeObject(json.RawMessage(existing.Data.Bytes()))
	if err != nil {
		return op.Failed[T](fmt.Errorf("upsert: %w", err), false)
	}
	if r.KeepExisting || (!r.Always && !Changes(wanted, current)) {
		reason := "no changes detected"
		if r.KeepExisting {
			reason = "the managed object exists"
		}
		skipped := op.Skipped(existing.Data, reason)
		skipped.HTTPStatus = existing.HTTPStatus
		skipped.RequestID = existing.RequestID
		skipped.Attempts = existing.Attempts
		skipped.Meta["found"] = true
		return skipped
	}
	updated := r.Update(ctx, existing.Data.ID(), r.Body)
	updated.Meta = withFound(updated.Meta, true)
	if updated.Err == nil {
		updated.Status = op.StatusUpdated
	}
	return updated
}

func (r Request[T]) fail(err error) op.Result[T] {
	return op.Failed[T](r.wrap(err), false)
}

func (r Request[T]) wrap(err error) error { return fmt.Errorf("upsert %q: %w", r.Ref, err) }

func withFound(meta map[string]any, found bool) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["found"] = found
	return meta
}
