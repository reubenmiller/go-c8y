// Package databroker provides access to Cumulocity data-broker connectors.
package databroker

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

var apiConnectors = "/databroker/connectors"
var apiConnector = "/databroker/connectors/{id}"

const paramID = "id"

const resultProperty = "connectors"

// Service interacts with data-broker connectors.
type Service struct {
	svc httpcore.Service
}

// newService creates a data-broker service.
func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// ListOptions filters data-broker connectors.
type ListOptions struct {
	pagination.PaginationOptions
}

// List returns a page of data-broker connectors.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.DatabrokerConnector] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewDatabrokerConnector)
}

// ListAll returns an iterator over all data-broker connectors.
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.DatabrokerConnector] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.DatabrokerConnector] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewDatabrokerConnector,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiConnectors)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get a data broker connector. It has no fields yet.
type GetOptions struct{}

// Get returns a data-broker connector by id.
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.DatabrokerConnector] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewDatabrokerConnector)
}

func (s *Service) getB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, id).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiConnector)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a data broker connector.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update updates a data-broker connector by id (e.g. its status).
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.DatabrokerConnector] {
	return httpcore.Execute(ctx, s.updateB(id, opt.Body), jsonmodels.NewDatabrokerConnector)
}

func (s *Service) updateB(id string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, id).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiConnector)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
