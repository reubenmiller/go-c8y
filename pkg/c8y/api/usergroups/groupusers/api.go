// Package groupusers manages the users that belong to a user group: the member
// collection hanging off a group (/user/{tenant}/groups/{group}/users). It is
// the group-side counterpart of the role reference services (UserRoles.Groups /
// UserRoles.Users) and is wired on the client as UserGroups.Users.
package groupusers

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

var apiGroupUsers = "/user/{tenantId}/groups/{groupId}/users"
var apiGroupUser = "/user/{tenantId}/groups/{groupId}/users/{userId}"

var paramGroupID = "groupId"
var paramUserID = "userId"

// resultProperty is the JSON path used to extract the member users from a user
// reference collection response. The response format is:
//
//	{ references: [{ self: ..., user: {...} }] }
//
// Each item is plucked down to its embedded user, matching the v1
// listGroupMembership surface (a collection of users, not of references).
const resultProperty = "references.#.user"

func newService(s *httpcore.Service, r membership.Resolvers) *Service {
	return &Service{
		svc:       *s,
		resolvers: r,
	}
}

// Service provides api to manage the users that belong to a user group.
//
// The group and the user of each method are references: a group is an id or a
// "name:<name>" reference, a user is an id (the user name), a self link or a
// name with "*" wildcards. They are resolved as the ResolveID methods of
// UserGroups and Users do.
type Service struct {
	svc       httpcore.Service
	resolvers membership.Resolvers
}

// ListOptions to list the users belonging to a specific user group.
type ListOptions struct {
	// Tenant is the tenant the group belongs to. Defaults to the current tenant.
	Tenant string `url:"-"`
	pagination.PaginationOptions
}

// List retrieves the users belonging to a user group (an id or a
// "name:<name>" reference) in a specific tenant (opt.Tenant). Each item is the
// embedded user; the reference wrapper is unwrapped.
func (s *Service) List(ctx context.Context, group string, opt ListOptions) op.Result[jsonmodels.User] {
	group, err := s.resolvers.ResolveGroup(ctx, opt.Tenant, group)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.User](err)
	}
	return httpcore.ExecuteCollection(ctx, s.listB(group, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewUser)
}

// ListAll returns an iterator over all users belonging to a group, automatically paginating.
// The group is resolved for each page.
func (s *Service) ListAll(ctx context.Context, group string, opt ListOptions) *pagination.Iterator[jsonmodels.User] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.User] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, group, o)
		},
		jsonmodels.NewUser,
	)
}

func (s *Service) listB(group string, opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupID, group).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiGroupUsers)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// AssignUserOptions are the options of [Service.AssignUser].
type AssignUserOptions struct {
	// Tenant is the tenant the group and the user belong to. Defaults to the
	// current tenant.
	Tenant string `url:"-"`

	// Body is the user reference document, sent as it is except for
	// "user.self", which the SDK sets from the user parameter. It is used as it
	// is when the user parameter is empty (a body which brings its own
	// { "user": { "self": "<user self link>" } }).
	Body any `url:"-"`
}

// AssignUser adds a user to a user group and returns the created reference.
// group is an id or a "name:<name>" reference. user is a user id, a self link
// or a name with wildcards; the SDK sends { "user": { "self": "<self link>" } }
// over opt.Body. A self link is sent unchanged, an id is turned into the self
// link of the user in the tenant without a request. An empty user sends
// opt.Body as it is.
// An already-assigned user (409 Conflict) is an error; add .IgnoreConflict() to
// treat it as a duplicate.
func (s *Service) AssignUser(ctx context.Context, group, user string, opt AssignUserOptions) op.Result[jsonmodels.UserReference] {
	group, err := s.resolvers.ResolveGroup(ctx, opt.Tenant, group)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.UserReference](err)
	}
	self, err := s.resolvers.UserSelfLink(ctx, &s.svc, opt.Tenant, user)
	if err != nil {
		return op.Failed[jsonmodels.UserReference](err, false)
	}
	body, err := bodydoc.Apply(opt.Body, []bodydoc.Value{{Path: "user.self", Value: self}}, nil)
	if err != nil {
		return op.Failed[jsonmodels.UserReference](err, false)
	}
	return httpcore.Execute(ctx, s.assignUserB(group, opt.Tenant, body), jsonmodels.NewUserReference)
}

func (s *Service) assignUserB(group, tenant string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeUserReference).
		SetPathParam(core.PathParamTenantID, tenant).
		SetPathParam(paramGroupID, group).
		SetBody(body).
		SetURL(apiGroupUsers)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UnassignUserOptions are the options of [Service.UnassignUser].
type UnassignUserOptions struct {
	// Tenant is the tenant the group and the user belong to. Defaults to the
	// current tenant.
	Tenant string `url:"-"`
}

// UnassignUser removes a user from a user group. group and user are references
// as in [Service.AssignUser]; a self link of the user is reduced to the id. A
// missing membership (404) is an error; add .IgnoreNotFound() to treat it as
// done.
func (s *Service) UnassignUser(ctx context.Context, group, user string, opt UnassignUserOptions) op.Result[core.NoContent] {
	group, err := s.resolvers.ResolveGroup(ctx, opt.Tenant, group)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	user, err = s.resolvers.ResolveUser(ctx, opt.Tenant, user)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.unassignUserB(group, user, opt))
}

func (s *Service) unassignUserB(group, user string, opt UnassignUserOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupID, group).
		SetPathParam(paramUserID, user).
		SetURL(apiGroupUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register1(newService) }
