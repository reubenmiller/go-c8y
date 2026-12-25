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

type result = op.Result[jsonmodels.ManagedObject]

// Request is an upsert of one managed object.
type Request struct {
	// Ref names the object. Its scheme is "ext", "name" or any other, which only
	// updates.
	Ref string

	// Body is the wanted state, and Raw is the same as JSON.
	Body any
	Raw  []byte

	// KeepExisting returns an existing object as it is.
	KeepExisting bool

	// Kind is checked for the object of an external id. A Kind without Is accepts
	// each object.
	Kind refkind.Kind

	// Get reads the object of a reference.
	Get func(ctx context.Context, ref string) result

	// CreateBody returns the body of a new object. The name is the one of the
	// reference when the body has none, else it is empty. An error says that the
	// body is not enough for a new object.
	CreateBody func(name string) (any, error)

	// Create creates an object.
	Create func(ctx context.Context, body any) result

	// GetOrCreateExternal returns the object of an external id (the reference
	// "ext:<type>:<external id>"), or creates it together with the external id.
	GetOrCreateExternal func(ctx context.Context, typ, externalID string, body any) result

	// Update updates the object with the id.
	Update func(ctx context.Context, id string, body any) result
}

// Run creates or updates the object as one deferred operation.
func (r Request) Run(ctx context.Context) result {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(result{}, func(execCtx context.Context) result {
		return r.run(namelookup.Strict(execCtx))
	}), "operation", "upsert"))
}

func (r Request) run(ctx context.Context) result {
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
	if scheme == "name" {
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
	if scheme != "name" || !core.IsNotFound(existing.Err) {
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
func (r Request) external(ctx context.Context, value string, wanted map[string]any) result {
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
	if r.Kind.Is != nil && !contexthelpers.IsMockResponses(ctx) && !r.Kind.Is(found.Data) {
		return r.fail(&core.WrongKindError{Resource: r.Kind.Name, Reference: r.Ref, ID: found.Data.ID()})
	}
	return r.update(ctx, found, wanted)
}

// update updates the found object, unless that would change nothing.
func (r Request) update(ctx context.Context, existing result, wanted map[string]any) result {
	current, err := DecodeObject(json.RawMessage(existing.Data.Bytes()))
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("upsert: %w", err), false)
	}
	if r.KeepExisting || !Changes(wanted, current) {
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

func (r Request) fail(err error) result {
	return op.Failed[jsonmodels.ManagedObject](r.wrap(err), false)
}

func (r Request) wrap(err error) error { return fmt.Errorf("upsert %q: %w", r.Ref, err) }

func withFound(meta map[string]any, found bool) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["found"] = found
	return meta
}
