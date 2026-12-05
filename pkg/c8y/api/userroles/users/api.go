package users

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

var apiUserRoles = "/user/{tenantId}/users/{userId}/roles"
var apiUserRole = "/user/{tenantId}/users/{userId}/roles/{roleId}"

var paramUserId = "userId"
var paramRoleId = "roleId"

// resultProperty is the JSON path used to extract the role references from the
// role reference collection response. The response format is:
// { references: [{ self: ..., role: {...} }] }
const resultProperty = "references"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service provides api to manage the roles assigned to a user.
type Service struct {
	svc httpcore.Service
}

// ListOptions to list the role references assigned to a specific user.
type ListOptions struct {
	// Tenant is the tenant the user belongs to. Defaults to the current tenant.
	Tenant string `url:"-"`
	// UserID is the ID of the user whose role references are listed.
	UserID string `url:"-"`
	pagination.PaginationOptions
}

// List retrieves the role references assigned to a specific user (by a given user ID)
// in a specific tenant (by a given tenant ID).
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.RoleReference] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewRoleReference)
}

// ListAll returns an iterator over all role references assigned to a user, automatically paginating.
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.RoleReference] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.RoleReference] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewRoleReference,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserId, opt.UserID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiUserRoles)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// AssignRoleOptions are the options of [Service.AssignRole].
type AssignRoleOptions struct {
	Tenant string `url:"-"`
	UserID string `url:"-"`

	// Body is the role reference document, sent as it is:
	// { "role": { "self": "<role self link>" } }.
	Body any `url:"-"`
}

// AssignRole assigns a role to a user. The body (opt.Body) is the role
// reference document ({ "role": { "self": "<role self link>" } }); the created
// reference is returned.
// An already-assigned role (409 Conflict) is an error; add .IgnoreConflict() to treat it as a duplicate.
func (s *Service) AssignRole(ctx context.Context, opt AssignRoleOptions) op.Result[jsonmodels.RoleReference] {
	return httpcore.Execute(ctx, s.assignRoleB(opt), jsonmodels.NewRoleReference)
}

func (s *Service) assignRoleB(opt AssignRoleOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserId, opt.UserID).
		SetBody(opt.Body).
		SetURL(apiUserRoles)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

type UnassignRoleOptions struct {
	Tenant string `url:"-"`
	UserID string `url:"-"`
	RoleID string `url:"-"`
}

// UnassignRole removes a role from a user. A missing role reference (404) is
// an error; add .IgnoreNotFound() to treat it as done.
func (s *Service) UnassignRole(ctx context.Context, opt UnassignRoleOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.unassignRoleB(opt))
}

func (s *Service) unassignRoleB(opt UnassignRoleOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserId, opt.UserID).
		SetPathParam(paramRoleId, opt.RoleID).
		SetURL(apiUserRole)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
