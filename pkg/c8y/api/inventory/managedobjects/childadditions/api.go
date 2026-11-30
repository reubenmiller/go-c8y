package childadditions

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/child"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiManagedObjectChildAdditions = "/inventory/managedObjects/{id}/childAdditions"
var apiManagedObjectChildAddition = "/inventory/managedObjects/{id}/childAdditions/{child}"

const paramID = "id"
const paramChild = "child"

const resultProperty = httpcore.ResultPropertyChildReferences

// Service
type Service struct{ svc httpcore.Service }

func newService(common *httpcore.Service) *Service {
	return &Service{svc: *common}
}

type ListOptions child.ListOptions

// List child additions of a parent
func (s *Service) List(ctx context.Context, parentID string, opt ListOptions) op.Result[jsonmodels.ManagedObject] {
	return httpcore.ExecuteCollection(ctx, s.listB(parentID, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewManagedObject)
}

// ListAll returns an iterator for all child additions
func (s *Service) ListAll(ctx context.Context, parentID string, opts ListOptions) *pagination.Iterator[jsonmodels.ManagedObject] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.ManagedObject] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, parentID, o)
		},
		jsonmodels.NewManagedObject,
	)
}

func (s *Service) listB(parentID string, opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, parentID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiManagedObjectChildAdditions)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// Get existing child addition from a parent. The response is a managedObjectReference;
// its nested managedObject (the child) is returned.
func (s *Service) Get(ctx context.Context, parentID string, childID string) op.Result[jsonmodels.ManagedObject] {
	return httpcore.Execute(ctx, s.getB(parentID, childID), child.NewReferencedManagedObject)
}

func (s *Service) getB(parentID string, childID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, parentID).
		SetPathParam(paramChild, childID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjectChildAddition)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Create a new managed object and assign it as a child addition to an existing managed object
func (s *Service) Create(ctx context.Context, parentID string, body any) op.Result[jsonmodels.ManagedObject] {
	return httpcore.Execute(ctx, s.createB(parentID, body), jsonmodels.NewManagedObject)
}

func (s *Service) createB(parentID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(paramID, parentID).
		SetContentType(types.MimeTypeManagedObject).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiManagedObjectChildAdditions)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Assign an existing child addition to a managed object
// Assign a child addition to a parent managed object.
// A 409 response (already assigned) is treated as a duplicate (StatusDuplicate, Idempotent: true).
func (s *Service) Assign(ctx context.Context, parentID string, child any) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.assignB(parentID, child)).IgnoreConflict()
}

func (s *Service) assignB(parentID string, child any) *httpcore.TryRequest {
	contentType, body := model.FromManagedObjectChildReferences(child)
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetContentType(contentType).
		SetBody(body).
		SetPathParam(paramID, parentID).
		SetURL(apiManagedObjectChildAdditions)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Unassign removes a single child-addition reference from a parent managed object
// (DELETE …/childAdditions/{child}). A 404 response (already unassigned) is treated
// as skipped (StatusSkipped, Idempotent: true).
func (s *Service) Unassign(ctx context.Context, parentID string, childID string) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.unassignB(parentID, childID)).IgnoreNotFound()
}

func (s *Service) unassignB(parentID string, childID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, parentID).
		SetPathParam(paramChild, childID).
		SetURL(apiManagedObjectChildAddition)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
