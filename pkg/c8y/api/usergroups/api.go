package usergroups

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/membership"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiGroups = "/user/{tenantId}/groups"
var apiGroup = "/user/{tenantId}/groups/{id}"
var apiGroupsWithUser = "/user/{tenantId}/users/{id}/groups"
var apiGroupByName = "/user/{tenantId}/groupByName/{name}"

var paramID = "id"
var paramName = "name"

const resultProperty = "groups"

// newService creates the user groups service. r gives the resolver of the
// users, which the membership service uses to resolve its user references.
func newService(s *httpcore.Service, r membership.Resolvers) *Service {
	svc := &Service{svc: *s, resolvers: r}
	r.Group = func(ctx context.Context, tenant, ref string) (string, error) {
		return svc.resolveID(ctx, tenant, ref, nil)
	}
	svc.Users = servicefactory.New1[*groupusers.Service](s, r)
	return svc
}

// Service provides api to manage user groups and their member users.
type Service struct {
	svc       httpcore.Service
	resolvers membership.Resolvers
	// Users manages the users that belong to a group (group membership).
	Users *groupusers.Service
}

// ListOptions to filter the groups by
type ListOptions struct {
	// Defaults to the current tenant
	Tenant string `url:"-"`

	pagination.PaginationOptions
}

// List retrieves all groups in the tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.UserGroup] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewUserGroup)
}

// ListAll returns an iterator for all user groups
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.UserGroup] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.UserGroup] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewUserGroup,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiGroups)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ByID creates a direct-ID group reference. No resolution is performed;
// the provided id is used as-is in the API call.
func ByID(id string) string { return id }

// ByName creates a group reference resolved by name.
func ByName(name string) string { return "name:" + name }

// ResolveID resolves a group reference to a concrete group id. A plain string
// (or "id:<id>") is used as-is; "name:<name>" is looked up via the groupByName
// endpoint, in the tenant of the context (see api.WithTenant), else in the
// tenant of the client. User groups are not managed objects, so there is no
// inventory query; name resolution uses the dedicated group-by-name endpoint.
// meta, when not nil, receives the "id", "name" and "source" of a lookup by name.
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolveID(ctx, "", ref, meta)
}

// resolveID resolves ref in the given tenant; an empty tenant means the tenant
// of the context or of the client (see ResolveID).
func (s *Service) resolveID(ctx context.Context, tenant, ref string, meta map[string]any) (_ string, resolveErr error) {
	defer func() { resolveErr = core.WrapLookup("user group", ref, resolveErr) }()
	if ref == "" {
		return "", core.EmptyReference("user group reference")
	}
	scheme, value, hasScheme := strings.Cut(ref, ":")
	if !hasScheme {
		return ref, nil
	}
	// Resolve for real even under dry run / deferred execution.
	ctx = contexthelpers.ResolutionContext(ctx)
	switch scheme {
	case "id":
		if strings.TrimSpace(value) == "" {
			return "", core.EmptyReference("user group reference")
		}
		return value, nil
	case "name":
		result := s.GetByName(ctx, value, GetByNameOptions{Tenant: tenant})
		if result.Err != nil {
			// the group name endpoint answers 404 for a name which matches nothing
			var apiErr *core.Error
			if errors.As(result.Err, &apiErr) && apiErr.StatusCode() == http.StatusNotFound {
				return "", &core.NameNotFoundError{NotFound: apiErr, Resource: "user group", Name: value}
			}
			return "", result.Err
		}
		if meta != nil {
			meta["id"] = result.Data.ID()
			meta["name"] = result.Data.Name()
			meta["source"] = "name"
		}
		return result.Data.ID(), nil
	default:
		return "", fmt.Errorf("unknown user group resolver scheme: %q", scheme)
	}
}

// GetOptions are the options to get a user group.
type GetOptions struct {
	// Tenant is the tenant of the group. Defaults to the tenant of the client.
	Tenant string `url:"-"`
}

// Get a user group. id may be a plain group id or a "name:<name>" reference,
// which is resolved via the groupByName endpoint.
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.UserGroup] {
	id, err := s.resolveID(ctx, opt.Tenant, id, nil)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.UserGroup](err)
	}
	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewUserGroup)
}

