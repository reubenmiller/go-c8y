package applications

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/currentapplication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications/versions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var (
	apiApplications          = "/application/applications"
	apiApplication           = "/application/applications/{id}"
	apiApplicationBinaries   = "/application/applications/{id}/binaries"
	apiApplicationBinary     = "/application/applications/{id}/binaries/{binaryId}"
	apiApplicationClone      = "/application/applications/{id}/clone"
	apiApplicationByName     = "/application/applicationsByName/{name}"
	apiApplicationByTenantID = "/application/applicationsByTenant/{tenantId}"
	apiApplicationByOwner    = "/application/applicationsByOwner/{tenantId}"
	apiApplicationByUser     = "/application/applicationsByUser/{username}"
	apiTenantApplications    = "/tenant/tenants/{tenantId}/applications"
	apiTenantApplication     = "/tenant/tenants/{tenantId}/applications/{id}"
)

var paramID = "id"
var paramName = "name"
var paramUsername = "username"

const resultProperty = "applications"

// Service to manage applications
type Service struct {
	svc httpcore.Service
	// Current is the current-application sub-resource (/application/currentApplication)
	Current *currentapplication.Service

	// Versions is the application versions sub-resource.
	Versions *versions.Service

	// Resolver lookup function
	lookupByName func(ctx context.Context, name, appType string) (string, map[string]any, error)
	resolvers    *source.Registry
}

func newService(common *httpcore.Service) *Service {
	service := &Service{
		svc:      *common,
		Current:  servicefactory.New[*currentapplication.Service](common),
		Versions: servicefactory.New[*versions.Service](common),
	}
	service.resolvers = service.newResolvers()

	// Setup lookup function for name-based resolution
	service.lookupByName = func(ctx context.Context, name, appType string) (string, map[string]any, error) {
		opts := ListOptions{
			PaginationOptions: pagination.PaginationOptions{
				MaxItems: 2000,
			},
		}
		if appType != "" {
			opts.Type = []types.ApplicationType{types.ApplicationType(appType)}
		}

		// The name is matched exactly: a match which ignores the case or takes a
		// wildcard could select (and delete) another application.
		app, found, err := pagination.FindFirst(service.ListAll(ctx, opts), func(a jsonmodels.Application) bool { return a.Name() == name })
		if err != nil {
			return "", nil, err
		}
		if found {
			return app.ID(), map[string]any{
				"id":   app.ID(),
				"name": app.Name(),
				"type": app.Type(),
			}, nil
		}

		if appType != "" {
			return "", nil, core.NewNameNotFoundError("application", name, "application not found with name: %s, type: %s", name, appType)
		}
		return "", nil, core.NewNameNotFoundError("application", name, "application not found with name: %s", name)
	}

	return service
}

// ListOptions filter options
type ListOptions struct {
	// The name of the application
	Name string `url:"name,omitempty"`

	// The ID of the tenant that owns the applications
	Owner string `url:"owner,omitempty"`

	// The ID of a tenant that is subscribed to the applications but doesn't own them
	ProvidedFor string `url:"providedFor,omitempty"`

	// The ID of a tenant that is subscribed to the applications
	Subscriber string `url:"subscriber,omitempty"`

	// The ID of a tenant that either owns the application or is subscribed to the applications
	Tenant string `url:"tenant,omitempty"`

	// The types of the applications, for example EXTERNAL and HOSTED. The SDK sends them
	// as one comma-separated value, which the platform takes as "any of these types".
	Type []types.ApplicationType `url:"type,comma,omitempty"`

	// The ID of a user that has access to the applications
	User string `url:"user,omitempty"`

	// When set to true, the returned result contains applications with an applicationVersions
	// field that is not empty. When set to false, the result will contain applications with an
	// empty applicationVersions field
	HasVersions string `url:"hasVersions,omitempty"`

	// Application access level for other tenants (MARKET, PRIVATE or SHARED)
	Availability types.ApplicationAvailability `url:"availability,omitempty"`

	// Pagination options
	pagination.PaginationOptions
}

