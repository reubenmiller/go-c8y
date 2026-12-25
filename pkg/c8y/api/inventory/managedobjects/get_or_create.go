package managedobjects

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// defaultExternalIDType is the external ID type of an "ext:" reference which
// does not name one.
const defaultExternalIDType = upsert.DefaultExternalIDType

// GetOrCreate returns the managed object which ref names and creates one from
// opt when there is none.
//
// The result has Status [op.StatusCreated] when it created the managed object
// and [op.StatusOK] when it found one (the Status is [op.StatusDuplicate] in
// the 409 case of an "ext:" reference, below), and Meta["found"] is a bool
// (true when it found one).
//
// The ref is an id or a resolver form:
//   - "name:dev01" (see ByName) looks the managed object up by name. A
//     non-empty opt.Type narrows the lookup to that type.
//   - "ext:c8y_Serial:ABC123" (see ByExternalID) looks it up by external
//     identity and, when there is none, creates the managed object together
//     with the identity in one request. If another client bound the identity
//     first (409), the result is that managed object with Status=Duplicate;
//     nothing is created or deleted. Older platforms which reject externalIds
//     on create get the managed object created and the identity assigned in a
//     second request.
//   - "query:has(c8y_IsDevice)" (see ByQuery) looks it up with an inventory
//     query; "has(fragment)" replaces the former GetOrCreateByFragment.
//   - any other reference (an id, or a prefix registered with RegisterResolver)
//     is resolved and read with Get; a reference which matches nothing creates
//     the managed object.
//
// opt is what Create would send.
//
// A "name:" or "query:" reference which matches more than one managed object
// fails with an error for which api.IsAmbiguous is true and creates nothing.
// With the lookup mode api.NameLookupFirstMatch (see api.NameLookup) a name takes
// the first match.
//
// Only a not found result creates: a reference which matches nothing, or an
// identity or managed object which answers 404. Any other lookup error (401,
// 500, a refused connection, a timeout) ends the call with that error, which
// names the reference, and nothing is created.
//
// In a dry run ([api.WithDryRun]) the lookup and the read of the found object
// are sent for real, so the result says what a real run would do. The create
// is not sent, and its result has ID() == core.DryRunID, so test Result.DryRun
// before you use the id.
//
//	result := client.ManagedObjects.GetOrCreate(ctx,
//	    managedobjects.ByName("dev01"),
//	    managedobjects.CreateOptions{Name: "dev01", Type: "c8y_Device"})
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.ManagedObject]{}, func(execCtx context.Context) op.Result[jsonmodels.ManagedObject] {
		if ref == "" {
			return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("%w: the reference of the managed object to get or create is empty", core.ErrEmptyID), false)
		}
		body, err := opt.Document()
		if err != nil {
			return op.Failed[jsonmodels.ManagedObject](err, false)
		}

		scheme, value, _ := strings.Cut(ref, ":")
		switch scheme {
		case "ext":
			// ext:<type>:<external id>
			externalIDType, externalID, ok := strings.Cut(value, ":")
			if !ok {
				return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("invalid external ID reference %q, expected ext:type:externalId", ref), false)
			}
			externalIDType = refpart.Unescape(externalIDType)
			if externalIDType == "" {
				externalIDType = defaultExternalIDType
			}
			return s.executeGetOrCreateByExternalID(execCtx, externalIDType, externalID, body)
		case "name":
			return s.getOrCreateWithQuery(execCtx, ref, body, model.NewInventoryQuery().
				AddFilterEqStr("name", value).
				AddFilterEqStr("type", opt.Type).
				Build())
		case "query":
			return s.getOrCreateWithQuery(namelookup.Strict(execCtx), ref, body, model.NewInventoryQuery().AddFilterPart(value).Build())
		}
		return s.getOrCreateByRef(execCtx, ref, body)
	}), "operation", "getOrCreate"))
}

