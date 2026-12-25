package softwareitems

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/internal/repoitem"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/lookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refkind"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiManagedObjects = "/inventory/managedObjects"
var apiManagedObject = "/inventory/managedObjects/{id}"

const paramID = "id"

const resultProperty = "managedObjects"

// FragmentSoftware is the type (c8y_Software) of the managed objects which are
// software items. The service lists, creates and finds only managed objects of
// this type.
const FragmentSoftware = "c8y_Software"

// FragmentSoftwareBinary is the type (c8y_SoftwareBinary) of the managed objects
// which are software versions.
const FragmentSoftwareBinary = "c8y_SoftwareBinary"

func newService(s *httpcore.Service) *Service {
	service := &Service{
		svc:            *s,
		managedObjects: servicefactory.New[*managedobjects.Service](s),
	}
	service.resolver = newResolver(service)
	return service
}

// Service api to interact with software items
type Service struct {
	svc            httpcore.Service
	managedObjects *managedobjects.Service
	resolver       *resolver
}

// CreateOptions are the options to create a software item.
type CreateOptions struct {
	// Body is the request body: a map, a json.RawMessage or any JSON value.
	Body any

	// Annotations are bookkeeping fragments (e.g. sync timestamps, provenance
	// metadata) which are merged into the body on create and on every real
	// update, but are excluded from the upsert change detection, so they never
	// trigger an update by themselves.
	Annotations []model.Fragment
}

// document returns the request body: Body with the annotations merged. A Body
// without annotations is returned as it is.
func (opt CreateOptions) document() (any, error) {
	if len(opt.Annotations) == 0 {
		return opt.Body, nil
	}
	return model.ApplyFragments(opt.Body, opt.Annotations)
}

// UpsertOptions are the options of [Service.Upsert]. The fields of CreateOptions
// are the wanted state.
type UpsertOptions struct {
	CreateOptions

	// CreateFragments are only sent when the software item is created, so an update
	// does not reset them.
	CreateFragments []model.Fragment

	// KeepExisting returns a software item which exists as it is, and only creates a
	// missing one.
	KeepExisting bool
}

// Create a software item. With only opt.Body set, the request body is Body
// unchanged.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Software] {
	body, err := opt.document()
	if err != nil {
		return op.Failed[jsonmodels.Software](err, false)
	}
	return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewSoftware)
}

// ResolveID resolves a software identifier to an ID using the resolver
// This is a convenience method that wraps the Resolver.ResolveID
// Supported formats:
//   - "12345" - direct ID
//   - "name:MySoftware" - lookup by name
//   - "nameType:application:MySoftware" - lookup by name and softwareType (see ByName)
//   - "query:name eq 'MySoftware'" - custom query
//   - "ext:<type>:<external id>" - lookup by external id
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolver.ResolveID(ctx, ref, meta)
}

// ListOptions filter software
type ListOptions struct {
	Name string `url:"-"`

	SoftwareType string `url:"-"`

	DeviceType string `url:"-"`

	// Query is an additional raw inventory-query filter expression, ANDed with the
	// software type/name/softwareType/deviceType filters (e.g. a piped query or an
	// extra description filter).
	Query string `url:"-"`

	// GetOptions controls the managed-object detail returned (withChildren,
	// withParents, withGroups, ...).
	managedobjects.GetOptions

	// Pagination options
	pagination.PaginationOptions

	// OrderBy replaces the default order, "name,creationTime", of the list,
	// e.g. "creationTime.date desc". It has no effect on the lookups and the
	// count.
	OrderBy string `url:"-"`
}

// List software
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Software] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewSoftware)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	query := filterQuery(opt)
	if opt.OrderBy != "" {
		query.AddOrderBy(opt.OrderBy)
	} else {
		query.AddOrderBy("name").AddOrderBy("creationTime")
	}
	return s.queryB(opt, query.Build())
}

// filterQuery is the query of the filters of opt, without an order
func filterQuery(opt ListOptions) *model.InventoryQuery {
	return model.NewInventoryQuery().
		AddFilterEqStr("type", FragmentSoftware).
		AddFilterEqStr("name", opt.Name).
		AddFilterEqStr("softwareType", opt.SoftwareType).
		AddFilterEqStr("c8y_Filter.type", opt.DeviceType).
		AddFilterPart(opt.Query)
}

func (s *Service) queryB(opt ListOptions, query string) *httpcore.TryRequest {
	listOpts := managedobjects.ListOptions{
		Query:             query,
		GetOptions:        opt.GetOptions,
		PaginationOptions: opt.PaginationOptions,
	}
	// Build the request directly
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(listOpts)).
		SetURL("/inventory/managedObjects")
	return httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyManagedObjects)
}

