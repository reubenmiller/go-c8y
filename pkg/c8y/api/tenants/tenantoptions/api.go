package tenantoptions

import (
	"context"
	"encoding/json"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiTenantOptions = "/tenant/options"
var apiTenantOption = "/tenant/options/{category}/{key}"
var apiTenantOptionEditable = "/tenant/options/{category}/{key}/editable"
var apiTenantOptionByCategory = "/tenant/options/{category}"

const paramKey = "key"
const paramCategory = "category"

const resultProperty = "options"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service api to interact with tenant options
// type Service httpcore.Service
type Service struct {
	svc httpcore.Service
}

// ListOptions tenant options filter
type ListOptions struct {
	// Pagination options
	pagination.PaginationOptions
}

// List tenant options
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.TenantOption] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewTenantOption)
}

// ListAll returns an iterator for all tenant options
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.TenantOption] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.TenantOption] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewTenantOption,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiTenantOptions)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// CreateOptions are the options of [Service.Create].
type CreateOptions struct {
	// Body is the request body, sent as it is (category, key and value).
	Body any `url:"-"`
}

// Create a tenant option. The body of the request is opt.Body.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.TenantOption] {
	return httpcore.Execute(ctx, s.createB(opt.Body), jsonmodels.NewTenantOption)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTenantOptions)
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

// GetOptions are the options of [Service.Get]. It has no fields yet.
type GetOptions struct{}

// Get a tenant option
func (s *Service) Get(ctx context.Context, category, key string, opt GetOptions) op.Result[jsonmodels.TenantOption] {
	return httpcore.Execute(ctx, s.getB(category, key), jsonmodels.NewTenantOption)
}

func (s *Service) getB(category, key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramCategory, category).
		SetPathParam(paramKey, key).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTenantOption)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options of [Service.Update].
type UpdateOptions struct {
	// Body is the request body, sent as it is (the value).
	Body any `url:"-"`
}

// Update a tenant option. The body of the request is opt.Body.
func (s *Service) Update(ctx context.Context, category, key string, opt UpdateOptions) op.Result[jsonmodels.TenantOption] {
	return httpcore.Execute(ctx, s.updateB(category, key, opt), jsonmodels.NewTenantOption)
}

func (s *Service) updateB(category, key string, opt UpdateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramCategory, category).
		SetPathParam(paramKey, key).
		SetBody(opt.Body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTenantOption)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateEditableFlagOptions are the options of [Service.UpdateEditableFlag].
type UpdateEditableFlagOptions struct {
	// Unique identifier of a Cumulocity tenant.
	TargetTenant string `url:"targetTenant,omitempty"`

	// Indicates if option can be edited
	Editable bool `url:"-"`

	// Body is the request body, sent as it is instead of the body made of
	// Editable (e.g. to leave the value to the server's validation)
	Body any `url:"-"`
}

// UpdateEditableFlag updates the editable flag of a specific option (by a given category and key) on target tenant which determines if the option can be edited
func (s *Service) UpdateEditableFlag(ctx context.Context, category string, key string, opt UpdateEditableFlagOptions) op.Result[jsonmodels.TenantOption] {
	return httpcore.Execute(ctx, s.updateEditableFlagB(category, key, opt), jsonmodels.NewTenantOption)
}

func (s *Service) updateEditableFlagB(category string, key string, opt UpdateEditableFlagOptions) *httpcore.TryRequest {
	var body any = map[string]any{
		"editable": opt.Editable,
	}
	if opt.Body != nil {
		body = opt.Body
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramCategory, category).
		SetPathParam(paramKey, key).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTenantOptionEditable)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options of [Service.Delete]. It has no fields yet.
type DeleteOptions struct{}

// Delete a tenant option
func (s *Service) Delete(ctx context.Context, category, key string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(category, key, opt))
}

func (s *Service) deleteB(category, key string, opt DeleteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramCategory, category).
		SetPathParam(paramKey, key).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiTenantOption)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListByCategoryOptions tenant options filter
type ListByCategoryOptions struct {
	// Pagination options
	pagination.PaginationOptions
}

// ListByCategory lists tenant options by category
func (s *Service) ListByCategory(ctx context.Context, category string, opt ListByCategoryOptions) op.Result[map[string]string] {
	return httpcore.Execute(ctx, s.listByCategoryB(category, opt), func(b []byte) map[string]string {
		data := make(map[string]string)
		_ = json.Unmarshal(b, &data)
		return data
	})
}

func (s *Service) listByCategoryB(category string, opt ListByCategoryOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramCategory, category).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiTenantOptionByCategory)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// UpdateByCategoryOptions are the options of [Service.UpdateByCategory].
type UpdateByCategoryOptions struct {
	// Body is the options of the category: the key and the value of each.
	Body map[string]string `url:"-"`
}

// UpdateByCategory updates the options of a category
func (s *Service) UpdateByCategory(ctx context.Context, category string, opt UpdateByCategoryOptions) op.Result[map[string]string] {
	return httpcore.Execute(ctx, s.updateByCategoryOptionB(category, opt), func(b []byte) map[string]string {
		data := make(map[string]string)
		_ = json.Unmarshal(b, &data)
		return data
	})
}

func (s *Service) updateByCategoryOptionB(category string, opt UpdateByCategoryOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramCategory, category).
		SetBody(opt.Body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTenantOptionByCategory)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
