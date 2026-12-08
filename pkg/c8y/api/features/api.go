package features

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features/tenantoverrides"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiFeatures = "/features"
var apiFeature = "/features/{key}"

// apiFeatureByTenant is the per-tenant feature-toggle override endpoint. The
// platform requires it for mutating a tenant's value (PUT/DELETE); the plain
// apiFeature path is read-only for the current tenant.
var apiFeatureByTenant = "/features/{key}/by-tenant"

var paramKey = "key"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:     *s,
		Tenants: servicefactory.New[*tenantoverrides.Service](s),
	}
}

// FeatureCollect is the list of the features of the tenant, as the platform
// returns it.
type FeatureCollect []model.Feature

// Service provides api to managed features in Cumulocity
type Service struct {
	svc     httpcore.Service
	Tenants *tenantoverrides.Service
}

// ListOptions are the options to list a feature. It has no fields yet.
type ListOptions struct{}

// List retrieves all the features for the current tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Feature] {
	return httpcore.ExecuteCollection(ctx, s.listB(), "", "", jsonmodels.NewFeature)
}

func (s *Service) listB() *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiFeatures)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetOptions are the options to get a feature. It has no fields yet.
type GetOptions struct{}

// Get a feature
func (s *Service) Get(ctx context.Context, key string, opt GetOptions) op.Result[jsonmodels.Feature] {
	return httpcore.Execute(ctx, s.getB(key), jsonmodels.NewFeature)
}

func (s *Service) getB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetURL(apiFeature)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a feature.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update a feature
func (s *Service) Update(ctx context.Context, key string, opt UpdateOptions) op.Result[jsonmodels.Feature] {
	return httpcore.Execute(ctx, s.updateB(key, opt.Body), jsonmodels.NewFeature)
}

func (s *Service) updateB(key string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetBody(body).
		SetURL(apiFeatureByTenant)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// EnableOptions are the options of [Service.Enable]. It has no fields yet.
type EnableOptions struct{}

// Enable a feature
func (s *Service) Enable(ctx context.Context, key string, opt EnableOptions) op.Result[jsonmodels.Feature] {
	return httpcore.Execute(ctx, s.updateB(key, &model.Feature{
		Active: true,
	}), jsonmodels.NewFeature)
}

// DisableOptions are the options of [Service.Disable]. It has no fields yet.
type DisableOptions struct{}

// Disable a feature
func (s *Service) Disable(ctx context.Context, key string, opt DisableOptions) op.Result[jsonmodels.Feature] {
	return httpcore.Execute(ctx, s.updateB(key, &model.Feature{
		Active: false,
	}), jsonmodels.NewFeature)
}

// DeleteOptions are the options to delete a feature. It has no fields yet.
type DeleteOptions struct{}

// Delete removes the feature override for the current tenant.
func (s *Service) Delete(ctx context.Context, key string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(key))
}

func (s *Service) deleteB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramKey, key).
		SetURL(apiFeatureByTenant)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
