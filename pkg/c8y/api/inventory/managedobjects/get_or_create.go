package managedobjects

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// defaultExternalIDType is the external ID type of an "ext:" reference which
// does not name one.
const defaultExternalIDType = "c8y_Serial"

// GetOrCreate returns the managed object which ref names and creates one from
// opt when there is none. The result has Meta["found"] set, and Status
// Created when the managed object was created.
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
//	result := client.ManagedObjects.GetOrCreate(ctx,
//	    managedobjects.ByName("dev01"),
//	    managedobjects.CreateOptions{Name: "dev01", Type: "c8y_Device"})
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.ManagedObject]{}, func(execCtx context.Context) op.Result[jsonmodels.ManagedObject] {
		if ref == "" {
			return op.Failed[jsonmodels.ManagedObject](fmt.Errorf("the reference of the managed object to get or create is empty"), false)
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
			if externalIDType == "" {
				externalIDType = defaultExternalIDType
			}
			return s.executeGetOrCreateByExternalID(execCtx, externalIDType, externalID, body)
		case "name":
			return s.getOrCreateWithQuery(execCtx, body, model.NewInventoryQuery().
				AddFilterEqStr("name", value).
				AddFilterEqStr("type", opt.Type).
				Build())
		case "query":
			return s.getOrCreateWithQuery(execCtx, body, model.NewInventoryQuery().AddFilterPart(value).Build())
		}
		return s.getOrCreateByRef(execCtx, ref, body)
	}), "operation", "getOrCreate"))
}

// getOrCreateWithQuery returns the first managed object matching query and
// creates one from body when there is none.
func (s *Service) getOrCreateWithQuery(ctx context.Context, body any, query string) op.Result[jsonmodels.ManagedObject] {
	finder := func(ctx context.Context) (op.Result[jsonmodels.ManagedObject], bool) {
		searchOpts := ListOptions{}
		searchOpts.PageSize = 1
		searchOpts.Query = query

		listResult := s.List(ctx, searchOpts)
		if listResult.Err != nil {
			return listResult, false
		}

		// Check if any items were found
		for item := range listResult.Data.Iter() {
			found := jsonmodels.NewManagedObject(item.Bytes())
			result := op.OK(found)
			result.HTTPStatus = listResult.HTTPStatus
			result.RequestID = listResult.RequestID
			result.Meta["query"] = query
			return result, true
		}

		return op.Result[jsonmodels.ManagedObject]{}, false
	}

	creator := func(ctx context.Context) op.Result[jsonmodels.ManagedObject] {
		createResult := s.Create(ctx, CreateOptions{Body: body})
		// Preserve the original result (including Failed status if creation failed)
		if createResult.Meta == nil {
			createResult.Meta = map[string]any{}
		}
		createResult.Meta["query"] = query
		return createResult
	}

	// Execute get-or-create pattern (automatically sets Meta["found"])
	return op.GetOrCreateR(ctx, finder, creator)
}

// getOrCreateByRef resolves ref (an id or a registered resolver) and reads the
// managed object; a reference which matches nothing creates it from body. Any
// other failure is returned as it is.
func (s *Service) getOrCreateByRef(ctx context.Context, ref string, body any) op.Result[jsonmodels.ManagedObject] {
	got := s.Get(ctx, ref, GetOptions{})
	if got.Err == nil {
		got.Meta["found"] = true
		return got
	}
	if !core.IsNotFound(got.Err) {
		return got
	}
	created := s.Create(ctx, CreateOptions{Body: body})
	if created.Meta == nil {
		created.Meta = map[string]any{}
	}
	created.Meta["found"] = false
	return created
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

	// Error tracking
	err        error
	httpStatus int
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

	// Initialise state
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

		identResult := st.service.identityService.Get(ctx, identity.IdentityOptions{
			ExternalID: st.externalID,
			Type:       st.externalIDType,
		})

		if identResult.Err != nil {
			// Identity not found - need to create
			return st, nil //nolint:nilerr // a failed lookup means there is no identity yet: the next step creates it
		}

		// Identity exists, get the managed object
		moID := identResult.Data.ManagedObjectID()
		getResult := st.service.Get(ctx, moID, GetOptions{})
		if getResult.Err != nil {
			st.err = getResult.Err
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
		if st.err != nil || st.found || st.duplicate || st.identityAssigned {
			return st, st.err
		}

		moID := st.managedObject.ID()
		// The external id is bound to another managed object when this is a 409:
		// keep the error whatever options the caller set, so the conflict
		// branch below removes the new managed object and returns the existing one.
		identResult := st.service.identityService.Create(ctxhelpers.WithConflictAsError(ctx, true), moID, identity.IdentityOptions{
			ExternalID: st.externalID,
			Type:       st.externalIDType,
		})

		if identResult.Err == nil {
			// Success
			return st, nil
		}

		// Identity assignment failed
		if identResult.HTTPStatus == 409 {
			// Conflict: identity already exists
			// Delete the newly created MO
			_ = st.service.Delete(ctxhelpers.InternalStep(ctx), moID, DeleteOptions{})

			// Fetch the existing managed object
			lookupResult := st.service.identityService.Get(ctx, identity.IdentityOptions{
				ExternalID: st.externalID,
				Type:       st.externalIDType,
			})
			if lookupResult.Err != nil {
				st.err = fmt.Errorf("identity conflict but failed to retrieve existing managed object: %w", identResult.Err)
				return st, st.err
			}

			existingMOID := lookupResult.Data.ManagedObjectID()
			getResult := st.service.Get(ctx, existingMOID, GetOptions{})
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
		deleteResult := st.service.Delete(ctxhelpers.InternalStep(ctx), moID, DeleteOptions{})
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
		return op.WithMeta(op.WithMeta(op.WithHTTPStatus(op.Failed[jsonmodels.ManagedObject](finalState.err, true), finalState.httpStatus), "externalID", finalState.externalID), "externalIDType", finalState.externalIDType)
	}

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