// List all applications on your tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Application] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewApplication)
}

// ListAll returns an iterator for all applications
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Application] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Application] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewApplication,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiApplications)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListByNameOptions are the options of [Service.ListByName].
type ListByNameOptions struct {
	// Pagination options
	pagination.PaginationOptions
}

// ListByName lists the applications with the given name
// (GET /application/applicationsByName/{name}). Use [Service.List] to combine
// the name with other filters.
func (s *Service) ListByName(ctx context.Context, name string, opt ListByNameOptions) op.Result[jsonmodels.Application] {
	return httpcore.ExecuteCollection(ctx, s.listByNameB(name, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewApplication)
}

func (s *Service) listByNameB(name string, opt ListByNameOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramName, name).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiApplicationByName)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListByTenantOptions are the options of ListByTenant: the tenant whose
// applications are listed, and the pagination of the result.
type ListByTenantOptions struct {
	// Unique identifier of a Cumulocity tenant (a path segment, not a query
	// parameter)
	Tenant string `url:"-"`

	// Pagination options
	pagination.PaginationOptions
}

// ListByTenant lists the applications that a tenant owns or is subscribed to
// (GET /application/applicationsByTenant/{tenantId}).
func (s *Service) ListByTenant(ctx context.Context, opt ListByTenantOptions) op.Result[jsonmodels.Application] {
	return httpcore.ExecuteCollection(ctx, s.listByTenantB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewApplication)
}

func (s *Service) listByTenantB(opt ListByTenantOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiApplicationByTenantID)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListByOwnerOptions are the options of ListByOwner: the tenant which owns the
// applications listed, and the pagination of the result.
type ListByOwnerOptions struct {
	// Unique identifier of a Cumulocity tenant (a path segment, not a query
	// parameter)
	Tenant string `url:"-"`

	// Pagination options
	pagination.PaginationOptions
}

// ListByOwner retrieves all applications owned by a particular tenant (by a given tenant ID)
func (s *Service) ListByOwner(ctx context.Context, opt ListByOwnerOptions) op.Result[jsonmodels.Application] {
	return httpcore.ExecuteCollection(ctx, s.listByOwnerB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewApplication)
}

func (s *Service) listByOwnerB(opt ListByOwnerOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiApplicationByOwner)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListByUserOptions are the options of [Service.ListByUser].
type ListByUserOptions struct {
	// Pagination options
	pagination.PaginationOptions
}

// ListByUser retrieves all applications for a particular user (by a given
// username).
func (s *Service) ListByUser(ctx context.Context, username string, opt ListByUserOptions) op.Result[jsonmodels.Application] {
	return httpcore.ExecuteCollection(ctx, s.listByUserB(username, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewApplication)
}

func (s *Service) listByUserB(username string, opt ListByUserOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramUsername, username).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiApplicationByUser)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get an application. It has no fields yet.
type GetOptions struct{}

// Get an application by ID or resolver string
// Examples:
//   - Get(ctx, "12345") - direct ID
//   - Get(ctx, "name:cockpit") - lookup by name
//   - Get(ctx, "nameType:HOSTED:cockpit") - lookup by name and type (see ByName)
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.Application] {
	// Resolve ID (supports "name:appName", "nameType:HOSTED:appName", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Application](err)
	}

	return httpcore.Execute(ctx, s.getB(resolvedID), jsonmodels.NewApplication, meta)
}

func (s *Service) getB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, id).
		SetURL(apiApplication)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create an application.
type CreateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Create an application
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Application] {
	return httpcore.Execute(ctx, s.createB(opt.Body), jsonmodels.NewApplication, nil)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiApplications)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update an application.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update an application by ID or resolver string
// Examples:
//   - Update(ctx, "12345", body) - direct ID
//   - Update(ctx, "name:cockpit", body) - lookup by name
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.Application] {
	// Resolve ID (supports "name:appName", etc.)
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Application](err)
	}

	return httpcore.Execute(ctx, s.updateB(resolvedID, opt.Body), jsonmodels.NewApplication, meta)
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, ID).
		SetBody(body).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiApplication)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options of Delete. With Force set the platform first
