package upsert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// Keyed is an upsert of a resource which is found by a key and is not a managed
// object, e.g. a user (the user name) or a retention rule (what it applies to).
type Keyed[T interface{ Bytes() []byte }] struct {
	// Resource and Key name the wanted resource in an error.
	Resource string
	Key      string

	// KeepExisting returns an existing resource as it is.
	KeepExisting bool

	// Wanted are the values of the update of an existing resource. Without them,
	// or when they would change nothing, no update is sent.
	Wanted map[string]any

	// Always sends the update also when Wanted would change nothing, e.g. because
	// it holds a value which the platform does not return.
	Always bool

	// Scalars are the keys of Wanted whose values the platform may store as
	// another JSON type, e.g. the number 5 as the text "5".
	Scalars []string

	// Normalize returns the current resource with the keys of a request, for one
	// which the platform returns in another shape. Optional.
	Normalize func(current map[string]any) map[string]any

	// UpdateBody returns the body of the update from the current resource. The
	// default is Wanted. With an error nothing is sent.
	UpdateBody func(current map[string]any) (any, error)

	// Find returns the resource of the key. found false with a result without an
	// error means that there is none, any other failure is a result with an error.
	Find func(ctx context.Context) (result op.Result[T], found bool)

	// Create creates the resource.
	Create func(ctx context.Context) op.Result[T]

	// Update updates the found resource.
	Update func(ctx context.Context, current T, body any) op.Result[T]
}

// Run creates or updates the resource as one deferred operation.
func (r Keyed[T]) Run(ctx context.Context) op.Result[T] {
	return Defer(ctx, r.Exec)
}

// Defer is the deferred operation of an upsert, for one which prepares its Keyed
// when it runs (e.g. a lookup of the tenant or of a device).
func Defer[T any](ctx context.Context, run func(context.Context) op.Result[T]) op.Result[T] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[T]{}, func(execCtx context.Context) op.Result[T] {
		return run(namelookup.Strict(execCtx))
	}), "operation", "upsert"))
}

// Exec creates or updates the resource now.
func (r Keyed[T]) Exec(ctx context.Context) op.Result[T] {
	lookupCtx := contexthelpers.ResolutionContext(ctx)
	existing, found := r.Find(lookupCtx)
	if existing.Err != nil {
		existing.Err = r.wrap(existing.Err)
		return existing
	}
	if found {
		return r.update(ctx, existing)
	}

	created := r.Create(ctx)
	if core.ErrHasStatus(created.Err, http.StatusConflict) {
		// someone else may have been faster
		again, found := r.Find(lookupCtx)
		if again.Err != nil {
			again.Err = r.wrap(again.Err)
			return again
		}
		if found {
			return r.update(ctx, again)
		}
	}
	if created.Err != nil {
		created.Err = r.wrap(created.Err)
	} else if !created.DryRun {
		created.Status = op.StatusCreated
	}
	created.Meta = withFound(created.Meta, false)
	return created
}

func (r Keyed[T]) update(ctx context.Context, existing op.Result[T]) op.Result[T] {
	current, err := DecodeObject(existing.Data.Bytes())
	if err != nil {
		return op.Failed[T](r.wrap(err), false)
	}
	if r.Normalize != nil {
		current = r.Normalize(current)
	}
	reason := ""
	switch {
	case r.KeepExisting:
		reason = "the " + r.Resource + " exists"
	case !r.Always && !Changes(r.asStored(current), current):
		reason = "no changes detected"
	}
	if reason != "" {
		skipped := op.Skipped(existing.Data, reason)
		skipped.HTTPStatus = existing.HTTPStatus
		skipped.RequestID = existing.RequestID
		skipped.Attempts = existing.Attempts
		skipped.Meta["found"] = true
		return skipped
	}
	var body any = r.Wanted
	if r.UpdateBody != nil {
		if body, err = r.UpdateBody(current); err != nil {
			return op.Failed[T](r.wrap(err), false)
		}
	}
	updated := r.Update(ctx, existing.Data, body)
	updated.Meta = withFound(updated.Meta, true)
	if updated.Err == nil {
		updated.Status = op.StatusUpdated
	} else {
		updated.Err = r.wrap(updated.Err)
	}
	return updated
}

