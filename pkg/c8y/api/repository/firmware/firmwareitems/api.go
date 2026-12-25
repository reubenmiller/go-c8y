package firmwareitems

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiManagedObjects = "/inventory/managedObjects"
var apiManagedObject = "/inventory/managedObjects/{id}"

const resultProperty = "managedObjects"

// FragmentFirmware is the type (c8y_Firmware) of the managed objects which are
// firmware items. The service lists, creates and finds only managed objects of
// this type.
const FragmentFirmware = "c8y_Firmware"

func newService(s *httpcore.Service) *Service {
	service := &Service{
		svc:            *s,
		managedObjects: servicefactory.New[*managedobjects.Service](s),
		binaries:       servicefactory.New[*binaries.Service](s),
	}
	service.resolver = newResolver(service)
	return service
}

// Service api to interact with firmware items
type Service struct {
	svc            httpcore.Service
	managedObjects *managedobjects.Service
	binaries       *binaries.Service
	resolver       *resolver
}

// UploadFileOptions is the file of a firmware item: a path or a reader.
type UploadFileOptions = core.UploadFileOptions

// CreateOptions are the options to create a firmware item.
//
// Body is the base document of the request, as a map, json.RawMessage or any
// JSON value. When it is set, the typed fields which are not empty (Name,
// Description, URL, DeviceType, Fragments and Annotations) are applied over it,
// and with only Body set the request body is Body unchanged: no type or
// c8y_Global fragment is added, the caller assembles the whole body (for
// example from a template). Without a Body the request body is built from the
// typed fields.
type CreateOptions struct {
	// Body is the base document of the request.
	Body any

	Name        string
	Description string
	URL         string
	DeviceType  string

	// File is an optional binary file. It is uploaded as an inventory binary,
	// its url is written into the body and the binary is linked to the new item
	// as a child addition. In a dry run the upload is reported and not sent, the
	// url is the placeholder {host}/inventory/binaries/{id} and nothing is linked.
	File UploadFileOptions

	// Fragments are custom top-level fields merged into the body before the standard
	// fields (type, name, c8y_Filter, c8y_Global), which always win. Use a typed
	// model.Fragment, or model.Frag("key", value) for ad-hoc fragments.
	// Fragments are part of the desired state: upserts compare them against the
	// existing object to decide whether an update is needed.
	Fragments []model.Fragment

	// Annotations are written together with the body on create and on every
	// real update, but are excluded from the upsert change detection so they
	// never trigger an update by themselves (e.g. sync timestamps, provenance
	// metadata).
	Annotations []model.Fragment
}

// values are the typed fields which are not empty, by key: they are set over
// the Body.
func (opt CreateOptions) values() map[string]any {
	values := repoitem.Values(map[string]string{
		"name":        opt.Name,
		"description": opt.Description,
		"url":         opt.URL,
	}, opt.Fragments, opt.Annotations)
	if opt.DeviceType != "" {
		values["c8y_Filter"] = map[string]any{"type": opt.DeviceType}
	}
	return values
}

// UpsertOptions are the options of [Service.Upsert]. The fields of CreateOptions
// are the wanted state.
type UpsertOptions struct {
	CreateOptions

	// CreateFragments are only sent when the firmware item is created, so an update
	// does not reset them.
	CreateFragments []model.Fragment

	// KeepExisting returns a firmware item which exists as it is, and only creates a
	// missing one.
	KeepExisting bool
}

