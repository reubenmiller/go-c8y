package managedobjects

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// UpsertOptions are the options of [Service.Upsert]. Body, Name, Type and
// Fragments are the wanted state and work as those of CreateOptions.
type UpsertOptions struct {
	// Body is the base document of the request.
	Body any

	// Name sets the "name" key when it is not empty.
	Name string

	// Type sets the "type" key when it is not empty.
	Type string

	// Fragments are custom top-level fields, deep-merged into the body.
	Fragments []model.Fragment

	// CreateFragments are only sent when the managed object is created, so an
	// update does not reset them.
	CreateFragments []model.Fragment

	// KeepExisting returns a managed object which exists as it is, and only
	// creates a missing one.
	KeepExisting bool
}

// Document returns the wanted state: Body with the typed fields applied (see
// CreateOptions.Document). It does not hold the CreateFragments.
func (opt UpsertOptions) Document() (any, error) {
	return document(opt.Body, opt.Name, opt.Type, opt.Fragments)
}

// Upsert updates the managed object which ref names, and creates it when there
// is none. Calling it again with the same options changes nothing.
//
// The result has one of these states, and Meta["found"] is a bool (false when it
// was created):
//   - [op.StatusCreated]: there was none, and it was created.
//   - [op.StatusUpdated]: it was found and updated. The update sends the options
//     only, so other fragments keep their value. A fragment of the options
//     replaces the whole fragment, and null removes it, as with Update.
//   - [op.StatusSkipped]: it was found and an update would change nothing, so
//     none was sent. This is also the state of any found object with
//     KeepExisting.
//
// The ref says how to find the managed object. It has to be a key which the
// created object also has, else each call would create one more:
//   - "ext:<type>:<external id>" (see ByExternalID) is the safest key. The
//     object is created together with its external id, and the platform accepts
//     an external id once, so callers at the same time do not create two.
//   - "name:dev01" (see ByName). An object without a name in the options gets
//     this one, and another name in the options is an error. More than one match is
//     always an error, and "*" is not accepted, as it is a wildcard of the lookup.
//     Names are not unique: two callers at the same time can both create one.
//   - "deviceext:" and "devicename:" (see ByDeviceExternalID and ByDeviceName)
//     are the same for devices only.
//   - an id, a query or a prefix registered with RegisterResolver only updates.
//     When nothing matches, the call fails with the not found error, as the
//     created object would not match the reference either.
//
// Any lookup error other than not found ends the call, and nothing is sent. In a
// dry run the lookup and the read are sent for real, the create or the update is
// not.
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.ManagedObject] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.ManagedObject]{}, func(execCtx context.Context) op.Result[jsonmodels.ManagedObject] {
		return s.upsert(namelookup.Strict(execCtx), source.ParseRef(ref), opt)
	}), "operation", "upsert"))
}

func (s *Service) upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.ManagedObject] {
	fail := func(err error) op.Result[jsonmodels.ManagedObject] {
		return op.Failed[jsonmodels.ManagedObject](upsertError(ref, err), false)
	}
	if strings.TrimSpace(ref) == "" {
		return fail(core.EmptyReference("managed object reference"))
	}
	body, err := opt.Document()
	if err != nil {
		return fail(err)
	}
	wanted, err := decodeObject(body)
	if err != nil {
		return fail(err)
	}

	scheme, value, _ := strings.Cut(ref, ":")
	canCreate := false
	name := ""
	switch scheme {
	case "name", SchemeDeviceName:
		if strings.TrimSpace(value) == "" {
			return fail(core.EmptyReference("managed object name"))
		}
		if strings.Contains(value, "*") {
			return fail(errors.New(`"*" is a wildcard and cannot be part of the name`))
		}
		if given, ok := wanted["name"]; !ok {
			name = value
		} else if given != value {
			return fail(fmt.Errorf("the body has another name (%v), so the object would not be found again. Use an external id or an id to rename it", given))
		}
		canCreate = true
	case "ext", SchemeDeviceExternalID:
		canCreate = true
	}
	create := func() (any, error) {
		return document(body, name, "", opt.CreateFragments)
	}

	if scheme == "ext" || scheme == SchemeDeviceExternalID {
		return s.upsertByExternalID(ctx, ref, value, scheme == SchemeDeviceExternalID, body, wanted, create, opt.KeepExisting)
	}

	existing := s.Get(ctxhelpers.ResolutionContext(ctx), ref, GetOptions{})
	if existing.Err == nil {
		return s.updateExisting(ctx, existing, body, wanted, opt.KeepExisting)
	}
	if !canCreate || !core.IsNotFound(existing.Err) {
		existing.Err = upsertError(ref, existing.Err)
		return existing
	}
	createBody, err := create()
	if err != nil {
		return fail(err)
	}
	created := s.Create(ctx, CreateOptions{Body: createBody})
	created.Meta = withFound(created.Meta, false)
	return created
}

