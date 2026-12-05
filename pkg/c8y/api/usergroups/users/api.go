// Package users manages the users that belong to a user group: the member
// collection hanging off a group (/user/{tenant}/groups/{group}/users). It is
// the group-side counterpart of the role reference services (UserRoles.Groups /
// UserRoles.Users) and is wired on the client as UserGroups.Users.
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

var apiGroupUsers = "/user/{tenantId}/groups/{groupId}/users"
var apiGroupUser = "/user/{tenantId}/groups/{groupId}/users/{userId}"

var paramGroupId = "groupId"
var paramUserId = "userId"

// resultProperty is the JSON path used to extract the member users from a user
// reference collection response. The response format is:
//
//	{ references: [{ self: ..., user: {...} }] }
//
// Each item is plucked down to its embedded user, matching the v1
// listGroupMembership surface (a collection of users, not of references).
const resultProperty = "references.#.user"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service provides api to manage the users that belong to a user group.
type Service struct {
	svc httpcore.Service
}

// ListOptions to list the users belonging to a specific user group.
type ListOptions struct {
	// Tenant is the tenant the group belongs to. Defaults to the current tenant.
	Tenant string `url:"-"`
	// GroupID is the ID of the group whose member users are listed.
	GroupID string `url:"-"`
	pagination.PaginationOptions
}

// List retrieves the users belonging to a specific user group (by a given group
// ID) in a specific tenant (by a given tenant ID). Each item is the embedded
// user; the reference wrapper is unwrapped.
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.User] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewUser)
}

// ListAll returns an iterator over all users belonging to a group, automatically paginating.
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.User] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.User] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewUser,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupId, opt.GroupID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiGroupUsers)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// AssignUserOptions are the options of [Service.AssignUser].
type AssignUserOptions struct {
	Tenant  string `url:"-"`
	GroupID string `url:"-"`

	// Body is the user reference document, sent as it is:
	// { "user": { "self": "<user self link>" } }.
	Body any `url:"-"`
}

// AssignUser adds a user to a user group. The body (opt.Body) is the user
// reference document ({ "user": { "self": "<user self link>" } }); the created
// reference is returned.
// An already-assigned user (409 Conflict) is an error; add .IgnoreConflict() to
// treat it as a duplicate.
func (s *Service) AssignUser(ctx context.Context, opt AssignUserOptions) op.Result[jsonmodels.UserReference] {
	return httpcore.Execute(ctx, s.assignUserB(opt), jsonmodels.NewUserReference)
}

func (s *Service) assignUserB(opt AssignUserOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeUserReference).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupId, opt.GroupID).
		SetBody(opt.Body).
		SetURL(apiGroupUsers)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

type UnassignUserOptions struct {
	Tenant  string `url:"-"`
	GroupID string `url:"-"`
	UserID  string `url:"-"`
}

// UnassignUser removes a user from a user group. A missing membership (404) is
// an error; add .IgnoreNotFound() to treat it as done.
func (s *Service) UnassignUser(ctx context.Context, opt UnassignUserOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.unassignUserB(opt))
}

func (s *Service) unassignUserB(opt UnassignUserOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupId, opt.GroupID).
		SetPathParam(paramUserId, opt.UserID).
		SetURL(apiGroupUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