// Create a firmware item. With a Body, the item is created from the Body (see
// CreateOptions); a File is uploaded as an inventory binary first, its url is
// written onto the body and the binary is linked to the new item as a child
// addition.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Firmware] {
	if opt.Body != nil {
		return repoitem.CreateFromBody(ctx, repoitem.Writer{MO: s.managedObjects, Binaries: s.binaries, Request: s.createB},
			opt.Body, nil, opt.values(), opt.File, jsonmodels.NewFirmware)
	}
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Firmware]{}, func(execCtx context.Context) op.Result[jsonmodels.Firmware] {
		// Build body - start with custom properties if provided
		body := make(map[string]any)

		// Merge custom fragments first (standard fields below override them)
		for _, fr := range opt.Fragments {
			if fr != nil {
				body[fr.FragmentKey()] = fr
			}
		}

		// Annotations are bookkeeping fields: written but not part of the
		// upsert change detection
		for _, fr := range opt.Annotations {
			if fr != nil {
				body[fr.FragmentKey()] = fr
			}
		}

		// Set standard fields (these override any Properties values)
		body["type"] = FragmentFirmware
		body["name"] = opt.Name
		body["c8y_Global"] = map[string]any{}

		if opt.Description != "" {
			body["description"] = opt.Description
		}

		if opt.URL != "" {
			body["url"] = opt.URL
		}

		if opt.DeviceType != "" {
			body["c8y_Filter"] = map[string]any{
				"type": opt.DeviceType,
			}
		}

		// Use CreateWithBinary to handle file upload and child addition linking
		result := s.managedObjects.CreateWithBinary(execCtx, managedobjects.CreateWithBinaryOptions{
			Body:             body,
			File:             opt.File,
			SetURLField:      opt.URL == "" && opt.File.IsSet(), // Only set URL if not already provided
			URLFieldPath:     "url",
			AddChildAddition: opt.File.IsSet(),
			// the object stays and the result has the error of the link
			ReportChildAdditionError: true,
		})

		return repoitem.FromManagedObject(result, jsonmodels.NewFirmware)
	}), "operation", "create"))
}

// ResolveID resolves a firmware identifier to an ID using the resolver
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolver.ResolveID(ctx, ref, meta)
}

// ListOptions filter firmware items
type ListOptions struct {
	Name       string `url:"-"`
	DeviceType string `url:"-"`

	// Query is an additional raw inventory-query filter expression, ANDed with the
	// firmware type/name/deviceType filters (e.g. a piped query or extra fields).
	Query string `url:"-"`

	// GetOptions controls the managed-object detail returned (withChildren,
	// withParents, ...).
	managedobjects.GetOptions

	pagination.PaginationOptions

	// OrderBy replaces the default order, "name,creationTime", of the list,
	// e.g. "creationTime.date desc". It has no effect on the lookups and the
	// count.
	OrderBy string `url:"-"`
}

// List firmware items
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Firmware] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewFirmware)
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
	query := model.NewInventoryQuery().
		AddFilterEqStr("type", FragmentFirmware).
		AddFilterEqStr("name", opt.Name).
		AddFilterPart(opt.Query)

	if opt.DeviceType != "" {
		query.AddFilterEqStr("c8y_Filter.type", opt.DeviceType)
	}
	return query
}

func (s *Service) queryB(opt ListOptions, query string) *httpcore.TryRequest {
	listOpts := managedobjects.ListOptions{
		Query:             query,
		GetOptions:        opt.GetOptions,
		PaginationOptions: opt.PaginationOptions,
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(listOpts)).
		SetURL("/inventory/managedObjects")
	return httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyManagedObjects)
}

// ListAll returns an iterator for all firmware items
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Firmware] {
	// The _id keyset pages by the id, so the query has no other order: a walk
	// which deletes or changes the items as it reads them skips none, which
	// paging by number in name order does.
	if opt.Strategy == pagination.StrategyIDKeyset {
		query := filterQuery(opt).Build()
		return pagination.PaginateWith(
			ctx,
			pagination.PageRequest{PaginationOptions: opt.PaginationOptions},
			pagination.IDKeysetStrategy{},
			func(page pagination.PageRequest) op.Result[jsonmodels.Firmware] {
				o := opt
				o.PaginationOptions = page.PaginationOptions
				req := s.queryB(o, model.WithIDCursor(query, page.AfterID))
				return httpcore.ExecuteCollection(ctx, req, resultProperty, types.ResponseFieldStatistics, jsonmodels.NewFirmware)
			},
			jsonmodels.NewFirmware,
		)
	}
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Firmware] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewFirmware,
	)
}

// GetOptions are the managed object get options (withParents, withChildren,
// withChildrenCount, skipChildrenNames, withLatestValues and withGroups).
type GetOptions = managedobjects.GetOptions

// DeleteOptions options to delete a firmware
type DeleteOptions struct {
	// ForceCascade deletes the whole hierarchy without checking the type of the managed object.
	// Nil sends forceCascade=false.
	ForceCascade *bool `url:"forceCascade,omitempty"`
}

// resolver handles firmware resolution from various identifier formats
type resolver struct {
	service *Service
}

// ByID constructs a direct ID reference
func ByID(id string) string {
	return id
}