// upsertByExternalID is Upsert for "<type>:<external id>". GetOrCreate looks the
// object up and creates it with the external id. It also returns the object
// when another client was first.
func (s *Service) upsertByExternalID(ctx context.Context, ref, value string, device bool, body any, wanted map[string]any, create func() (any, error), keep bool) op.Result[jsonmodels.ManagedObject] {
	fail := func(err error) op.Result[jsonmodels.ManagedObject] {
		return op.Failed[jsonmodels.ManagedObject](upsertError(ref, err), false)
	}
	typ, externalID, ok := strings.Cut(value, ":")
	if !ok {
		return fail(errors.New("invalid external ID format, expected ext:type:externalId"))
	}
	if strings.TrimSpace(externalID) == "" {
		return fail(core.EmptyReference("external ID"))
	}
	if typ = refpart.Unescape(typ); typ == "" {
		typ = defaultExternalIDType
	}
	createBody, err := create()
	if err != nil {
		return fail(err)
	}
	result := s.executeGetOrCreateByExternalID(ctx, typ, externalID, createBody)
	if result.Err != nil || result.DryRun || result.Status == op.StatusCreated {
		return result
	}
	if device && !ctxhelpers.IsMockResponses(ctx) && !deviceKind.Is(result.Data) {
		return fail(&core.WrongKindError{Resource: deviceKind.Name, Reference: ByExternalID(typ, externalID), ID: result.Data.ID()})
	}
	return s.updateExisting(ctx, result, body, wanted, keep)
}

// upsertError names the reference as the caller gives it: "name:x" for a
// "devicename:x", which Devices.Upsert makes of it.
func upsertError(ref string, err error) error {
	for _, scheme := range []string{SchemeDeviceName, SchemeDeviceExternalID, SchemeDeviceQuery} {
		if strings.HasPrefix(ref, scheme+":") {
			ref = strings.TrimPrefix(ref, "device")
			break
		}
	}
	return fmt.Errorf("upsert %q: %w", ref, err)
}

// updateExisting updates the found object, unless that would change nothing.
func (s *Service) updateExisting(ctx context.Context, existing op.Result[jsonmodels.ManagedObject], body any, wanted map[string]any, keep bool) op.Result[jsonmodels.ManagedObject] {
	current, err := decodeObject(json.RawMessage(existing.Data.Bytes()))
	if err != nil {
		return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("upsert: %w", err), false)
	}
	if keep || !updateChanges(wanted, current) {
		reason := "no changes detected"
		if keep {
			reason = "the managed object exists"
		}
		result := op.Skipped(existing.Data, reason)
		result.HTTPStatus = existing.HTTPStatus
		result.RequestID = existing.RequestID
		result.Attempts = existing.Attempts
		result.Meta["found"] = true
		return result
	}
	updated := s.Update(ctx, existing.Data.ID(), UpdateOptions{Body: body})
	updated.Meta = withFound(updated.Meta, true)
	if updated.Err == nil {
		updated.Status = op.StatusUpdated
	}
	return updated
}

// readOnlyFields are set by the platform. A body which is a copy of another
// managed object holds them, and they are no reason for an update.
var readOnlyFields = []string{
	"id", "self", "creationTime", "lastUpdated",
	"additionParents", "assetParents", "deviceParents",
	"childAdditions", "childAssets", "childDevices",
}

// updateChanges reports whether an update with the wanted fields would change
// the current managed object. An update replaces each top-level fragment, so
// they are compared as a whole: a nested key which is missing in the wanted
// fragment is a change.
func updateChanges(wanted, current map[string]any) bool {
	for key, value := range wanted {
		if slices.Contains(readOnlyFields, key) {
			continue
		}
		// null removes the fragment, so a missing one is what is wanted
		if !equalJSON(value, current[key]) {
			return true
		}
	}
	return false
}

// decodeObject returns the JSON object of a body. Numbers keep their text, so
// large ones are not rounded.
func decodeObject(body any) (map[string]any, error) {
	raw, err := rawJSON(body)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var out map[string]any
	if err := decoder.Decode(&out); err != nil {
		return nil, fmt.Errorf("the body of a managed object has to be a JSON object: %w", err)
	}
	return out, nil
}

// equalJSON compares two decoded JSON values. Numbers are equal when their
// value is, e.g. 1 and 1.0.
func equalJSON(a, b any) bool {
	switch a := a.(type) {
	case json.Number:
		b, ok := b.(json.Number)
		return ok && equalNumber(a, b)
	case map[string]any:
		b, ok := b.(map[string]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for key, value := range a {
			other, exists := b[key]
			if !exists || !equalJSON(value, other) {
				return false
			}
		}
		return true
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, equalJSON)
	}
	// string, bool or nil. A map or slice in b is never equal, and is not compared.
	switch b.(type) {
	case map[string]any, []any:
		return false
	}
	return a == b
}

func equalNumber(a, b json.Number) bool {
	if a == b {
		return true
	}
	// a large exponent would need a large amount of memory
	if len(a) > 64 || len(b) > 64 || strings.ContainsAny(string(a+b), "eE") {
		x, errX := a.Float64()
		y, errY := b.Float64()
		return errX == nil && errY == nil && x == y
	}
	x, okX := new(big.Rat).SetString(string(a))
	y, okY := new(big.Rat).SetString(string(b))
	return okX && okY && x.Cmp(y) == 0
}