// unsubscribes every tenant from the application and then deletes it.
type DeleteOptions struct {
	// Force deletion by unsubscribing all tenants from the application first and then deleting the application itself
	Force bool `url:"force,omitempty"`
}

// Delete an application by ID or resolver string. An application which does not
// exist (a 404, or a name which matches nothing) is a not-found error; add
// .IgnoreNotFound() to treat it as skipped.
// Examples:
//   - Delete(ctx, "12345", opts) - direct ID
//   - Delete(ctx, "name:cockpit", opts) - lookup by name
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "name:appName", etc.)
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}

	return httpcore.ExecuteNoContent(ctx, s.deleteB(resolvedID, opt), meta)
}

func (s *Service) deleteB(ID string, opt DeleteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiApplication)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CopyOptions are the options of Copy: the version and the tag of the
// application version which the copy starts from.
type CopyOptions struct {
	// The version field of the application version
	Version string `url:"version,omitempty"`

	// The tag of the application version
	Tag string `url:"tag,omitempty"`
}

// Copy an application by ID or resolver string
// Examples:
//   - Copy(ctx, "12345", opts) - direct ID
//   - Copy(ctx, "name:cockpit", opts) - lookup by name
func (s *Service) Copy(ctx context.Context, id string, opt CopyOptions) op.Result[jsonmodels.Application] {
	// Resolve ID (supports "name:appName", etc.)
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Application](err)
	}

	return httpcore.Execute(ctx, s.copyB(resolvedID, opt), jsonmodels.NewApplication, meta)
}

func (s *Service) copyB(ID string, opt CopyOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, ID).
		SetURL(apiApplicationClone)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Subscribe an application to a tenant.
// A 409 response (already subscribed) is an error; add .IgnoreConflict() to
// treat it as a duplicate (StatusDuplicate, Idempotent: true).
func (s *Service) Subscribe(ctx context.Context, tenantID string, selfLink string) op.Result[jsonmodels.Application] {
	return httpcore.Execute(ctx, s.subscribeB(tenantID, selfLink), jsonmodels.NewApplication, nil)
}

func (s *Service) subscribeB(tenantID string, selfURL string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(core.PathParamTenantID, tenantID).
		SetBody(map[string]any{"application": map[string]any{"self": selfURL}}).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTenantApplications)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UnsubscribeOptions are the options of [Service.Unsubscribe]. It has no fields yet.
type UnsubscribeOptions struct{}

// Unsubscribe an application from a tenant by ID or resolver string. The
// not-found error of a missing application or subscription can be accepted with
// .IgnoreNotFound().
// Examples:
//   - Unsubscribe(ctx, "tenant01", "12345", applications.UnsubscribeOptions{}) - direct ID
//   - Unsubscribe(ctx, "tenant01", "name:cockpit", applications.UnsubscribeOptions{}) - lookup by name
func (s *Service) Unsubscribe(ctx context.Context, tenantID string, id string, opt UnsubscribeOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "name:appName", etc.)
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}

	return httpcore.ExecuteNoContent(ctx, s.unsubscribeB(tenantID, resolvedID), meta)
}

func (s *Service) unsubscribeB(tenantID string, ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, tenantID).
		SetPathParam(paramID, ID).
		SetURL(apiTenantApplication)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UploadOptions are the options to upload an application binary. The file is
// read from FilePath or Reader (see core.UploadFileOptions for the fields).
type UploadOptions core.UploadFileOptions

// Upload an application binary by ID or resolver string
// Examples:
//   - Upload(ctx, "12345", opts) - direct ID
//   - Upload(ctx, "name:myapp", opts) - lookup by name
func (s *Service) Upload(ctx context.Context, id string, opt UploadOptions) op.Result[jsonmodels.Application] {
	if err := core.UploadFileOptions(opt).Validate(); err != nil {
		return op.Failed[jsonmodels.Application](err, false)
	}
	// Resolve ID (supports "name:appName", etc.)
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(resolutionCtx, id, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Application](err)
	}

	return httpcore.Execute(ctx, s.uploadB(resolvedID, core.UploadFileOptions(opt)), jsonmodels.NewApplication, meta)
}

