package userroles

import (
	"context"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/matcher"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/membership"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	inventoryroles "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/inventoryroles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/rolegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiRoles = "/user/roles"
var apiRole = "/user/roles/{name}"

var paramName = "name"

const resultProperty = "roles"

// newService creates the user roles service. r gives the resolvers of the users
// and of the user groups, which the membership services use to resolve their
// references.
func newService(s *httpcore.Service, r membership.Resolvers) *Service {
	svc := &Service{svc: *s}
	r.Role = membership.FromResolveID(svc.ResolveID)
	svc.Groups = servicefactory.New1[*rolegroups.Service](s, r)
	svc.Users = servicefactory.New1[*roleusers.Service](s, r)
	svc.Inventory = servicefactory.New[*inventoryroles.Service](s)
	return svc
}

// Service provides api to manage user roles
type Service struct {
	svc    httpcore.Service
	Groups *rolegroups.Service
	Users  *roleusers.Service

	// Inventory is the inventory roles sub-resource.
	Inventory *inventoryroles.Service
}

// ListOptions to filter the user roles by
type ListOptions struct {
	pagination.PaginationOptions
}

// List retrieves all user roles in the tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Role] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewRole)
}

// ListAll returns an iterator for all user roles
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Role] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Role] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewRole,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiRoles)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options of [Service.Get]. It has no fields yet.
type GetOptions struct{}

// Get a user role. name is the name (the id) of the role.
func (s *Service) Get(ctx context.Context, name string, opt GetOptions) op.Result[jsonmodels.Role] {
	return httpcore.Execute(ctx, s.getB(name), jsonmodels.NewRole)
}

func (s *Service) getB(name string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramName, name).
		SetURL(apiRole)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ResolveID resolves a role reference to the role id (which equals the role
// name in Cumulocity). A role id, a self link or a role document is reduced
// to the id without a request. A name with "*" or "?" wildcards
// (e.g. "ROLE_ALARM_*") is matched, ignoring case, against the tenant's roles
// and the first match is used; the roles are requested also in a dry run.
// If meta is not nil, it is given the role's "id" and "name" and the "source"
// of the id ("id" or "name").
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	id, err := s.resolveID(ctx, ref, meta)
	return id, core.WrapLookup("user role", ref, err)
}

// resolveID resolves ref without marking the error as a lookup error.
func (s *Service) resolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	id := membership.RoleID(ref)
	if id == "" {
		return "", core.EmptyReference("role reference")
	}
	if !strings.ContainsAny(id, "*?") {
		if meta != nil {
			meta["id"] = id
			meta["name"] = id
			meta["source"] = "id"
		}
		return id, nil
	}

	ctx = ctxhelpers.ResolutionContext(ctx)
	roles := s.ListAll(ctx, ListOptions{
		PaginationOptions: pagination.PaginationOptions{PageSize: 2000},
	})
	for role, err := range roles.Items() {
		if err != nil {
			return "", err
		}
		if found, _ := matcher.MatchWithWildcards(role.Name(), id); found {
			if meta != nil {
				meta["id"] = role.ID()
				meta["name"] = role.Name()
				meta["source"] = "name"
			}
			return role.ID(), nil
		}
	}
	return "", core.NewNameNotFoundError("user role", id, "role not found: %s", id)
}

func init() { servicefactory.Register1(newService) }
