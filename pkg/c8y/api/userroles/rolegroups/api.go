package rolegroups

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/bodydoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/membership"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiOuterRoles = "/user/{tenantId}/groups/{groupId}/roles"
var apiOuterRole = "/user/{tenantId}/groups/{groupId}/roles/{roleId}"

var paramGroupID = "groupId"
var paramRoleID = "roleId"

// resultProperty is the JSON path used to extract the role references from the
// role reference collection response. The response format is:
// { references: [{ self: ..., role: {...} }] }
const resultProperty = "references"

func newService(s *httpcore.Service, r membership.Resolvers) *Service {
	return &Service{
		svc:       *s,
		resolvers: r,
	}
}

// Service provides api to manage the roles assigned to a group.
//
// The group and the role of each method are references: an id or a "name:<name>" reference, a
// role is a role id (the role name), a self link or a name with "*" or "?"
// wildcards. They are resolved as the ResolveID methods of UserGroups and UserRoles do.
type Service struct {
	svc       httpcore.Service
	resolvers membership.Resolvers
}

// ListOptions to list the role references assigned to a specific group.
type ListOptions struct {
	// Tenant is the tenant the group belongs to. Defaults to the current tenant.
	Tenant string `url:"-"`
	pagination.PaginationOptions
}

// List retrieves the role references assigned to a group (an id or a "name:<name>" reference)
// in a specific tenant (opt.Tenant).
func (s *Service) List(ctx context.Context, group string, opt ListOptions) op.Result[jsonmodels.RoleReference] {
	group, err := s.resolvers.ResolveGroup(ctx, opt.Tenant, group)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.RoleReference](err)
	}
	return httpcore.ExecuteCollection(ctx, s.listB(group, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewRoleReference)
}

// ListAll returns an iterator over all role references assigned to a group, automatically paginating.
// The group is resolved for each page.
func (s *Service) ListAll(ctx context.Context, group string, opt ListOptions) *pagination.Iterator[jsonmodels.RoleReference] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.RoleReference] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, group, o)
		},
		jsonmodels.NewRoleReference,
	)
}

func (s *Service) listB(group string, opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupID, group).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiOuterRoles)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// AssignRoleOptions are the options of [Service.AssignRole].
type AssignRoleOptions struct {
	// Tenant is the tenant the group belongs to. Defaults to the current tenant.
	Tenant string `url:"-"`

	// Body is the role reference document, sent as it is except for
	// "role.self", which the SDK sets from the role parameter. It is used as it
	// is when the role parameter is empty (a body which brings its own
	// { "role": { "self": "<role self link>" } }).
	Body any `url:"-"`
}

// AssignRole assigns a role to a group and returns the created reference.
// group is an id or a "name:<name>" reference; role is a role id, a self link or a name with
// wildcards. The SDK sends { "role": { "self": "<self link>" } } over opt.Body.
// A self link is sent unchanged, an id is turned into the self link of the role
// without a request. An empty role sends opt.Body as it is.
// Assigning a role to a user twice is not an error of the platform (201 with the existing
// reference); for a group this is not measured, so use .IgnoreConflict() to accept a 409 too.
func (s *Service) AssignRole(ctx context.Context, group, role string, opt AssignRoleOptions) op.Result[jsonmodels.RoleReference] {
	group, err := s.resolvers.ResolveGroup(ctx, opt.Tenant, group)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.RoleReference](err)
	}
	self, err := s.resolvers.RoleSelfLink(ctx, &s.svc, opt.Tenant, role)
	if err != nil {
		return op.Failed[jsonmodels.RoleReference](err, false)
	}
	body, err := bodydoc.Apply(opt.Body, []bodydoc.Value{{Path: "role.self", Value: self}}, nil)
	if err != nil {
		return op.Failed[jsonmodels.RoleReference](err, false)
	}
	return httpcore.Execute(ctx, s.assignRoleB(group, opt.Tenant, body), jsonmodels.NewRoleReference)
}

func (s *Service) assignRoleB(group, tenant string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, tenant).
		SetPathParam(paramGroupID, group).
		SetBody(body).
		SetURL(apiOuterRoles)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UnassignRoleOptions are the options of [Service.UnassignRole].
type UnassignRoleOptions struct {
	// Tenant is the tenant the group belongs to. Defaults to the current tenant.
	Tenant string `url:"-"`
}

// UnassignRole removes a role from a group. group and role are references as in
// [Service.AssignRole]; a self link of the role is reduced to the id. A missing
// role reference (404) is an error; add .IgnoreNotFound() to treat it as done.
func (s *Service) UnassignRole(ctx context.Context, group, role string, opt UnassignRoleOptions) op.Result[core.NoContent] {
	group, err := s.resolvers.ResolveGroup(ctx, opt.Tenant, group)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	role, err = s.resolvers.ResolveRole(ctx, opt.Tenant, role)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.unassignRoleB(group, role, opt))
}

func (s *Service) unassignRoleB(group, role string, opt UnassignRoleOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupID, group).
		SetPathParam(paramRoleID, role).
		SetURL(apiOuterRole)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register1(newService) }
