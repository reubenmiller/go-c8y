package tenantoverrides

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiFeatureByTenant = "/features/{key}/by-tenant"
var apiFeatureForTenant = "/features/{key}/by-tenant/{tenantId}"

const paramKey = "key"

// featureToggleValue is the request body for setting a feature toggle override.
type featureToggleValue struct {
	Active bool `json:"active"`
}

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service provides API access to per-tenant feature toggle overrides.
type Service struct {
	svc httpcore.Service
}

// ListOptions are the options to list a feature override. It has no fields yet.
type ListOptions struct{}

// List retrieves all per-tenant value overrides for a given feature key.
// Requires management tenant.
func (s *Service) List(ctx context.Context, key string, opt ListOptions) op.Result[jsonmodels.Feature] {
	return httpcore.ExecuteCollection(ctx, s.listB(key), "", "", jsonmodels.NewFeature)
}

func (s *Service) listB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetURL(apiFeatureByTenant)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// SetOptions are the options of [Service.Set].
type SetOptions struct {
	// Active is the value of the feature toggle override. The zero value
	// (false) disables the feature.
	Active bool
}

// Set sets the feature toggle override for the current tenant to opt.Active.
func (s *Service) Set(ctx context.Context, key string, opt SetOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.setB(key, opt.Active))
}

func (s *Service) setB(key string, active bool) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetBody(&featureToggleValue{Active: active}).
		SetURL(apiFeatureByTenant)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// EnableOptions are the options of [Service.Enable]. It has no fields yet.
type EnableOptions struct{}

// Enable enables the feature toggle for the current tenant.
func (s *Service) Enable(ctx context.Context, key string, opt EnableOptions) op.Result[core.NoContent] {
	return s.Set(ctx, key, SetOptions{Active: true})
}

// DisableOptions are the options of [Service.Disable]. It has no fields yet.
type DisableOptions struct{}

// Disable disables the feature toggle for the current tenant.
func (s *Service) Disable(ctx context.Context, key string, opt DisableOptions) op.Result[core.NoContent] {
	return s.Set(ctx, key, SetOptions{Active: false})
}

// DeleteOptions are the options to delete a feature override. It has no fields yet.
type DeleteOptions struct{}

// Delete removes the feature toggle override for the current tenant.
func (s *Service) Delete(ctx context.Context, key string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(key)).IgnoreNotFound()
}

func (s *Service) deleteB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramKey, key).
		SetURL(apiFeatureByTenant)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// SetForTenantOptions are the options of [Service.SetForTenant].
type SetForTenantOptions struct {
	// Active is the value of the feature toggle override. The zero value
	// (false) disables the feature.
	Active bool
}

// SetForTenant sets the feature toggle override for a specific tenant to
// opt.Active. Requires management tenant.
func (s *Service) SetForTenant(ctx context.Context, key string, tenantID string, opt SetForTenantOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.setForTenantB(key, tenantID, opt.Active))
}

func (s *Service) setForTenantB(key string, tenantID string, active bool) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetPathParam(core.PathParamTenantID, tenantID).
		SetBody(&featureToggleValue{Active: active}).
		SetURL(apiFeatureForTenant)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// EnableForTenantOptions are the options of [Service.EnableForTenant]. It has no fields yet.
type EnableForTenantOptions struct{}

// EnableForTenant enables the feature toggle for a specific tenant.
// Requires management tenant.
func (s *Service) EnableForTenant(ctx context.Context, key string, tenantID string, opt EnableForTenantOptions) op.Result[core.NoContent] {
	return s.SetForTenant(ctx, key, tenantID, SetForTenantOptions{Active: true})
}

// DisableForTenantOptions are the options of [Service.DisableForTenant]. It has no fields yet.
type DisableForTenantOptions struct{}

// DisableForTenant disables the feature toggle for a specific tenant.
// Requires management tenant.
func (s *Service) DisableForTenant(ctx context.Context, key string, tenantID string, opt DisableForTenantOptions) op.Result[core.NoContent] {
	return s.SetForTenant(ctx, key, tenantID, SetForTenantOptions{Active: false})
}

// DeleteForTenantOptions are the options of [Service.DeleteForTenant]. It has no fields yet.
type DeleteForTenantOptions struct{}

// DeleteForTenant removes the feature toggle override for a specific tenant.
// Requires management tenant.
func (s *Service) DeleteForTenant(ctx context.Context, key string, tenantID string, opt DeleteForTenantOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteForTenantB(key, tenantID)).IgnoreNotFound()
}

func (s *Service) deleteForTenantB(key string, tenantID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramKey, key).
		SetPathParam(core.PathParamTenantID, tenantID).
		SetURL(apiFeatureForTenant)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