// ByName constructs a name-based reference
// By default (api.NameLookupStrict) a name which matches more than one firmware item fails with an
// error for which api.IsAmbiguous is true; api.NameLookupFirstMatch takes the first match.
func ByName(name string) string {
	return "name:" + name
}

// ByQuery constructs a custom query reference
// A query which matches more than one firmware item fails with an error for which
// api.IsAmbiguous is true, in both modes of ClientOptions.NameLookup.
func ByQuery(query string) string {
	return "query:" + query
}

// newResolver creates a new firmware resolver
func newResolver(service *Service) *resolver {
	return &resolver{service: service}
}

// ByID returns the ID directly
func (r *resolver) ByID(ctx context.Context, id string) (string, error) {
	if id == "" {
		return "", fmt.Errorf("id cannot be empty")
	}
	return id, nil
}

// ByName resolves a firmware by name
func (r *resolver) ByName(ctx context.Context, name string) (string, error) {
	return r.resolveByName(ctx, name)
}

// ByQuery resolves a firmware using a custom query
func (r *resolver) ByQuery(ctx context.Context, query string) (string, error) {
	return r.resolveByQuery(ctx, query)
}

// ResolveID resolves a firmware identifier string to an ID
func (r *resolver) ResolveID(ctx context.Context, identifier string, meta map[string]any) (_ string, resolveErr error) {
	defer func() { resolveErr = core.WrapLookup("firmware", identifier, resolveErr) }()
	if meta == nil {
		meta = make(map[string]any)
	}

	if strings.TrimSpace(identifier) == "" {
		return "", core.EmptyReference("identifier")
	}

	// Direct ID (no prefix)
	if !strings.Contains(identifier, ":") {
		meta["resolverType"] = "id"
		return identifier, nil
	}

	resolverType, value, _ := strings.Cut(identifier, ":")

	switch resolverType {
	case "id":
		meta["resolverType"] = "id"
		if strings.TrimSpace(value) == "" {
			return "", core.EmptyReference("identifier")
		}
		return value, nil

	case refkind.Scheme:
		meta["resolverType"] = refkind.Scheme
		return lookup.ResolveExternal(ctx, r.service.managedObjects, refkind.HasType("firmware item", FragmentFirmware), identifier, meta)

	case "name":
		// the name is all that follows and may hold a ":"
		meta["resolverType"] = "name"
		meta["name"] = value
		return r.resolveByName(ctx, value)

	case "query":
		meta["resolverType"] = "query"
		meta["query"] = value
		return r.resolveByQuery(ctx, value)

	default:
		return "", fmt.Errorf("unsupported resolver type: %s", resolverType)
	}
}

// resolveByName resolves by name
func (r *resolver) resolveByName(ctx context.Context, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("name cannot be empty")
	}

	listResult := r.service.List(ctx, ListOptions{
		Name: name,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	})

	if listResult.Err != nil {
		return "", fmt.Errorf("failed to lookup firmware: %w", listResult.Err)
	}

	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, "firmware", name, listResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	return "", core.NewNameNotFoundError("firmware", name, "firmware not found: name=%s", name)
}

// resolveByQuery resolves by custom query
func (r *resolver) resolveByQuery(ctx context.Context, query string) (string, error) {
	ctx = namelookup.Strict(ctx)
	if query == "" {
		return "", fmt.Errorf("query cannot be empty")
	}

	fullQuery := model.NewInventoryQuery().
		AddFilterEqStr("type", FragmentFirmware).
		AddFilterPart(query).
		Build()

	moResult := r.service.managedObjects.List(ctx, managedobjects.ListOptions{
		Query: fullQuery,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	})

	if moResult.Err != nil {
		return "", fmt.Errorf("failed to lookup firmware: %w", moResult.Err)
	}

	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, "firmware", query, moResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	return "", core.ErrNotFound("firmware not found: query=%s", query)
}

// Get retrieves a firmware
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.Firmware] {
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Firmware](err)
	}
	meta["id"] = id

	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewFirmware, meta)
}

// UpdateOptions are the options to update a firmware item (see
// managedobjects.UpdateOptions): the update sends Body with the typed fields
// applied over it.
type UpdateOptions = managedobjects.UpdateOptions

// Update a firmware. The ref is an id or a resolver form (name:, query:).
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.Firmware] {
	return repoitem.Update(ctx, s.resolver.ResolveID, ref, opt, s.updateB, jsonmodels.NewFirmware)
}