// lookupFailed names the reference in the error of a failed lookup. The result
// keeps its status, request and the cause (errors.Is and errors.As still
// match it).
func lookupFailed[T any](ref string, r op.Result[T]) op.Result[T] {
	r.Err = fmt.Errorf("getOrCreate %q: %w", ref, r.Err)
	return r
}

// getOrCreateWithQuery returns the first managed object matching query and
// creates one from body when there is none. The search is sent in a dry run,
// the create is not.
func (s *Service) getOrCreateWithQuery(ctx context.Context, ref string, body any, query string) op.Result[jsonmodels.ManagedObject] {
	searchOpts := ListOptions{}
	searchOpts.PageSize = namelookup.PageSize(ctx, s.svc.NameLookup)
	searchOpts.Query = query

	listResult := s.List(ctxhelpers.ResolutionContext(ctx), searchOpts)
	if listResult.Err != nil {
		return lookupFailed(ref, listResult)
	}
	if _, err := namelookup.First(ctx, s.svc.NameLookup, "managed object", ref, listResult.Data.Iter()); err != nil {
		listResult.Err = err
		return lookupFailed(ref, listResult)
	}
	for item := range listResult.Data.Iter() {
		result := op.OK(jsonmodels.NewManagedObject(item.Bytes()))
		result.HTTPStatus = listResult.HTTPStatus
		result.RequestID = listResult.RequestID
		result.Attempts = listResult.Attempts
		result.Meta["query"] = query
		result.Meta["found"] = true
		return result
	}

	created := s.Create(ctx, CreateOptions{Body: body})
	if created.Meta == nil {
		created.Meta = map[string]any{}
	}
	created.Meta["query"] = query
	created.Meta["found"] = false
	return created
}

// getOrCreateByRef resolves ref (an id or a registered resolver) and reads the
// managed object; a reference which matches nothing creates it from body. Any
// other failure is returned as it is, with the reference in its text. The
// lookup and the read are sent in a dry run.
func (s *Service) getOrCreateByRef(ctx context.Context, ref string, body any) op.Result[jsonmodels.ManagedObject] {
	got := s.Get(ctxhelpers.ResolutionContext(ctx), ref, GetOptions{})
	if got.Err == nil {
		got.Meta["found"] = true
		return got
	}
	if !core.IsNotFound(got.Err) {
		return lookupFailed(ref, got)
	}
	created := s.Create(ctx, CreateOptions{Body: body})
	if created.Meta == nil {
		created.Meta = map[string]any{}
	}
	created.Meta["found"] = false
	return created
}

// withFound sets Meta["found"] on a copy of meta (which may be nil).
func withFound(meta map[string]any, found bool) map[string]any {
	out := maps.Clone(meta)
	if out == nil {
		out = map[string]any{}
	}
	out["found"] = found
	return out
}

// externalIDState tracks the workflow state for GetOrCreateByExternalID
type externalIDState struct {
	// Input parameters
	externalID     string
	externalIDType string
	body           any
	service        *Service

	// Workflow state
	managedObject jsonmodels.ManagedObject
	found         bool
	created       bool
	duplicate     bool

	// identityAssigned is true when the create request bound the external ID
	// itself (externalIds on create), so no separate identity request is needed.
	identityAssigned bool
	// orphanDeleted is true when the fallback path deleted a managed object it
	// created because another client bound the external ID first.
	orphanDeleted bool

	// dryRun is the dry-run result of the create: the call reports it as it is.
	dryRun *op.Result[jsonmodels.ManagedObject]

	// Error tracking
	err        error
	httpStatus int

	// attempts is the Attempts of the last request which the call sent: the
	// read of the found object, or the create or the identity request.
	attempts int
}