// ListAll returns an iterator for all software items
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Software] {
	// The _id keyset pages by the id, so the query has no other order: a walk
	// which deletes or changes the items as it reads them skips none, which
	// paging by number in name order does.
	if opt.Strategy == pagination.StrategyIDKeyset {
		query := filterQuery(opt).Build()
		return pagination.PaginateWith(
			ctx,
			pagination.PageRequest{PaginationOptions: opt.PaginationOptions},
			pagination.IDKeysetStrategy{},
			func(page pagination.PageRequest) op.Result[jsonmodels.Software] {
				o := opt
				o.PaginationOptions = page.PaginationOptions
				req := s.queryB(o, model.WithIDCursor(query, page.AfterID))
				return httpcore.ExecuteCollection(ctx, req, resultProperty, types.ResponseFieldStatistics, jsonmodels.NewSoftware)
			},
			jsonmodels.NewSoftware,
		)
	}
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Software] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewSoftware,
	)
}

// GetOptions are the managed object get options (withParents, withChildren,
// withChildrenCount, skipChildrenNames, withLatestValues and withGroups).
type GetOptions = managedobjects.GetOptions

// DeleteOptions options to delete a software item
type DeleteOptions struct {
	// ForceCascade deletes the whole hierarchy without checking the type of the managed object.
	// Nil sends forceCascade=true.
	ForceCascade *bool `url:"-"`
}

// resolver handles software item resolution from various identifier formats
type resolver struct {
	service *Service
}

// ByID constructs a direct ID reference
func ByID(id string) string {
	return id
}

// ByName constructs a name-based reference with optional software type
// Examples:
//   - ByName("MySoftware") -> "name:MySoftware"
//   - ByName("MySoftware", "application") -> "nameType:application:MySoftware"
//
// The name is taken literally, also when it holds a ":". Build a reference with
// a type with this function only: "name:<name>" never holds a type.
//
// By default (api.NameLookupStrict) a name which matches more than one software item fails with an
// error for which api.IsAmbiguous is true; api.NameLookupFirstMatch takes the first match.
func ByName(name string, softwareType ...string) string {
	typ := ""
	if len(softwareType) > 0 {
		typ = softwareType[0]
	}
	return refpart.Name(name, typ)
}

// ByQuery constructs a query-based reference.
//
// A query which matches more than one software item fails with an error for which
// api.IsAmbiguous is true, in both modes of ClientOptions.NameLookup.
func ByQuery(query string) string {
	return "query:" + query
}

// newResolver creates a new software resolver
func newResolver(service *Service) *resolver {
	return &resolver{service: service}
}

// ByID returns the ID directly (for consistency with resolver pattern)
func (r *resolver) ByID(ctx context.Context, id string) (string, error) {
	if id == "" {
		return "", fmt.Errorf("id cannot be empty")
	}
	return id, nil
}

// ByName resolves software by name (optionally with softwareType)
func (r *resolver) ByName(ctx context.Context, name, softwareType string) (string, error) {
	return r.resolveByNameAndType(ctx, name, softwareType)
}

// ByQuery resolves software using a custom query
func (r *resolver) ByQuery(ctx context.Context, query string) (string, error) {
	meta := make(map[string]any)
	return r.resolveByQuery(ctx, query, meta)
}

// ResolveID resolves a software identifier string to an ID
// Supported formats:
//   - "12345" - direct ID
//   - "name:MySoftware" - lookup by name
//   - "nameType:application:MySoftware" - lookup by name and softwareType (see ByName)
//   - "query:name eq 'MySoftware'" - custom query
//   - "ext:<type>:<external id>" - lookup by external id
func (r *resolver) ResolveID(ctx context.Context, identifier string, meta map[string]any) (_ string, resolveErr error) {
	defer func() { resolveErr = core.WrapLookup("software", identifier, resolveErr) }()
	if meta == nil {
		meta = make(map[string]any)
	}

	// Validate identifier is not empty
	if strings.TrimSpace(identifier) == "" {
		return "", core.EmptyReference("identifier")
	}

	// Direct ID (no prefix)
	if !strings.Contains(identifier, ":") {
		meta["resolverType"] = "id"
		return identifier, nil
	}

	resolverType, resolverValue, _ := strings.Cut(identifier, ":")

	switch resolverType {
	case "id":
		meta["resolverType"] = "id"
		if strings.TrimSpace(resolverValue) == "" {
			return "", core.EmptyReference("identifier")
		}
		return resolverValue, nil

	case refkind.Scheme:
		meta["resolverType"] = refkind.Scheme
		return lookup.ResolveExternal(ctx, r.service.managedObjects, refkind.HasType("software item", FragmentSoftware), identifier, meta)

	case "name":
		// Format: "name:<name>"; the name is all that follows and may hold a ":"
		return r.resolveByName(ctx, resolverValue, "", meta)

	case refpart.TypedName:
		// Format: "nameType:<softwareType>:<name>" (see ByName)
		name, softwareType, ok := refpart.SplitTypedName(resolverValue)
		if !ok {
			return "", fmt.Errorf("invalid identifier format: %s", identifier)
		}
		return r.resolveByName(ctx, name, softwareType, meta)

	case "query":
		// Format: "query:name eq 'MySoftware' and softwareType eq 'application'"
		return r.resolveByQuery(ctx, resolverValue, meta)

	default:
		return "", fmt.Errorf("unsupported resolver type: %s", resolverType)
	}
}