// Delete a firmware. With ForceCascade the binaries linked to it and to its
// versions and patches are removed too. Without ForceCascade they stay;
// client.Binaries.Delete removes one (the id ends its url).
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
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

// find returns the lookup of the firmware item a reference names.
func (s *Service) find(ref string) repoitem.Find[jsonmodels.Firmware] {
	return repoitem.FindByRef(s.resolver.ResolveID, ref, func(ctx context.Context, id string) op.Result[jsonmodels.Firmware] {
		return s.Get(ctx, id, GetOptions{})
	})
}

// GetOrCreate returns the firmware item which ref names and creates it from opt
// when there is none. The ref is an id or a resolver form: ByName(name) or
// ByQuery(query).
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
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.Firmware] {
	return repoitem.GetOrCreate(ctx, "getOrCreate", s.find(ref), func(ctx context.Context) op.Result[jsonmodels.Firmware] {
		return s.Create(ctx, opt)
	})
}

// Upsert updates the firmware item which ref names, and creates it when there is
// none. Calling it again with the same options changes nothing. It follows the
// rules of managedobjects.Service.Upsert.
//
// The result has one of these states, and Meta["found"] is a bool (false when it
// was created):
//   - [op.StatusCreated]: there was none, and it was created.
//   - [op.StatusUpdated]: it was found and updated. Only the wanted fields are
//     sent, and a fragment replaces the whole fragment.
//   - [op.StatusSkipped]: it was found and an update would change nothing, so
//     none was sent. This is also the state of a found firmware item with KeepExisting.
//     The annotations are never a reason for an update.
//
// The ref says how to find the firmware item:
//   - "ext:<type>:<external id>" is the safest key. The firmware item is created
//     together with its external id.
//   - "name:<name>" (see ByName) finds the firmware item by its name. A missing one is
//     created with it. Names are not unique: two callers at the same time can
//     both create one.
//   - an id or a query only updates. When nothing matches, the call fails with
//     the not found error.
//
// A name or a type in the options which differs from the one of the ref is an
// error, and so are "*" in a name and more than one match. A new firmware item gets the
// type of its kind, and needs a name.
//
// With a File an existing item is always updated, as the file is uploaded again,
// unless KeepExisting is set. A URL in the options wins over the file.
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.Firmware] {
	// the typed fields without the annotations, which are no reason for an update
	wanted := opt.CreateOptions
	wanted.Annotations = nil
	return repoitem.ItemUpsert[jsonmodels.Firmware]{
		Ref:             ref,
		Body:            opt.Body,
		Values:          wanted.values(),
		Annotations:     opt.Annotations,
		CreateFragments: opt.CreateFragments,
		KeepExisting:    opt.KeepExisting,
		Kind:            refkind.HasType("firmware item", FragmentFirmware),
		Type:            FragmentFirmware,
		Global:          opt.Body == nil,
		File:            opt.File,
		URL:             opt.URL,
		Get: func(ctx context.Context, ref string) op.Result[jsonmodels.Firmware] {
			return s.Get(ctx, ref, GetOptions{})
		},
		Create: func(ctx context.Context, body map[string]any) op.Result[jsonmodels.Firmware] {
			return s.Create(ctx, CreateOptions{Body: body, File: opt.File, URL: opt.URL})
		},
		Update: func(ctx context.Context, id string, body any) op.Result[jsonmodels.Firmware] {
			return s.Update(ctx, id, UpdateOptions{Body: body})
		},
		NewT:     jsonmodels.NewFirmware,
		MO:       s.managedObjects,
		Binaries: s.binaries,
		Log:      s.svc.Log(),
	}.Run(ctx)
}

// Builder methods

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetContentType(types.MimeTypeManagedObject).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObjects)
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func (s *Service) getB(ID string, opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam("id", ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam("id", ID).
		SetBody(body).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func (s *Service) deleteB(ID string, opt DeleteOptions) *httpcore.TryRequest {
	forceCascade := false
	if opt.ForceCascade != nil {
		forceCascade = *opt.ForceCascade
	}
	deleteOpts := managedobjects.DeleteOptions{
		ForceCascade: &forceCascade,
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam("id", ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(deleteOpts)).
		SetURL(apiManagedObject)
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func init() { servicefactory.Register(newService) }
