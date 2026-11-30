package retentionrules

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiRetentionRules = "/retention/retentions"
var apiRetentionRule = "/retention/retentions/{id}"

var paramID = "id"

const resultProperty = "retentionRules"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service provides api to manage retention rules
type Service struct {
	svc httpcore.Service
}

// ListOptions to filter the retention rules by
type ListOptions struct {
	pagination.PaginationOptions
}

// Retrieve all login options available in the tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.RetentionRule] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewRetentionRule)
}

// ListAll returns an iterator for all retention rules
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.RetentionRule] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.RetentionRule] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewRetentionRule,
	)
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiRetentionRules)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// Get a retention rule
func (s *Service) Get(ctx context.Context, ID string) op.Result[jsonmodels.RetentionRule] {
	return httpcore.Execute(ctx, s.getB(ID), jsonmodels.NewRetentionRule)
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetURL(apiRetentionRule)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Create a retention rule
func (s *Service) Create(ctx context.Context, body any) op.Result[jsonmodels.RetentionRule] {
	return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewRetentionRule)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiRetentionRules)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Update a retention rule
func (s *Service) Update(ctx context.Context, ID string, body any) op.Result[jsonmodels.RetentionRule] {
	return httpcore.Execute(ctx, s.updateB(ID, body), jsonmodels.NewRetentionRule)
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetBody(body).
		SetURL(apiRetentionRule)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Delete a retention rule
func (s *Service) Delete(ctx context.Context, ID string) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(ID)).IgnoreNotFound()
}

func (s *Service) deleteB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetURL(apiRetentionRule)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