// resolveByName resolves by name, optionally with softwareType
func (r *resolver) resolveByName(ctx context.Context, name, softwareType string, meta map[string]any) (string, error) {
	meta["name"] = name
	if softwareType != "" {
		meta["resolverType"] = "nameAndType"
		meta["softwareType"] = softwareType
	} else {
		meta["resolverType"] = "name"
	}

	return r.resolveByNameAndType(ctx, name, softwareType)
}

// resolveByNameAndType resolves software by name and optional type
func (r *resolver) resolveByNameAndType(ctx context.Context, name, softwareType string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("name cannot be empty")
	}

	listResult := r.service.List(ctx, ListOptions{
		Name:         name,
		SoftwareType: softwareType,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	})

	if listResult.Err != nil {
		return "", fmt.Errorf("failed to lookup software by name: %w", listResult.Err)
	}

	// Check if any items were found
	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, "software", name, listResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	if softwareType != "" {
		return "", core.NewNameNotFoundError("software", name, "software not found with name=%s, softwareType=%s", name, softwareType)
	}
	return "", core.NewNameNotFoundError("software", name, "software not found with name=%s", name)
}

// resolveByQuery resolves using a custom query
func (r *resolver) resolveByQuery(ctx context.Context, query string, meta map[string]any) (string, error) {
	if strings.TrimSpace(query) == "" {
		return "", fmt.Errorf("query cannot be empty")
	}
	ctx = namelookup.Strict(ctx)
	meta["resolverType"] = "query"
	meta["query"] = query

	// Build full query with software type filter
	fullQuery := model.NewInventoryQuery().
		AddFilterEqStr("type", FragmentSoftware).
		AddFilterPart(query).
		Build()

	listResult := r.service.managedObjects.List(ctx, managedobjects.ListOptions{
		Query: fullQuery,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	})

	if listResult.Err != nil {
		return "", fmt.Errorf("failed to lookup software by query: %w", listResult.Err)
	}

	// Check if any items were found
	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, "software", query, listResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	return "", core.ErrNotFound("software not found with query: %s", query)
}

// Get retrieves a software item
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "name:MySoftware" - lookup by name
//   - "nameType:application:MySoftware" - lookup by name and softwareType (see ByName)
//   - "query:name eq 'MySoftware'" - custom query
//   - "ext:<type>:<external id>" - lookup by external id
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.Software] {
	// Resolve ID (supports "name:MySoftware", "nameType:application:MySoftware", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Software](err)
	}
	meta["id"] = id

	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewSoftware, meta)
}

// UpdateOptions are the options to update a software item (see
// managedobjects.UpdateOptions): the update sends Body with the typed fields
// applied over it.
type UpdateOptions = managedobjects.UpdateOptions

// Update a software item. The ref is an id or a resolver form:
//   - "12345" - direct ID
//   - "name:MySoftware" - lookup by name
//   - "nameType:application:MySoftware" - lookup by name and softwareType (see ByName)
//   - "query:name eq 'MySoftware'" - custom query
//   - "ext:<type>:<external id>" - lookup by external id
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.Software] {
	return repoitem.Update(ctx, s.resolver.ResolveID, ref, opt, s.updateB, jsonmodels.NewSoftware)
}