func (s *Service) uploadB(ID string, opt core.UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(paramID, ID).
		SetMultipartFields(httpcore.NewMultiPartFile(opt)...).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiApplicationBinaries)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListBinariesOptions are the options of [Service.ListBinaries]. It has no fields yet.
type ListBinariesOptions struct{}

// ListBinaries lists the binary attachments of an application. The id may be a
// plain id or a resolver string ("name:appName"). The attachments are returned
// as a flat (non-paginated) collection under the "attachments" property.
func (s *Service) ListBinaries(ctx context.Context, id string, opt ListBinariesOptions) op.Result[jsonmodels.ApplicationBinary] {
	resolvedID, err := s.ResolveID(ctxhelpers.ResolutionContext(ctx), id, nil)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.ApplicationBinary](err)
	}
	return httpcore.ExecuteCollection(ctx, s.listBinariesB(resolvedID), "attachments", types.ResponseFieldStatistics, jsonmodels.NewApplicationBinary)
}

func (s *Service) listBinariesB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, id).
		SetURL(apiApplicationBinaries)
	return httpcore.NewTryRequest(s.svc.Client, req, "attachments")
}

// DeleteBinaryOptions are the options of [Service.DeleteBinary]. It has no fields yet.
type DeleteBinaryOptions struct{}

// DeleteBinary deletes a binary attachment of an application by binary id. The
// application id may be a plain id or a resolver string ("name:appName"). A
// missing binary is a not-found error; add .IgnoreNotFound() to treat it as
// skipped.
func (s *Service) DeleteBinary(ctx context.Context, id string, binaryID string, opt DeleteBinaryOptions) op.Result[core.NoContent] {
	resolvedID, err := s.ResolveID(ctxhelpers.ResolutionContext(ctx), id, nil)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.deleteBinaryB(resolvedID, binaryID))
}

func (s *Service) deleteBinaryB(id string, binaryID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, id).
		SetPathParam("binaryId", binaryID).
		SetURL(apiApplicationBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Application Resolution Convenience Methods
// These methods provide a more discoverable way to create source resolvers
// for applications, while still returning the generic source.Resolver interface.

// ByID creates a resolver for an application by its direct ID.
// Returns a source.Resolver that can be used with any API that accepts source resolution.
// ByID creates a direct ID reference string (no lookup needed).
// Returns: "12345"
func (s *Service) ByID(id string) string {
	return id
}

// ByName creates a name-based reference string for application lookup.
// Returns: "name:appName" or "nameType:type:appName" if type is specified. The
// name is taken literally, also when it holds a ":", and must match exactly (the
// case counts and "*" is no wildcard).
// The actual lookup will be performed when this string is resolved via ResolveID
func (s *Service) ByName(name string, appType string) string {
	return refpart.Name(name, appType)
}

// ResolveID resolves an application ID string that may contain a resolver scheme.
// If meta is not nil, it will be populated with metadata about the resolution.
// Examples:
//   - "12345" -> "12345" (plain ID, meta: {"source": "direct-id"})
//   - "name:cockpit" -> "<id>" (meta: {"name": "cockpit", "type": "...", ...})
//   - "nameType:HOSTED:cockpit" -> "<id>" (meta: {"name": "cockpit", "type": "HOSTED", ...})
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolvers.Resolve(ctx, ref, meta)
}

// RegisterResolver allows registering custom ID resolvers for use with ResolveID
// Example: RegisterResolver("custom", myResolver)
// Then use: ResolveID(ctx, "custom:value")
func (s *Service) RegisterResolver(scheme string, resolver source.Resolver) {
	s.resolvers.Register(scheme, resolver)
}

func init() { servicefactory.Register(newService) }
