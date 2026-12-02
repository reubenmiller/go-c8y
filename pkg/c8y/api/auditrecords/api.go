package auditrecords

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiAuditRecords = "/audit/auditRecords"
var apiAuditRecord = "/audit/auditRecords/{id}"

var paramID = "id"

const resultProperty = "auditRecords"

// Service provides api to get/set/delete audit entries in Cumulocity
type Service struct{ svc httpcore.Service }

func newService(common *httpcore.Service) *Service {
	return &Service{svc: *common}
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go.
// (Revert is added via the overlay's extraFields: the server supports it but the OAS
// omits the parameter.)

// List the audit records
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.AuditRecord] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewAuditRecord)
}

// ListAll returns an iterator for all audit records
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.AuditRecord] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.AuditRecord] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewAuditRecord,
	)
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiAuditRecords)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get an audit record. It has no fields yet.
type GetOptions struct{}

// Get an audit record
func (s *Service) Get(ctx context.Context, ID string, opt GetOptions) op.Result[jsonmodels.AuditRecord] {
	return httpcore.Execute(ctx, s.getB(ID), jsonmodels.NewAuditRecord)
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiAuditRecord)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create an audit record.
type CreateOptions struct {
	// Body is the request body: a map, a json.RawMessage, a jsonmodels value or
	// any value which marshals to a JSON object. It is sent as it is.
	Body any
}

// Create an audit record. The body of the request is opt.Body.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.AuditRecord] {
	return httpcore.Execute(ctx, s.createB(opt.Body), jsonmodels.NewAuditRecord)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiAuditRecords)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