// asStored returns Wanted with the Scalars in the JSON type of the current values.
func (r Keyed[T]) asStored(current map[string]any) map[string]any {
	wanted := maps.Clone(r.Wanted)
	for _, key := range r.Scalars {
		value, ok := wanted[key]
		if !ok {
			continue
		}
		text, ok := ScalarText(value)
		if !ok {
			continue
		}
		switch current[key].(type) {
		case string:
			wanted[key] = text
		case json.Number:
			if _, err := strconv.ParseFloat(text, 64); err == nil {
				wanted[key] = json.Number(text)
			}
		case bool:
			if text == "true" || text == "false" {
				wanted[key] = text == "true"
			}
		}
	}
	return wanted
}

func (r Keyed[T]) wrap(err error) error {
	return fmt.Errorf("upsert %s %q: %w", r.Resource, r.Key, err)
}

// ScalarText returns the text of a string, number or boolean.
func ScalarText(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

// Values returns the JSON object of the body of an upsert, empty without a body.
func Values(body any) (map[string]any, error) {
	raw, ok := body.([]byte)
	if !ok {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	values, err := DecodeObject(raw)
	if values == nil {
		values = map[string]any{}
	}
	return values, err
}

// Without returns a copy of the values without the keys, and without the
// properties which the platform sets.
func Without(values map[string]any, keys ...string) map[string]any {
	out := maps.Clone(values)
	maps.DeleteFunc(out, func(key string, _ any) bool {
		return slices.Contains(keys, key) || slices.Contains(readOnlyFields, key)
	})
	return out
}

// CheckName returns an error for a name which is empty or has a wildcard.
func CheckName(what, name string) error {
	if strings.TrimSpace(name) == "" {
		return core.EmptyReference(what)
	}
	if strings.Contains(name, "*") {
		return fmt.Errorf(`"*" is a wildcard and cannot be part of the %s`, what)
	}
	return nil
}

// CheckGiven returns an error when the body has another value for the property
// of the key, as the resource would not be found again.
func CheckGiven(values map[string]any, property, key string) error {
	if given, ok := values[property]; ok && given != any(key) {
		return fmt.Errorf("the body has another %s (%v), so the object would not be found again", property, given)
	}
	return nil
}

// CreateValues returns the body of a new resource: the values with the
// createFragments, and then the properties of the key.
func CreateValues(values map[string]any, createFragments []model.Fragment, key map[string]any) (map[string]any, error) {
	out := maps.Clone(values)
	if len(createFragments) > 0 {
		raw, err := json.Marshal(out)
		if err != nil {
			return nil, err
		}
		if raw, err = model.MergeFragments(raw, createFragments); err != nil {
			return nil, err
		}
		if out, err = Values(raw); err != nil {
			return nil, err
		}
	}
	maps.Copy(out, key)
	return out, nil
}

// Only returns the one item which match accepts, and found false when there is
// none. A second one is an error, and so is a failed page: nothing is known
// about the resources then.
func Only[T interface{ ID() string }](resource, key string, items iter.Seq2[T, error], match func(T) bool) (op.Result[T], bool) {
	var found T
	ids := []string{}
	for item, err := range items {
		if err != nil {
			return op.Failed[T](core.WrapLookup(resource, key, err), false), false
		}
		if !match(item) {
			continue
		}
		if item.ID() == "" {
			return op.Failed[T](core.WrapLookup(resource, key, errors.New("the lookup returned an object without an id")), false), false
		}
		// a page can hold an item of the page before it, when one was added
		if slices.Contains(ids, item.ID()) {
			continue
		}
		found = item
		if ids = append(ids, item.ID()); len(ids) > 1 {
			ambiguous := core.NewAmbiguousError(resource, key, ids, namelookup.AmbiguousFormat, resource, key, strings.Join(ids, ", "))
			return op.Failed[T](core.WrapLookup(resource, key, ambiguous), false), false
		}
	}
	if len(ids) == 0 {
		return op.Result[T]{}, false
	}
	return op.OK(found), true
}

// Get turns the result of the request for one resource into the answer of
// Keyed.Find: not found is no error.
func Get[T any](result op.Result[T]) (op.Result[T], bool) {
	if result.Err == nil {
		return result, true
	}
	if core.IsNotFound(result.Err) {
		return op.Result[T]{}, false
	}
	return result, false
}
