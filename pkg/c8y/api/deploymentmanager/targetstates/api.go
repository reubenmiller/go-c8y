// Package targetstates manages the versions of a Deployment Manager
// deployment, which the API calls target states
// (/service/deployment-admin-api/deployments/{key}/targetstates). A target
// state is identified by its version within its deployment.
//
// A target state is created as a draft (body "draft": true) or published
// right away. Only drafts can be updated; Publish makes a draft the active
// target state, Activate makes an earlier published one active again.
//
// Reach it from a client with client.DeploymentManager.TargetStates.
package targetstates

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

var apiTargetStates = "/service/deployment-admin-api/deployments/{key}/targetstates"
var apiTargetState = "/service/deployment-admin-api/deployments/{key}/targetstates/{version}"
var apiTargetStateLatest = "/service/deployment-admin-api/deployments/{key}/targetstates/latest"
var apiTargetStateActive = "/service/deployment-admin-api/deployments/{key}/targetstates/active"
var apiTargetStatePublish = "/service/deployment-admin-api/deployments/{key}/targetstates/{version}/publish"
var apiTargetStateActivate = "/service/deployment-admin-api/deployments/{key}/targetstates/{version}/activate"
var apiTargetStateThreshold = "/service/deployment-admin-api/deployments/{key}/targetstates/{version}/threshold"

const paramKey = "key"
const paramVersion = "version"

const resultProperty = "targetStates"

// Service manages the target states (versions) of Deployment Manager deployments.
type Service struct {
	svc httpcore.Service
}

func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// ListOptions filters the target states of a deployment.
type ListOptions struct {
	// Version selects the versions matching a regular expression.
	Version string `url:"version,omitempty"`

	// SortBy is CREATED (default), LAST_UPDATED, VERSION or STATUS.
	SortBy string `url:"sortBy,omitempty"`

	// Order is asc (default) or desc.
	Order string `url:"order,omitempty"`

	pagination.PaginationOptions
}

// List returns a page of the target states of a deployment.
func (s *Service) List(ctx context.Context, deploymentKey string, opt ListOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.ExecuteCollection(ctx, s.listB(deploymentKey, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewDeploymentTargetState)
}

// ListAll returns an iterator over every target state of a deployment matching opts.
func (s *Service) ListAll(ctx context.Context, deploymentKey string, opts ListOptions) *pagination.Iterator[jsonmodels.DeploymentTargetState] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.DeploymentTargetState] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, deploymentKey, o)
		},
		jsonmodels.NewDeploymentTargetState,
	)
}

func (s *Service) listB(deploymentKey string, opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, deploymentKey).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiTargetStates)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options of [Service.Get].
type GetOptions struct{}

// Get returns a target state by version.
func (s *Service) Get(ctx context.Context, deploymentKey string, version string, opt GetOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.Execute(ctx, s.getB(apiTargetState, deploymentKey, version), jsonmodels.NewDeploymentTargetState)
}

// GetLatestOptions are the options of [Service.GetLatest].
type GetLatestOptions struct{}

// GetLatest returns the most recently created target state of a deployment.
func (s *Service) GetLatest(ctx context.Context, deploymentKey string, opt GetLatestOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.Execute(ctx, s.getB(apiTargetStateLatest, deploymentKey, ""), jsonmodels.NewDeploymentTargetState)
}

// GetActiveOptions are the options of [Service.GetActive].
type GetActiveOptions struct{}

// GetActive returns the active target state of a deployment (404 when none is active).
func (s *Service) GetActive(ctx context.Context, deploymentKey string, opt GetActiveOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.Execute(ctx, s.getB(apiTargetStateActive, deploymentKey, ""), jsonmodels.NewDeploymentTargetState)
}

func (s *Service) getB(path, deploymentKey, version string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, deploymentKey).
		SetURL(path)
	if version != "" {
		req.SetPathParam(paramVersion, version)
	}
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options of [Service.Create].
type CreateOptions struct {
	// Body is the target state: version and modules are required,
	// description is optional, and "draft": true creates a draft instead of
	// publishing it right away.
	Body any `url:"-"`
}

// Create adds a target state to a deployment. Unless the body asks for a
// draft it is published: it becomes the active target state.
func (s *Service) Create(ctx context.Context, deploymentKey string, opt CreateOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.Execute(ctx, s.createB(deploymentKey, opt), jsonmodels.NewDeploymentTargetState)
}

func (s *Service) createB(deploymentKey string, opt CreateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, deploymentKey).
		SetBody(opt.Body).
		SetURL(apiTargetStates)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options of [Service.Update].
type UpdateOptions struct {
	// Body holds the fields to change (version, description, modules).
	Body any `url:"-"`
}

// Update changes a draft target state. A published target state is immutable
// (409).
func (s *Service) Update(ctx context.Context, deploymentKey string, version string, opt UpdateOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.Execute(ctx, s.updateB(deploymentKey, version, opt), jsonmodels.NewDeploymentTargetState)
}

func (s *Service) updateB(deploymentKey, version string, opt UpdateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, deploymentKey).
		SetPathParam(paramVersion, version).
		SetBody(opt.Body).
		SetURL(apiTargetState)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options of [Service.Delete].
type DeleteOptions struct{}

// Delete deletes a target state which is not the active one. A target state
// which does not exist is a not-found error; add .IgnoreNotFound() to skip it
// (op.StatusSkipped).
func (s *Service) Delete(ctx context.Context, deploymentKey string, version string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(deploymentKey, version))
}

func (s *Service) deleteB(deploymentKey, version string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramKey, deploymentKey).
		SetPathParam(paramVersion, version).
		SetURL(apiTargetState)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// PublishOptions are the options of [Service.Publish].
type PublishOptions struct{}

// Publish makes a draft target state immutable and the active one. It resets
// the rollout clock and clears the admission threshold.
func (s *Service) Publish(ctx context.Context, deploymentKey string, version string, opt PublishOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.Execute(ctx, s.postActionB(apiTargetStatePublish, deploymentKey, version), jsonmodels.NewDeploymentTargetState)
}

// ActivateOptions are the options of [Service.Activate].
type ActivateOptions struct{}

// Activate makes a published target state, other than the active one, the
// active one again (a rollback).
func (s *Service) Activate(ctx context.Context, deploymentKey string, version string, opt ActivateOptions) op.Result[jsonmodels.DeploymentTargetState] {
	return httpcore.Execute(ctx, s.postActionB(apiTargetStateActivate, deploymentKey, version), jsonmodels.NewDeploymentTargetState)
}

func (s *Service) postActionB(path, deploymentKey, version string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramKey, deploymentKey).
		SetPathParam(paramVersion, version).
		SetURL(path)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetThresholdOptions are the options of [Service.GetThreshold].
type GetThresholdOptions struct{}

// GetThreshold returns the admission threshold of a target state.
func (s *Service) GetThreshold(ctx context.Context, deploymentKey string, version string, opt GetThresholdOptions) op.Result[jsonmodels.DeploymentAdmissionThreshold] {
	return httpcore.Execute(ctx, s.getB(apiTargetStateThreshold, deploymentKey, version), jsonmodels.NewDeploymentAdmissionThreshold)
}

func init() { servicefactory.Register(newService) }