// Delete a software item. With ForceCascade (the default) the binaries linked to
// its versions are removed too. Without ForceCascade they stay;
// client.Binaries.Delete removes one (the id ends its url).
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "name:MySoftware" - lookup by name
//   - "nameType:application:MySoftware" - lookup by name and softwareType (see ByName)
//   - "query:name eq 'MySoftware'" - custom query
//   - "ext:<type>:<external id>" - lookup by external id
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "name:MySoftware", "nameType:application:MySoftware", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	meta["id"] = id

	return httpcore.ExecuteNoContent(ctx, s.deleteB(id, opt), meta)
}

// find returns the lookup of the software item a reference names.
func (s *Service) find(ref string) repoitem.Find[jsonmodels.Software] {
	return repoitem.FindByRef(s.resolver.ResolveID, ref, func(ctx context.Context, id string) op.Result[jsonmodels.Software] {
		return s.Get(ctx, id, GetOptions{})
	})
}

// GetOrCreate returns the software item which ref names and creates it from opt
// when there is none. The ref is an id or a resolver form: ByName(name,
// softwareType) or ByQuery(query).
//
//	client.Repository.Software.Items.GetOrCreate(ctx,
//	    softwareitems.ByName("tedge", "apt"),
//	    softwareitems.CreateOptions{Body: map[string]any{
//	        "type": "c8y_Software", "name": "tedge", "softwareType": "apt"}})
//
// The result has Status [op.StatusCreated] when it created the object and
// [op.StatusOK] when it found one, and Meta["found"] is a bool (true when it
// found one).
//
// Only a not found result creates: any other lookup error (401, 500, a timeout)
// ends the call with that error, and nothing is created. In a dry run the lookup
// and the read of the found object are sent for real; the create is not sent,
// and its result has ID() == core.DryRunID, so test Result.DryRun before you
// use the id.
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.Software] {
	return repoitem.GetOrCreate(ctx, "getOrCreate", s.find(ref), func(ctx context.Context) op.Result[jsonmodels.Software] {
		return s.Create(ctx, opt)
	})
}

// Upsert updates the software item which ref names, and creates it when there is
// none. Calling it again with the same options changes nothing. It follows the
// rules of managedobjects.Service.Upsert.
//
// The result has one of these states, and Meta["found"] is a bool (false when it
// was created):
//   - [op.StatusCreated]: there was none, and it was created.
//   - [op.StatusUpdated]: it was found and updated. Only the wanted fields are
//     sent, and a fragment replaces the whole fragment.
//   - [op.StatusSkipped]: it was found and an update would change nothing, so
//     none was sent. This is also the state of a found software item with KeepExisting.
//     The annotations are never a reason for an update.
//
// The ref says how to find the software item:
//   - "ext:<type>:<external id>" is the safest key. The software item is created
//     together with its external id.
//   - a name (see ByName) finds the software item by its name, also by its softwareType
//     when it is given. A missing one is created with them. Names are not unique:
//     two callers at the same time can both create one.
//   - an id or a query only updates. When nothing matches, the call fails with
//     the not found error.
//
// A name or a type in the options which differs from the one of the ref is an
// error, and so are "*" in a name and more than one match. A new software item gets the
// type of its kind, and needs a name.
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.Software] {
	return repoitem.ItemUpsert[jsonmodels.Software]{
		Ref:             ref,
		Body:            opt.Body,
		Annotations:     opt.Annotations,
		CreateFragments: opt.CreateFragments,
		KeepExisting:    opt.KeepExisting,
		Kind:            refkind.HasType("software item", FragmentSoftware),
		Type:            FragmentSoftware,
		TypeKey:         "softwareType",
		Get: func(ctx context.Context, ref string) op.Result[jsonmodels.Software] {
			return s.Get(ctx, ref, GetOptions{})
		},
		Create: func(ctx context.Context, body map[string]any) op.Result[jsonmodels.Software] {
			return s.Create(ctx, CreateOptions{Body: body})
		},
		Update: func(ctx context.Context, id string, body any) op.Result[jsonmodels.Software] {
			return s.Update(ctx, id, UpdateOptions{Body: body})
		},
		NewT:     jsonmodels.NewSoftware,
		MO:       s.managedObjects,
		Binaries: nil,
		Log:      s.svc.Log(),
	}.Run(ctx)
}

// Builder methods for backwards compatibility and flexibility

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetContentType(types.MimeTypeManagedObject).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjects)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) getB(ID string, opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, ID).
		SetBody(body).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) deleteB(ID string, opt DeleteOptions) *httpcore.TryRequest {
	forceCascade := true
	if opt.ForceCascade != nil {
		forceCascade = *opt.ForceCascade
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetQueryParam("forceCascade", fmt.Sprintf("%v", forceCascade)).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
