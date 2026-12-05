// Package deployments manages the deployments of the Deployment Manager
// (/service/deployment-admin-api/deployments). A deployment is identified by
// its key.
//
// Reach it from a client with client.DeploymentManager.Deployments.
package deployments

import (
	"context"
	"strconv"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiDeployments = "/service/deployment-admin-api/deployments"
var apiDeployment = "/service/deployment-admin-api/deployments/{key}"
var apiGateConfiguration = "/service/deployment-admin-api/deployments/{key}/gate-configuration"
var apiStatistics = "/service/deployment-admin-api/deployments/{key}/statistics"

const paramKey = "key"

const resultProperty = "deployments"

// Service manages Deployment Manager deployments.
type Service struct {
	svc httpcore.Service
}

func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// ListOptions filters the deployments.
type ListOptions struct {
	// GateController selects the deployments of a gate controller.
	GateController string `url:"gateController,omitempty"`

	// Status selects the deployments with one of the statuses.
	Status []types.DeploymentStatus `url:"status,omitempty"`

	// ExcludeStatuses leaves out the deployments with one of the statuses.
	ExcludeStatuses []types.DeploymentStatus `url:"excludeStatuses,omitempty"`

	// Search selects the deployments whose name or key contain every word.
	Search string `url:"search,omitempty"`

	// SortBy is CREATED (default), LAST_UPDATED, NAME, STATUS, KEY or PRIORITY_RESOLUTION.
	SortBy string `url:"sortBy,omitempty"`

	// Order is asc (default) or desc.
	Order string `url:"order,omitempty"`

	// WithFleetStatistics adds the latest fleet statistics to each deployment.
	WithFleetStatistics bool `url:"withFleetStatistics,omitempty"`

	// HasFleetStatistics selects the deployments with (true) or without
	// (false) fleet statistics; nil selects both.
	HasFleetStatistics *bool `url:"hasFleetStatistics,omitempty"`

	pagination.PaginationOptions
}

// List returns a page of deployments.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Deployment] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewDeployment)
}

// ListAll returns an iterator over every deployment matching opts.
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.Deployment] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Deployment] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewDeployment,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiDeployments)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options of [Service.Get].
type GetOptions struct{}

// Get returns a deployment by key.
func (s *Service) Get(ctx context.Context, key string, opt GetOptions) op.Result[jsonmodels.Deployment] {
	return httpcore.Execute(ctx, s.getB(key), jsonmodels.NewDeployment)
}

func (s *Service) getB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetURL(apiDeployment)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options of [Service.Create].
type CreateOptions struct {
	// Body is the deployment: key, name and gateController are required;
	// description, priorityResolution, allowClientSuppliedPriority,
	// gateConfiguration and safetyConditions are optional.
	Body any `url:"-"`
}

// Create creates a deployment. A deployment with the key that exists already
// is a 409 error (deployment/conflict); deployment/writeConflict is a 409 too,
// for a write which lost a race and is worth retrying.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Deployment] {
	return httpcore.Execute(ctx, s.createB(opt), jsonmodels.NewDeployment)
}

func (s *Service) createB(opt CreateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(opt.Body).
		SetURL(apiDeployments)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options of [Service.Update].
type UpdateOptions struct {
	// Body holds the fields to change (name, description, status,
	// statusReason, gateController, gateConfiguration,
	// allowClientSuppliedPriority, safetyConditions).
	Body any `url:"-"`

	// Replace replaces the deployment as a whole: the optional fields which
	// the body leaves out are cleared.
	Replace bool `url:"replace,omitempty"`

	// IfMatch is the gateConfigurationRevision the body's gateConfiguration
	// replaces (sent as the If-Match header); a revision which moved since is
	// refused with 412.
	IfMatch string `url:"-"`
}

// Update changes a deployment (a partial update unless opt.Replace is set).
func (s *Service) Update(ctx context.Context, key string, opt UpdateOptions) op.Result[jsonmodels.Deployment] {
	return httpcore.Execute(ctx, s.updateB(key, opt), jsonmodels.NewDeployment)
}

func (s *Service) updateB(key string, opt UpdateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetBody(opt.Body).
		SetURL(apiDeployment)
	if opt.IfMatch != "" {
		req.SetHeader("If-Match", entityTag(opt.IfMatch))
	}
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options of [Service.Delete].
type DeleteOptions struct{}

// Delete deletes a deployment and its target states. A deployment which does
// not exist is a not-found error; add .IgnoreNotFound() to skip it
// (op.StatusSkipped).
func (s *Service) Delete(ctx context.Context, key string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(key))
}

func (s *Service) deleteB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramKey, key).
		SetURL(apiDeployment)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetGateConfigurationOptions are the options of [Service.GetGateConfiguration].
type GetGateConfigurationOptions struct{}

// GetGateConfiguration returns the gate configuration of a deployment with
// its revision (gateConfiguration is null at revision 0 when none is set).
func (s *Service) GetGateConfiguration(ctx context.Context, key string, opt GetGateConfigurationOptions) op.Result[jsonmodels.DeploymentGateConfiguration] {
	return httpcore.Execute(ctx, s.getGateConfigurationB(key), jsonmodels.NewDeploymentGateConfiguration)
}

func (s *Service) getGateConfigurationB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetURL(apiGateConfiguration)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateGateConfigurationOptions are the options of [Service.UpdateGateConfiguration].
type UpdateGateConfigurationOptions struct {
	// Body is {"gateConfiguration": {...}}; a null or missing
	// gateConfiguration clears it.
	Body any `url:"-"`

	// IfMatch is the revision being replaced (required by the API).
	IfMatch string `url:"-"`
}

// UpdateGateConfiguration replaces the gate configuration of a deployment if
// its revision is still opt.IfMatch.
func (s *Service) UpdateGateConfiguration(ctx context.Context, key string, opt UpdateGateConfigurationOptions) op.Result[jsonmodels.DeploymentGateConfiguration] {
	return httpcore.Execute(ctx, s.updateGateConfigurationB(key, opt), jsonmodels.NewDeploymentGateConfiguration)
}

func (s *Service) updateGateConfigurationB(key string, opt UpdateGateConfigurationOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("If-Match", entityTag(opt.IfMatch)).
		SetPathParam(paramKey, key).
		SetBody(opt.Body).
		SetURL(apiGateConfiguration)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetStatisticsOptions are the options of [Service.GetStatistics].
type GetStatisticsOptions struct{}

// GetStatistics returns the latest fleet statistics of a deployment. A
// deployment which has not been collected yet answers 404.
func (s *Service) GetStatistics(ctx context.Context, key string, opt GetStatisticsOptions) op.Result[jsonmodels.DeploymentFleetStatistics] {
	return httpcore.Execute(ctx, s.getStatisticsB(key), jsonmodels.NewDeploymentFleetStatistics)
}

func (s *Service) getStatisticsB(key string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, key).
		SetURL(apiStatistics)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// entityTag quotes a revision as an entity tag ("7"), unless it is quoted already.
func entityTag(revision string) string {
	if len(revision) >= 2 && revision[0] == '"' && revision[len(revision)-1] == '"' {
		return revision
	}
	if len(revision) > 2 && revision[:3] == `W/"` {
		return revision
	}
	return strconv.Quote(revision)
}

func init() { servicefactory.Register(newService) }
