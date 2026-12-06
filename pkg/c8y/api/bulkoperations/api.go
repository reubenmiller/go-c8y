// Package bulkoperations provides a client service for the Cumulocity
// Bulk Operations API (/devicecontrol/bulkoperations).
//
// A bulk operation targets a group of devices with a single operation
// template. The platform fans out individual child operations to every
// device in the group according to the configured schedule and ramp.
//
// Required roles:
//   - ROLE_BULK_OPERATION_READ  - for read access (List, Get)
//   - ROLE_BULK_OPERATION_ADMIN - for write access (Create, Update, Delete)
package bulkoperations

import (
	"context"
	"fmt"
	"time"

	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

// apiBulkOperations is the collection endpoint for bulk operations.
var apiBulkOperations = "/devicecontrol/bulkoperations"

// apiBulkOperation is the single-item endpoint for bulk operations.
var apiBulkOperation = "/devicecontrol/bulkoperations/{id}"

// paramID is the path-parameter name used in apiBulkOperation.
var paramID = "id"

// resultProperty is the JSON key that wraps the array of bulk operations
// in a collection response.
const resultProperty = "bulkOperations"

// newService creates a new BulkOperations service backed by the provided
// httpcore.Service (HTTP client + tenant configuration).
func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s, groups: servicefactory.New[*devicegroups.Service](s)}
}

// Service provides access to the Cumulocity Bulk Operations API.
type Service struct {
	svc    httpcore.Service
	groups *devicegroups.Service
}

// ListOptions controls filtering and pagination of a bulk-operation list request.
type ListOptions struct {
	// WithDeleted includes CANCELLED bulk operations in the results.
	WithDeleted bool `url:"withDeleted,omitempty"`

	// DateFrom is the start date (or date and time) of the bulk operation.
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero"`

	// DateTo is the end date (or date and time) of the bulk operation.
	DateTo time.Time `url:"dateTo,omitempty,omitzero"`

	// GeneralStatus filters by the general status of the bulk operation
	// (e.g. SCHEDULED, EXECUTING, FAILED). Multiple values are OR-combined.
	GeneralStatus []types.BulkOperationGeneralStatus `url:"generalStatus,omitempty"`

	pagination.PaginationOptions
}

// List returns a single page of bulk operations.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.BulkOperation] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewBulkOperation)
}

// ListAll returns a lazy iterator that transparently pages through all
// bulk operations matching the given options.
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.BulkOperation] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.BulkOperation] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewBulkOperation,
	)
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiBulkOperations)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get a bulk operation. It has no fields yet.
type GetOptions struct{}

// Get retrieves a single bulk operation by its ID.
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.BulkOperation] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewBulkOperation)
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetURL(apiBulkOperation)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create a bulk operation.
type CreateOptions struct {
	// Body is the request body. It must contain at minimum groupId, startDate,
	// creationRamp and operationPrototype.
	//
	// Any serialisable value (struct, map[string]any, etc.) is accepted. A
	// device-group reference at "groupId" that is not an id (e.g. "My Group",
	// "name:My Group") is resolved to the group id first.
	Body any
}

// Create submits a new bulk operation. The body of the request is opt.Body.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.BulkOperation] {
	body, err := source.ResolveBodyRefs(ctx, opt.Body, s.resolveGroup, "groupId")
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.BulkOperation](err)
	}
	return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewBulkOperation)
}

func (s *Service) resolveGroup(ctx context.Context, ref string) (string, error) {
	if s.groups == nil {
		return "", fmt.Errorf("device groups service not configured")
	}
	return s.groups.ResolveID(ctxhelpers.ResolutionContext(ctx), ref, nil)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiBulkOperations)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a bulk operation.
type UpdateOptions struct {
	// Body is the request body, sent as it is. Updatable fields include status,
	// startDate, creationRamp and operationPrototype.
	Body any
}

// Update modifies an existing bulk operation. The body of the request is
// opt.Body.
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.BulkOperation] {
	return httpcore.Execute(ctx, s.updateB(id, opt.Body), jsonmodels.NewBulkOperation)
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetBody(body).
		SetURL(apiBulkOperation)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a bulk operation. It has no fields yet.
type DeleteOptions struct{}

// Delete removes a bulk operation by its ID. A 204 No Content response
// indicates success.
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id))
}

func (s *Service) deleteB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetURL(apiBulkOperation)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// --- Operations belonging to a bulk operation -------------------------------
//
// A bulk operation fans out into many individual device operations, served by
// the operations collection (/devicecontrol/operations) filtered by the
// bulkOperationId query parameter. The helpers below list those child
// operations straight from the BulkOperations service, so callers don't have to
// reach for the operations service and remember the filter name.

// apiOperations is the operations collection endpoint, used to list the
// individual operations spawned by a bulk operation.
var apiOperations = "/devicecontrol/operations"

// OperationsResultProperty is the JSON key that wraps the array of operations
// in a collection response.
const OperationsResultProperty = "operations"

// ListOperationsOptions controls filtering and pagination of the operations
// that belong to a single bulk operation.
type ListOperationsOptions struct {
	// BulkOperationID restricts the results to operations spawned by this bulk
	// operation. Without it the operations collection is returned unfiltered.
	BulkOperationID string `url:"bulkOperationId,omitempty"`

	// DateFrom is the start date (or date and time) of the operation.
	DateFrom time.Time `url:"dateFrom,omitempty,omitzero" layout:"2006-01-02T15:04:05.999999999Z07:00"`

	// DateTo is the end date (or date and time) of the operation.
	DateTo time.Time `url:"dateTo,omitempty,omitzero" layout:"2006-01-02T15:04:05.999999999Z07:00"`

	// Status filters by operation status: one of PENDING, EXECUTING,
	// SUCCESSFUL or FAILED.
	Status types.OperationStatus `url:"status,omitempty"`

	// Revert sorts operations newest-to-oldest. Only meaningful together with
	// DateFrom and/or DateTo.
	Revert bool `url:"revert,omitempty"`

	pagination.PaginationOptions
}

// ListOperations returns a single page of operations belonging to a bulk
// operation. Set BulkOperationID on opt to scope the results.
func (s *Service) ListOperations(ctx context.Context, opt ListOperationsOptions) op.Result[jsonmodels.Operation] {
	return httpcore.ExecuteCollection(ctx, s.listOperationsB(opt), OperationsResultProperty, types.ResponseFieldStatistics, jsonmodels.NewOperation)
}

// ListAllOperations returns a lazy iterator that transparently pages through
// all operations belonging to a bulk operation matching the given options.
func (s *Service) ListAllOperations(ctx context.Context, opts ListOperationsOptions) *pagination.Iterator[jsonmodels.Operation] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Operation] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.ListOperations(ctx, o)
		},
		jsonmodels.NewOperation,
	)
}

func (s *Service) listOperationsB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiOperations)
	return httpcore.NewTryRequest(s.svc.Client, req, OperationsResultProperty)
}

func init() { servicefactory.Register(newService) }
