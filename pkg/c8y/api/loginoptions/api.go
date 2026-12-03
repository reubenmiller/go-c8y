package loginoptions

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions/accessmappings"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions/inventoryaccessmappings"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/bodydoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiLoginOptions = "/tenant/loginOptions"
var apiLoginOption = "/tenant/loginOptions/{id}"
var apiLoginOptionRestrict = "/tenant/loginOptions/{typeOrId}/restrict"

var paramID = "id"
var paramTypeOrID = "typeOrId"

const resultProperty = "loginOptions"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:                     *s,
		AccessMappings:          servicefactory.New[*accessmappings.Service](s),
		InventoryAccessMappings: servicefactory.New[*inventoryaccessmappings.Service](s),
	}
}

// Service provides api to get/set/delete login options in Cumulocity, plus their access
// mappings, inventory access mappings, and access restriction.
type Service struct {
	svc httpcore.Service
	// AccessMappings manages a login option's access mappings (applications/groups).
	AccessMappings *accessmappings.Service
	// InventoryAccessMappings manages a login option's inventory-role access mappings.
	InventoryAccessMappings *inventoryaccessmappings.Service
}

// RestrictOptions is the body for restricting access to a login option (PUT .../restrict).
type RestrictOptions struct {
	// OnlyManagementTenantAccess restricts the login option to the management tenant.
	OnlyManagementTenantAccess bool `json:"onlyManagementTenantAccess"`
}

// Restrict updates the access restriction of a login option (identified by type or id).
func (s *Service) Restrict(ctx context.Context, typeOrID string, opt RestrictOptions) op.Result[jsonmodels.LoginOption] {
	return httpcore.Execute(ctx, s.restrictB(typeOrID, opt), jsonmodels.NewLoginOption)
}

func (s *Service) restrictB(typeOrID string, opt RestrictOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetPathParam(paramTypeOrID, typeOrID).
		SetBody(opt).
		SetURL(apiLoginOptionRestrict)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go.
// (Tenant is now correctly typed string; it was previously a typo'd bool.)

// Retrieve all login options available in the tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.LoginOption] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewLoginOption)
}

// ListAll returns an iterator for all login options
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.LoginOption] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.LoginOption] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewLoginOption,
	)
}

func (s *Service) listB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiLoginOptions)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListNoAuthOptions are the options of [Service.ListNoAuth]: the filters and
// the pagination of [ListOptions].
type ListNoAuthOptions ListOptions

// Retrieve all login options available in the tenant without using credentials
func (s *Service) ListNoAuth(ctx context.Context, opt ListNoAuthOptions) op.Result[jsonmodels.LoginOption] {
	return httpcore.ExecuteCollection(ctx, s.listNoAuthB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewLoginOption)
}

func (s *Service) listNoAuthB(opt any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiLoginOptions)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty).WithNoAuth()
}

// GetOptions are the options to get a login option. It has no fields yet.
type GetOptions struct{}

// Get login option
func (s *Service) Get(ctx context.Context, typeOrID string, opt GetOptions) op.Result[jsonmodels.LoginOption] {
	return httpcore.Execute(ctx, s.getB(typeOrID), jsonmodels.NewLoginOption)
}

func (s *Service) getB(typeOrID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, typeOrID).
		SetURL(apiLoginOption)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create a login option.
type CreateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Create a login option
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.LoginOption] {
	return httpcore.Execute(ctx, s.createB(opt.Body), jsonmodels.NewLoginOption)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiLoginOptions)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a login option.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update a login option
func (s *Service) Update(ctx context.Context, typeOrID string, opt UpdateOptions) op.Result[jsonmodels.LoginOption] {
	return httpcore.Execute(ctx, s.updateB(typeOrID, opt.Body), jsonmodels.NewLoginOption)
}

func (s *Service) updateB(typeOrID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, typeOrID).
		SetBody(body).
		SetURL(apiLoginOption)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a login option. It has no fields yet.
type DeleteOptions struct{}

// Delete a specific login option in the tenant by a given type or ID
func (s *Service) Delete(ctx context.Context, typeOrID string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(typeOrID)).IgnoreNotFound()
}

func (s *Service) deleteB(typeOrID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, typeOrID).
		SetURL(apiLoginOption)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateAccessOptions are the options of [Service.UpdateAccess].
type UpdateAccessOptions struct {
	// Unique identifier of a Cumulocity tenant
	TargetTenant string `url:"targetTenant,omitempty"`

	// Body is the request body, sent as it is: a [LoginOptionTenantAccess], a
	// map or a json.RawMessage. Without a Body the request body is
	// {"onlyManagementTenantAccess": <OnlyManagementTenantAccess>}. A true
	// OnlyManagementTenantAccess is written over the Body.
	Body any `url:"-"`

	// OnlyManagementTenantAccess indicates whether the configuration is only
	// accessible to the management tenant.
	OnlyManagementTenantAccess bool `url:"-"`
}

// LoginOptionTenantAccess is the request body of [Service.UpdateAccess].
type LoginOptionTenantAccess struct {
	// Indicates whether the configuration is only accessible to the management tenant
	OnlyManagementTenantAccess bool `json:"onlyManagementTenantAccess"`
}

// UpdateAccess updates the tenant's access to the authentication configuration of the login
// option with the given type (OAUTH2, OAUTH2_INTERNAL or BASIC, case
// insensitive) or ID.
func (s *Service) UpdateAccess(ctx context.Context, typeOrID string, opt UpdateAccessOptions) op.Result[jsonmodels.LoginOption] {
	var body any = LoginOptionTenantAccess{OnlyManagementTenantAccess: opt.OnlyManagementTenantAccess}
	if opt.Body != nil {
		var err error
		if body, err = bodydoc.Apply(opt.Body, []bodydoc.Value{{Path: "onlyManagementTenantAccess", Value: opt.OnlyManagementTenantAccess}}, nil); err != nil {
			return op.Failed[jsonmodels.LoginOption](err, false)
		}
	}
	return httpcore.Execute(ctx, s.updateAccessB(typeOrID, opt, body), jsonmodels.NewLoginOption)
}

func (s *Service) updateAccessB(typeOrID string, opt UpdateAccessOptions, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, typeOrID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiLoginOption)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