func (s *Service) getB(id string, opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, id).
		SetURL(apiGroup)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetByNameOptions are the options of [Service.GetByName].
type GetByNameOptions struct {
	// Tenant is the tenant of the group. Defaults to the tenant of the client.
	Tenant string `url:"-"`
}

// GetByName gets a group by its name. It sends one request,
// GET /user/{tenant}/groupByName/{name}; name is the exact name, not a
// "name:<name>" reference (see [Service.Get] for the reference forms).
func (s *Service) GetByName(ctx context.Context, name string, opt GetByNameOptions) op.Result[jsonmodels.UserGroup] {
	return httpcore.Execute(ctx, s.getByNameB(name, opt), jsonmodels.NewUserGroup)
}

func (s *Service) getByNameB(name string, opt GetByNameOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramName, name).
		SetURL(apiGroupByName)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create a user group.
type CreateOptions struct {
	// Tenant is the tenant of the group. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body is the request body, sent as it is (name, description, roles, ...).
	Body any `url:"-"`
}

// Create a user group. The body of the request is opt.Body: a map, a struct or
// raw JSON with the keys the platform takes. A typed body is planned for after
// v2.0.0, so for now write the keys: name (required) and description. For
// example:
//
//	result := client.UserGroups.Create(ctx, usergroups.CreateOptions{
//		Body: map[string]any{"name": "operators", "description": "Can run operations"},
//	})
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.UserGroup] {
	return httpcore.Execute(ctx, s.createB(opt), jsonmodels.NewUserGroup)
}

func (s *Service) createB(opt CreateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetBody(opt.Body).
		SetURL(apiGroups)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a user group.
type UpdateOptions struct {
	// Tenant is the tenant of the group. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body is the request body, sent as it is.
	Body any `url:"-"`

	ForceLogout bool `url:"forceLogout,omitempty"`
}

// Update a user group. id may be a plain group id or a "name:<name>"
// reference, which is resolved via the groupByName endpoint. The body of the
// request is opt.Body, with the keys of [Service.Create] (name and
// description). The name is required. Only the keys you send change, except for
// the applications: a body without them removes all applications of the group.
// Send [ApplicationReferences] of the group to keep them.
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.UserGroup] {
	id, err := s.resolveID(ctx, opt.Tenant, id, nil)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.UserGroup](err)
	}
	return httpcore.Execute(ctx, s.updateB(id, opt), jsonmodels.NewUserGroup)
}

func (s *Service) updateB(id string, opt UpdateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, id).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetBody(opt.Body).
		SetURL(apiGroup)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a user group.
type DeleteOptions struct {
	// Tenant is the tenant of the group. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	ForceLogout bool `url:"forceLogout,omitempty"`
}

// Delete a user group. id may be a plain group id or a "name:<name>"
// reference, which is resolved via the groupByName endpoint.
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	id, err := s.resolveID(ctx, opt.Tenant, id, nil)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id, opt))
}

func (s *Service) deleteB(id string, opt DeleteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, id).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiGroup)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListByUserOptions to filter the user groups which contain a given user
type ListByUserOptions struct {
	// Defaults to the current tenant
	Tenant string `url:"-"`

	pagination.PaginationOptions
}

// ListByUser lists the groups that contain a user in the tenant. user is a user
// id (the user name), a self link or a name with "*" wildcards, as the user of
// [Service.Users].
func (s *Service) ListByUser(ctx context.Context, user string, opt ListByUserOptions) op.Result[jsonmodels.UserGroup] {
	user, err := s.resolvers.ResolveUser(ctx, opt.Tenant, user)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.UserGroup](err)
	}
	return httpcore.ExecuteCollection(ctx, s.listByUserB(user, opt), "references.#.group", types.ResponseFieldStatistics, jsonmodels.NewUserGroup)
}

func (s *Service) listByUserB(user string, opt ListByUserOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, user).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiGroupsWithUser)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

func init() { servicefactory.Register1(newService) }
