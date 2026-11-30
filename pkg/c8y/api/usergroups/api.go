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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiGroups = "/user/{tenantId}/groups"
var apiGroup = "/user/{tenantId}/groups/{id}"
var apiGroupsWithUser = "/user/{tenantId}/users/{id}/groups"
var apiGroupByName = "/user/{tenantId}/groupByName/{groupName}"

var paramID = "id"
var paramGroupName = "groupName"

const resultProperty = "groups"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:   *s,
		Users: servicefactory.New[*users.Service](s),
	}
}

// Service provides api to manage user groups and their member users.
type Service struct {
	svc httpcore.Service
	// Users manages the users that belong to a group (group membership).
	Users *users.Service
}

// ListOptions to filter the groups by
type ListOptions struct {
	// Defaults to the current tenant
	Tenant string `url:"-"`

	pagination.PaginationOptions
}

// Retrieve all groups in the tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.UserGroup] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewUserGroup)
}

// ListAll returns an iterator for all user groups
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.UserGroup] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.UserGroup] {
			o := opts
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
		return "", fmt.Errorf("empty user group reference")
	}
	scheme, value, hasScheme := strings.Cut(ref, ":")
	if !hasScheme {
		return ref, nil
	}
	// Resolve for real even under dry run / deferred execution.
	ctx = contexthelpers.ResolutionContext(ctx)
	switch scheme {
	case "id":
		return value, nil
	case "name":
		result := s.GetByName(ctx, GetByNameOptions{Tenant: tenant, GroupName: value})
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

type GetOptions struct {
	Tenant string `url:"-"`
	ID     string `url:"-"`
}

// Get a user group. The id may be a plain group id or a "name:<name>" reference,
// which is resolved via the groupByName endpoint.
func (s *Service) Get(ctx context.Context, opt GetOptions) op.Result[jsonmodels.UserGroup] {
	id, err := s.resolveID(ctx, opt.Tenant, opt.ID, nil)
	if err != nil {
		return op.Failed[jsonmodels.UserGroup](err, false)
	}
	opt.ID = id
	return httpcore.Execute(ctx, s.getB(opt), jsonmodels.NewUserGroup)
}

func (s *Service) getB(target GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, target.Tenant).
		SetPathParam(paramID, string(target.ID)).
		SetURL(apiGroup)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

type GetByNameOptions struct {
	GroupName string
	Tenant    string
}

// Get a group by name
func (s *Service) GetByName(ctx context.Context, opt GetByNameOptions) op.Result[jsonmodels.UserGroup] {
	return httpcore.Execute(ctx, s.getByNameB(opt), jsonmodels.NewUserGroup)
}

func (s *Service) getByNameB(opt GetByNameOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramGroupName, opt.GroupName).
		SetURL(apiGroupByName)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Create a user group
func (s *Service) Create(ctx context.Context, body any) op.Result[jsonmodels.UserGroup] {
	return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewUserGroup)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiGroups)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

type UpdateOptions struct {
	Tenant string `url:"-"`
	ID     string `url:"-"`

	ForceLogout bool `url:"forceLogout,omitempty"`
}

// Update a user group. The id may be a plain group id or a "name:<name>"
// reference, which is resolved via the groupByName endpoint.
func (s *Service) Update(ctx context.Context, opt UpdateOptions, body any) op.Result[jsonmodels.UserGroup] {
	id, err := s.resolveID(ctx, opt.Tenant, opt.ID, nil)
	if err != nil {
		return op.Failed[jsonmodels.UserGroup](err, false)
	}
	opt.ID = id
	return httpcore.Execute(ctx, s.updateB(opt, body), jsonmodels.NewUserGroup)
}

func (s *Service) updateB(opt UpdateOptions, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, opt.ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetBody(body).
		SetURL(apiGroup)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

type DeleteOptions struct {
	Tenant string `url:"-"`
	ID     string `url:"-"`

	ForceLogout bool `url:"forceLogout,omitempty"`
}

// Delete a user group. The id may be a plain group id or a "name:<name>"
// reference, which is resolved via the groupByName endpoint.
func (s *Service) Delete(ctx context.Context, opt DeleteOptions) op.Result[core.NoContent] {
	id, err := s.resolveID(ctx, opt.Tenant, opt.ID, nil)
	if err != nil {
		return op.Failed[core.NoContent](err, false)
	}
	opt.ID = id
	return httpcore.ExecuteNoContent(ctx, s.deleteB(opt)).IgnoreNotFound()
}

func (s *Service) deleteB(opt DeleteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, opt.ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiGroup)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListByUserOptions to filter the user groups which contain a given user
type ListByUserOptions struct {
	// Defaults to the current tenant
	Tenant string `url:"-"`

	UserID string `url:"-"`

	pagination.PaginationOptions
}

// List groups that contain a given user in the tenant
func (s *Service) ListByUser(ctx context.Context, opt ListByUserOptions) op.Result[jsonmodels.UserGroup] {
	return httpcore.ExecuteCollection(ctx, s.listByUserB(opt), "references.#.group", types.ResponseFieldStatistics, jsonmodels.NewUserGroup)
}

func (s *Service) listByUserB(opt ListByUserOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, opt.UserID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiGroupsWithUser)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

func init() { servicefactory.Register(newService) }