// executeGetOrCreateByExternalID looks up the managed object bound to the
// external identity and creates it, with the identity, when there is none.
//
// Flow:
//  1. Try to get the managed object by its external identity
//  2. If found, return it with Status=OK and Meta["found"]=true
//  3. If not found, create the managed object with the external ID in one
//     request (externalIds on create) and return Status=Created,
//     Meta["found"]=false.
//  4. If another client bound the external ID first (409), return its managed
//     object with Status=Duplicate. Nothing is created or deleted.
//
// On older platforms that reject externalIds on create, it falls back to
// creating the managed object and then assigning the identity.
func (s *Service) executeGetOrCreateByExternalID(
	ctx context.Context,
	externalIDType, externalID string,
	body any,
) op.Result[jsonmodels.ManagedObject] {

	// Initialize state
	state := &externalIDState{
		externalID:     externalID,
		externalIDType: externalIDType,
		body:           body,
		service:        s,
	}

	// Step 1: Lookup by external identity
	lookup := func(ctx context.Context, st *externalIDState) (*externalIDState, error) {
		if st.err != nil {
			return st, st.err
		}

		// The lookup and the read are sent in a dry run: only the create is not.
		lookupCtx := ctxhelpers.ResolutionContext(ctx)
		ref := "ext:" + st.externalIDType + ":" + st.externalID
		identResult := st.service.identityService.Get(lookupCtx, st.externalIDType, st.externalID, identity.GetOptions{})

		st.attempts = identResult.Attempts
		if identResult.Err != nil {
			if core.IsNotFound(identResult.Err) {
				// No identity yet: the next step creates it
				return st, nil
			}
			// Any other error ends the call: nothing is created
			st.err = lookupFailed(ref, identResult).Err
			st.httpStatus = identResult.HTTPStatus
			return st, st.err
		}

		// Identity exists, get the managed object
		moID := identResult.Data.ManagedObjectID()
		getResult := st.service.Get(lookupCtx, moID, GetOptions{})
		st.attempts = getResult.Attempts
		if getResult.Err != nil {
			st.err = lookupFailed(ref, getResult).Err
			st.httpStatus = getResult.HTTPStatus
			return st, getResult.Err
		}

		st.managedObject = getResult.Data
		st.found = true
		st.httpStatus = getResult.HTTPStatus
		return st, nil
	}

	// Step 2: Create managed object if not found
	create := func(ctx context.Context, st *externalIDState) (*externalIDState, error) {
		if st.err != nil || st.found {
			return st, st.err
		}

		// Create the managed object and bind the external ID in one request.
		createResult := st.service.Create(ctx, CreateOptions{Body: WithExternalIDs(st.body, ExternalID{
			Type:       st.externalIDType,
			ExternalID: st.externalID,
		})})
		st.attempts = createResult.Attempts
		if createResult.Err == nil && createResult.DryRun {
			// Nothing was created, so there is no identity to assign.
			createResult.Meta = withFound(createResult.Meta, false)
			st.dryRun = &createResult
			return st, nil
		}
		if createResult.Err == nil {
			st.managedObject = createResult.Data
			st.created = true
			st.identityAssigned = true
			st.httpStatus = createResult.HTTPStatus
			return st, nil
		}

		// Another client bound the external ID first: return its object.
		// Nothing was created, so there is nothing to clean up.
		if createResult.HTTPStatus == http.StatusConflict {
			return st, st.loadExisting(ctx)
		}

		// Older platforms reject the externalIds field: create without it and
		// bind the identity in a separate request (assignIdentity step).
		if externalIDsUnsupported(createResult.Err) {
			createResult = st.service.Create(ctx, CreateOptions{Body: st.body})
			st.attempts = createResult.Attempts
			if createResult.Err == nil {
				st.managedObject = createResult.Data
				st.created = true
				st.httpStatus = createResult.HTTPStatus
				return st, nil
			}
		}

		st.err = createResult.Err
		st.httpStatus = createResult.HTTPStatus
		return st, createResult.Err
	}

	// Step 3: Assign external identity
	assignIdentity := func(ctx context.Context, st *externalIDState) (*externalIDState, error) {
		if st.err != nil || st.found || st.duplicate || st.identityAssigned || st.dryRun != nil {
			return st, st.err
		}

		moID := st.managedObject.ID()
		// The external id is bound to another managed object when this is a 409:
		// keep the error whatever options the caller set, so the conflict
		// branch below removes the new managed object and returns the existing one.
		identResult := st.service.identityService.Create(ctx, moID, identity.CreateOptions{
			ExternalID: st.externalID,
			Type:       st.externalIDType,
		})

		st.attempts = identResult.Attempts
		if identResult.Err == nil {
			// Success
			return st, nil
		}

		// Identity assignment failed
		if identResult.HTTPStatus == 409 {
			// Conflict: identity already exists
			// Delete the newly created MO
			_ = st.service.Delete(ctx, moID, DeleteOptions{})

			// Fetch the existing managed object
			lookupResult := st.service.identityService.Get(ctx, st.externalIDType, st.externalID, identity.GetOptions{})
			st.attempts = lookupResult.Attempts
			if lookupResult.Err != nil {
				st.err = fmt.Errorf("identity conflict but failed to retrieve existing managed object: %w", identResult.Err)
				return st, st.err
			}

			existingMOID := lookupResult.Data.ManagedObjectID()
			getResult := st.service.Get(ctx, existingMOID, GetOptions{})
			st.attempts = getResult.Attempts
			if getResult.Err != nil {
				st.err = fmt.Errorf("identity conflict but failed to retrieve existing managed object: %w", getResult.Err)
				return st, st.err
			}

			st.managedObject = getResult.Data
			st.created = false
			st.duplicate = true
			st.orphanDeleted = true
			st.httpStatus = 409
			return st, nil
		}

		// Other failure - cleanup the created managed object
		deleteResult := st.service.Delete(ctx, moID, DeleteOptions{}).IgnoreNotFound()
		if deleteResult.Err != nil {
			st.err = fmt.Errorf("failed to assign identity and cleanup failed: identity error: %w, delete error: %v", identResult.Err, deleteResult.Err) //nolint:errorlint // the second error is described, not wrapped
		} else {
			st.err = fmt.Errorf("failed to assign identity (managed object deleted): %w", identResult.Err)
		}
		st.httpStatus = identResult.HTTPStatus
		return st, st.err
	}

	// Execute pipeline
	pipeline := op.Pipe(lookup, create, assignIdentity)
	finalState, _ := pipeline(ctx, state)

	// Convert state to Result
	if finalState.err != nil {
		return op.WithAttempts(op.WithMeta(op.WithMeta(op.WithHTTPStatus(httpcore.FailedBefore[jsonmodels.ManagedObject](finalState.err), finalState.httpStatus), "externalID", finalState.externalID), "externalIDType", finalState.externalIDType), finalState.attempts)
	}

	if finalState.dryRun != nil {
		return *finalState.dryRun
	}

	// The result reports the Attempts of the last request the call sent.
	return op.WithAttempts(finalResult(finalState), finalState.attempts)
}

// finalResult is the result of a finished call which did not fail or dry-run.
func finalResult(finalState *externalIDState) op.Result[jsonmodels.ManagedObject] {
	if finalState.duplicate {
		return op.WithHTTPStatus(op.Duplicate(finalState.managedObject, map[string]any{
			"externalID":      finalState.externalID,
			"externalIDType":  finalState.externalIDType,
			"orphanedDeleted": finalState.orphanDeleted,
		}), finalState.httpStatus)
	}

	if finalState.created {
		return op.WithHTTPStatus(op.Created(finalState.managedObject, map[string]any{
			"externalID":       finalState.externalID,
			"externalIDType":   finalState.externalIDType,
			"identityAssigned": true,
			"atomicCreate":     finalState.identityAssigned,
			"found":            false,
		}), finalState.httpStatus)
	}

	return op.WithHTTPStatus(op.OK(finalState.managedObject, map[string]any{
		"externalID":     finalState.externalID,
		"externalIDType": finalState.externalIDType,
		"found":          true,
		"lookupMethod":   "externalIdentity",
	}), finalState.httpStatus)
}
