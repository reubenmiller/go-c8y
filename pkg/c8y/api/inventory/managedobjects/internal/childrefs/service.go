package childrefs

import (
	"context"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/child"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

const (
	paramID    = "id"
	paramChild = "child"
)

// Service is the implementation of the three child reference services
// (childAdditions, childAssets and childDevices), which differ only in the
// path of the collection. The public services wrap it.
type Service struct {
	svc        httpcore.Service
	collection string
	item       string
}

// New creates the service of the child collection of a managed object from
// the path of the collection and the path of one child reference in it. The
// public services pass their paths as literals, so the API drift check sees
// them. The path parameters are {id} (the parent) and {child}.
func New(svc *httpcore.Service, collectionPath, itemPath string) *Service {
	return &Service{svc: *svc, collection: collectionPath, item: itemPath}
}

// collectionPath is the path of the child collection of a parent.
func (s *Service) collectionPath() string {
	return s.collection
}

// itemPath is the path of one child reference.
func (s *Service) itemPath() string {
	return s.item
}

// List the children of a parent.
func (s *Service) List(ctx context.Context, parentID string, opt child.ListOptions) op.Result[jsonmodels.ManagedObject] {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, parentID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(s.collectionPath())
	tr := httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyChildReferences)
	return httpcore.ExecuteCollection(ctx, tr, httpcore.ResultPropertyChildReferences, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// ListAll returns an iterator for all children of a parent.
func (s *Service) ListAll(ctx context.Context, parentID string, opt child.ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.ManagedObject] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, parentID, o)
		},
		jsonmodels.NewManagedObject,
	)
}

// Get a child of a parent. The response is a managedObjectReference; its
// nested managedObject (the child) is returned.
func (s *Service) Get(ctx context.Context, parentID, childID string) op.Result[jsonmodels.ManagedObject] {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, parentID).
		SetPathParam(paramChild, childID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(s.itemPath())
	return s.executeReference(ctx, req)
}

// executeReference sends req, which is answered with a managedObjectReference.
// The data of the result is the nested managedObject; the whole reference is in
// Result.Response.
func (s *Service) executeReference(ctx context.Context, req *resty.Request) op.Result[jsonmodels.ManagedObject] {
	try := httpcore.NewTryRequest(s.svc.Client, req)
	try.KeepResponse = true
	return httpcore.Execute(ctx, try, child.NewReferencedManagedObject)
}

// Create a new managed object and assign it as a child of the parent.
func (s *Service) Create(ctx context.Context, parentID string, body any) op.Result[jsonmodels.ManagedObject] {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(paramID, parentID).
		SetContentType(types.MimeTypeManagedObject).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(s.collectionPath())
	return httpcore.Execute(ctx, httpcore.NewTryRequest(s.svc.Client, req), jsonmodels.NewManagedObject)
}

// Assign an existing managed object to the parent. A 409 response (already
// assigned) is an error; add .IgnoreConflict() to treat it as a duplicate
// (StatusDuplicate, Idempotent: true). The result is the assigned child of the
// reference which the platform returns (its id and self link).
func (s *Service) Assign(ctx context.Context, parentID string, childID string) op.Result[jsonmodels.ManagedObject] {
	if childID == "" {
		return httpcore.FailedBefore[jsonmodels.ManagedObject](fmt.Errorf("%w: ChildID of the assign request to %s", core.ErrEmptyID, s.collectionPath()))
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetContentType(types.MimeTypeManagedObjectReference).
		SetBody(model.NewManagedObjectReference(childID)).
		SetPathParam(paramID, parentID).
		SetURL(s.collectionPath())
	return s.executeReference(ctx, req)
}

// Unassign removes a single child reference from the parent. A 404 response
// (already unassigned) is an error; add .IgnoreNotFound() to treat it as
// skipped (StatusSkipped, Idempotent: true).
func (s *Service) Unassign(ctx context.Context, parentID, childID string) op.Result[core.NoContent] {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, parentID).
		SetPathParam(paramChild, childID).
		SetURL(s.itemPath())
	return httpcore.ExecuteNoContent(ctx, httpcore.NewTryRequest(s.svc.Client, req))
}

// UnassignMany removes several child references from the parent in one request
// (DELETE on the collection with a reference collection body).
func (s *Service) UnassignMany(ctx context.Context, parentID string, childIDs ...string) op.Result[core.NoContent] {
	req := s.svc.Client.R().SetMethod(resty.MethodDelete).SetURL(s.collectionPath())
	return httpcore.ExecuteNoContent(ctx, WithReferences(s.svc, req, paramID, parentID, childIDs))
}
