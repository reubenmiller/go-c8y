package configuration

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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiManagedObject = "/inventory/managedObjects/{id}"

const resultProperty = "managedObjects"

// FragmentConfiguration is the type (c8y_ConfigurationDump) of the managed
// objects which hold a configuration. The configuration service lists, creates
// and finds only managed objects of this type.
const FragmentConfiguration = "c8y_ConfigurationDump"

func newService(s *httpcore.Service) *Service {
	service := &Service{
		svc:            *s,
		managedObjects: servicefactory.New[*managedobjects.Service](s),
		binaries:       servicefactory.New[*binaries.Service](s),
	}
	service.resolver = newResolver(service)
	return service
}

// Service api to interact with configuration items
type Service struct {
	svc            httpcore.Service
	managedObjects *managedobjects.Service
	binaries       *binaries.Service
	resolver       *resolver
}

// UploadFileOptions is the file of a configuration: a path or a reader.
type UploadFileOptions = core.UploadFileOptions

// CreateOptions are the options to create a configuration.
//
// Body is the base document of the request, as a map, json.RawMessage or any
// JSON value. The typed fields which are not empty (Name, ConfigurationType,
// Description, URL, DeviceType, Fragments and Annotations) are applied over it.
// When only Body is set, the request body is Body unchanged, except that a map
// gets the type c8y_ConfigurationDump and the c8y_Global fragment when it does
// not have them; a body of another kind (for example a json.RawMessage built by
// a template) is sent as it is.
type CreateOptions struct {
	Body              any
	Name              string
	ConfigurationType string
	Description       string
	URL               string
	DeviceType        string

	// File is an optional binary file. It is uploaded as an inventory binary,
	// its url is written into the body and the binary is linked to the new item
	// as a child addition. In a dry run the upload is reported and not sent, the
	// url is the placeholder {host}/inventory/binaries/{id} and nothing is linked.
	File UploadFileOptions

	// Fragments are custom top-level fields merged into the body before the standard
	// fields (type, name, configurationType, c8y_Global), which always win. Use a typed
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

// UpsertOptions are the options of [Service.Upsert]. The fields of CreateOptions
// are the wanted state.
type UpsertOptions struct {
	CreateOptions

	// CreateFragments are only sent when the configuration is created, so an update
	// does not reset them.
	CreateFragments []model.Fragment

	// KeepExisting returns a configuration which exists as it is, and only creates a
	// missing one.
	KeepExisting bool
}

// Create a configuration item.
//
// With a File, the file is uploaded as an inventory binary first, its url is
// written onto the body and the binary is linked to the new configuration as a
// child addition. The upload, the create and the link run in one deferred
// operation, so confirmation and dry run apply to all of them.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Configuration] {
	if opt.Body != nil {
		return s.createFromBody(ctx, opt)
	}
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Configuration]{}, func(execCtx context.Context) op.Result[jsonmodels.Configuration] {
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
		body["type"] = FragmentConfiguration
		body["name"] = opt.Name
		body["configurationType"] = opt.ConfigurationType
		body["c8y_Global"] = map[string]any{}

		if opt.Description != "" {
			body["description"] = opt.Description
		}

		if opt.URL != "" {
			body["url"] = opt.URL
		}

		if opt.DeviceType != "" {
			body["deviceType"] = opt.DeviceType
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

		return repoitem.FromManagedObject(result, jsonmodels.NewConfiguration)
	}), "operation", "create"))
}

// ResolveID resolves a configuration identifier to an ID using the resolver
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolver.ResolveID(ctx, ref, meta)
}

// ListOptions filter configurations
type ListOptions struct {
	Name              string `url:"-"`
	ConfigurationType string `url:"-"`
	DeviceType        string `url:"-"`
	Description       string `url:"-"`

	// Query is an additional raw inventory query filter, ANDed with the filters
	// of the typed fields (for example a piped query).
	Query string `url:"-"`

	// OrderBy is the $orderby expression, for example "name" or
	// "creationTime.date desc". The default is "name,creationTime"; it is not
	// sent when ListAll walks the collection with the IDKeyset strategy.
	OrderBy string `url:"-"`

	// Unordered sends no $orderby at all, and OrderBy is ignored. ListAll then
	// walks the collection by _id unless Strategy says otherwise (Offset pages
	// the unordered query by page number).
	Unordered bool `url:"-"`

	// GetOptions controls the detail of the returned managed objects
	// (withChildren, withParents, withGroups, ...).
	managedobjects.GetOptions

	pagination.PaginationOptions
}

// query builds the inventory query of the options. The default order is left
// out when ordered is false (the keyset strategies add their own), and every
// order is left out when the options are Unordered.
func (opt ListOptions) query(ordered bool) string {
	q := model.NewInventoryQuery().
		AddFilterPart(opt.Query).
		AddFilterEqStr("type", FragmentConfiguration).
		AddFilterEqStr("configurationType", opt.ConfigurationType).
		AddFilterEqStr("name", opt.Name).
		AddFilterEqStr("deviceType", opt.DeviceType).
		AddFilterEqStr("description", opt.Description)
	switch {
	case opt.Unordered:
		// no $orderby
	case opt.OrderBy != "":
		q.AddOrderBy(opt.OrderBy)
	case ordered:
		q.AddOrderBy("name").AddOrderBy("creationTime")
	}
	return q.Build()
}

// List configurations
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Configuration] {
	return s.listQuery(ctx, opt, opt.query(true))
}

func (s *Service) listQuery(ctx context.Context, opt ListOptions, query string) op.Result[jsonmodels.Configuration] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt, query), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewConfiguration)
}

func (s *Service) listB(opt ListOptions, query string) *httpcore.TryRequest {
	listOpts := managedobjects.ListOptions{
		Query:             query,
		GetOptions:        opt.GetOptions,
		PaginationOptions: opt.PaginationOptions,
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(httpcore.QueryParameters(listOpts)).
		SetURL("/inventory/managedObjects")
	return httpcore.NewTryRequest(s.svc.Client, req, httpcore.ResultPropertyManagedObjects)
}

// ListAll returns an iterator for all configuration items. By default it walks
// the collection by offset, as the default order is a name; set
// ListOptions.Strategy to override (IDKeyset sends no order and pages by _id).
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.Configuration] {
	base := opt.query(opt.Strategy != pagination.StrategyIDKeyset)
	strategy, err := managedobjects.ResolveListStrategy(opt.Strategy, base, opt)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.Configuration](err)
	}
	return pagination.PaginateWith(
		ctx,
		pagination.PageRequest{PaginationOptions: opt.PaginationOptions},
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.Configuration] {
			o := opt
			o.PaginationOptions = req.PaginationOptions
			query := base
			if req.AfterID != "" {
				query = model.WithIDCursor(base, req.AfterID)
			}
			return s.listQuery(ctx, o, query)
		},
		jsonmodels.NewConfiguration,
	)
}

// GetOptions are the managed object get options (withParents, withChildren,
// withChildrenCount, skipChildrenNames, withLatestValues and withGroups).
type GetOptions = managedobjects.GetOptions

// DeleteOptions options to delete a configuration
type DeleteOptions struct {
	// ForceCascade deletes the whole hierarchy without checking the type of the managed object.
	// Nil sends forceCascade=false.
	ForceCascade *bool `url:"forceCascade,omitempty"`
}

// resolver handles configuration resolution from various identifier formats
type resolver struct {
	service *Service
}

// ByID constructs a direct ID reference
func ByID(id string) string {
	return id
}

// ByName constructs a name-based reference with optional configuration type:
// "name:<name>" or "nameType:<type>:<name>". The name is taken literally, also
// when it holds a ":".
// By default (api.NameLookupStrict) a name which matches more than one configuration fails with an
// error for which api.IsAmbiguous is true; api.NameLookupFirstMatch takes the first match.
func ByName(name string, configurationType ...string) string {
	typ := ""
	if len(configurationType) > 0 {
		typ = configurationType[0]
	}
	return refpart.Name(name, typ)
}

// ByQuery constructs a custom query reference
// A query which matches more than one configuration fails with an error for which
// api.IsAmbiguous is true, in both modes of ClientOptions.NameLookup.
func ByQuery(query string) string {
	return "query:" + query
}

// newResolver creates a new configuration resolver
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

// ByName resolves a configuration by name and optional configuration type
func (r *resolver) ByName(ctx context.Context, name, configurationType string) (string, error) {
	return r.resolveByNameAndType(ctx, name, configurationType)
}

// ByQuery resolves a configuration using a custom query
func (r *resolver) ByQuery(ctx context.Context, query string) (string, error) {
	return r.resolveByQuery(ctx, query)
}

// ResolveID resolves a configuration identifier string to an ID
func (r *resolver) ResolveID(ctx context.Context, identifier string, meta map[string]any) (_ string, resolveErr error) {
	defer func() { resolveErr = core.WrapLookup("configuration", identifier, resolveErr) }()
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
	byName := func(name, configurationType string) (string, error) {
		meta["resolverType"] = "name"
		meta["name"] = name
		if configurationType != "" {
			meta["configurationType"] = configurationType
		}
		return r.resolveByNameAndType(ctx, name, configurationType)
	}

	switch resolverType {
	case refkind.Scheme:
		meta["resolverType"] = refkind.Scheme
		return lookup.ResolveExternal(ctx, r.service.managedObjects, refkind.HasType("configuration item", FragmentConfiguration), identifier, meta)

	case "id":
		meta["resolverType"] = "id"
		if strings.TrimSpace(value) == "" {
			return "", core.EmptyReference("identifier")
		}
		return value, nil

	case "name":
		// the name is all that follows and may hold a ":"
		return byName(value, "")

	case refpart.TypedName:
		name, configurationType, ok := refpart.SplitTypedName(value)
		if !ok {
			return "", fmt.Errorf("invalid identifier format: %s", identifier)
		}
		return byName(name, configurationType)

	case "query":
		meta["resolverType"] = "query"
		meta["query"] = value
		return r.resolveByQuery(ctx, value)

	default:
		return "", fmt.Errorf("unsupported resolver type: %s", resolverType)
	}
}

// resolveByNameAndType resolves by name and optional configuration type
func (r *resolver) resolveByNameAndType(ctx context.Context, name, configurationType string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("name cannot be empty")
	}

	listResult := r.service.List(ctx, ListOptions{
		Name:              name,
		ConfigurationType: configurationType,
		OrderBy:           "name",
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	})

	if listResult.Err != nil {
		return "", fmt.Errorf("failed to lookup configuration: %w", listResult.Err)
	}

	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, "configuration", name, listResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	if configurationType != "" {
		return "", core.NewNameNotFoundError("configuration", name, "configuration not found: name=%s, configurationType=%s", name, configurationType)
	}
	return "", core.NewNameNotFoundError("configuration", name, "configuration not found: name=%s", name)
}

// resolveByQuery resolves by custom query
func (r *resolver) resolveByQuery(ctx context.Context, query string) (string, error) {
	ctx = namelookup.Strict(ctx)
	if query == "" {
		return "", fmt.Errorf("query cannot be empty")
	}

	// Restrict the query to configuration files: a plain managed object lookup
	// would also match unrelated objects.
	fullQuery := model.NewInventoryQuery().
		AddFilterPart(fmt.Sprintf("type eq '%s'", FragmentConfiguration), query).
		Build()

	moResult := r.service.listQuery(ctx, ListOptions{
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	}, fullQuery)

	if moResult.Err != nil {
		return "", fmt.Errorf("failed to lookup configuration: %w", moResult.Err)
	}

	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, "configuration", query, moResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	return "", core.ErrNotFound("configuration not found: query=%s", query)
}

// Get retrieves a configuration
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.Configuration] {
	// Resolve ID (supports "name:...", "query:...", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Configuration](err)
	}
	meta["id"] = id

	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewConfiguration, meta)
}

// UpdateOptions are the options to update a configuration.
type UpdateOptions struct {
	// Body is the request body: a map, a json.RawMessage or any JSON value.
	Body any

	// File is an optional binary file. It is uploaded as an inventory binary
	// first, its url is written onto the body and the binary is linked to the
	// configuration as a child addition. In a dry run the upload is reported
	// (POST /inventory/binaries) and not sent, the url is the placeholder
	// {host}/inventory/binaries/{id} and nothing is linked.
	File UploadFileOptions
}

// Update a configuration. The ref is an id or a resolver form (name:, query:).
//
// With a File in the options, the upload, the update and the link run in one
// deferred operation, so confirmation and dry run apply to all of them: a dry
// run reports the upload and the update, and sends nothing.
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.Configuration] {
	if opt.File.IsZero() {
		return s.update(ctx, ref, opt.Body)
	}
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Configuration]{}, func(execCtx context.Context) op.Result[jsonmodels.Configuration] {
		id, err := s.resolveRef(execCtx, ref, nil)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.Configuration](err)
		}
		body, binaryID, err := repoitem.UploadAndSetURL(execCtx, s.binaries, opt.Body, opt.File)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.Configuration](err)
		}
		res := httpcore.Execute(execCtx, s.updateB(id, body), jsonmodels.NewConfiguration)
		if res.Err != nil {
			return res
		}
		repoitem.LinkBinary(execCtx, s.managedObjects, id, binaryID)
		return res
	}), "operation", "update"))
}

func (s *Service) update(ctx context.Context, ref string, body any) op.Result[jsonmodels.Configuration] {
	// Resolve ID (supports "name:...", "query:...", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.Configuration](err)
	}
	meta["id"] = id

	return httpcore.Execute(ctx, s.updateB(id, body), jsonmodels.NewConfiguration, meta)
}

// resolveRef resolves a reference to an id (even under dry run).
func (s *Service) resolveRef(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolver.ResolveID(ctxhelpers.ResolutionContext(ctx), ref, meta)
}

// createFromBody creates a configuration from the Body of the options.
func (s *Service) createFromBody(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Configuration] {
	return repoitem.CreateFromBody(ctx, repoitem.Writer{MO: s.managedObjects, Binaries: s.binaries, Request: s.createB},
		opt.Body, withDefaults, opt.values(), opt.File, jsonmodels.NewConfiguration)
}

// values are the typed fields which are not empty, by key: they are set over the
// body.
func (opt CreateOptions) values() map[string]any {
	return repoitem.Values(map[string]string{
		"name":              opt.Name,
		"configurationType": opt.ConfigurationType,
		"description":       opt.Description,
		"url":               opt.URL,
		"deviceType":        opt.DeviceType,
	}, opt.Fragments, opt.Annotations)
}

// withDefaults adds the configuration type and the c8y_Global fragment to a map
// body when absent; a body of another kind is returned unchanged (the template
// which built it sets them).
func withDefaults(body any) any {
	m, ok := body.(map[string]any)
	if !ok {
		return body
	}
	if _, ok := m["type"]; !ok {
		m["type"] = FragmentConfiguration
	}
	if _, ok := m["c8y_Global"]; !ok {
		m["c8y_Global"] = map[string]any{}
	}
	return m
}

// Delete a configuration. The ID is an id or a resolver form (name:, query:); a
// reference which matches no configuration is an error, and so is a 404 for a
// configuration which is gone; .IgnoreNotFound() accepts both.
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "name:...", "query:...", etc.)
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

// find returns the lookup of the configuration a reference names.
func (s *Service) find(ref string) repoitem.Find[jsonmodels.Configuration] {
	return repoitem.FindByRef(s.resolver.ResolveID, ref, func(ctx context.Context, id string) op.Result[jsonmodels.Configuration] {
		return s.Get(ctx, id, GetOptions{})
	})
}

// GetOrCreate returns the configuration which ref names and creates it from opt
// when there is none. The ref is an id or a resolver form: ByName(name,
// configurationType) or ByQuery(query).
//
//	client.Repository.Configuration.GetOrCreate(ctx,
//	    configuration.ByName("agent", "tedge"),
//	    configuration.CreateOptions{Name: "agent", ConfigurationType: "tedge"})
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
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.Configuration] {
	return repoitem.GetOrCreate(ctx, "getOrCreate", s.find(ref), func(ctx context.Context) op.Result[jsonmodels.Configuration] {
		return s.Create(ctx, opt)
	})
}

// Upsert updates the configuration which ref names, and creates it when there is
// none. Calling it again with the same options changes nothing. It follows the
// rules of managedobjects.Service.Upsert.
//
// The result has one of these states, and Meta["found"] is a bool (false when it
// was created):
//   - [op.StatusCreated]: there was none, and it was created.
//   - [op.StatusUpdated]: it was found and updated. Only the wanted fields are
//     sent, and a fragment replaces the whole fragment.
//   - [op.StatusSkipped]: it was found and an update would change nothing, so
//     none was sent. This is also the state of a found configuration with KeepExisting.
//     The annotations are never a reason for an update.
//
// The ref says how to find the configuration:
//   - "ext:<type>:<external id>" is the safest key. The configuration is created
//     together with its external id.
//   - a name (see ByName) finds the configuration by its name, also by its configurationType
//     when it is given. A missing one is created with them. Names are not unique:
//     two callers at the same time can both create one.
//   - an id or a query only updates. When nothing matches, the call fails with
//     the not found error.
//
// A name or a type in the options which differs from the one of the ref is an
// error, and so are "*" in a name and more than one match. A new configuration gets the
// type of its kind, and needs a name.
//
// With a File an existing item is always updated, as the file is uploaded again,
// unless KeepExisting is set. A URL in the options wins over the file.
func (s *Service) Upsert(ctx context.Context, ref string, opt UpsertOptions) op.Result[jsonmodels.Configuration] {
	// the typed fields without the annotations, which are no reason for an update
	wanted := opt.CreateOptions
	wanted.Annotations = nil
	return repoitem.ItemUpsert[jsonmodels.Configuration]{
		Ref:             ref,
		Body:            opt.Body,
		Values:          wanted.values(),
		Annotations:     opt.Annotations,
		CreateFragments: opt.CreateFragments,
		KeepExisting:    opt.KeepExisting,
		Kind:            refkind.HasType("configuration item", FragmentConfiguration),
		Type:            FragmentConfiguration,
		TypeKey:         "configurationType",
		Global:          true,
		File:            opt.File,
		URL:             opt.URL,
		Get: func(ctx context.Context, ref string) op.Result[jsonmodels.Configuration] {
			return s.Get(ctx, ref, GetOptions{})
		},
		Create: func(ctx context.Context, body map[string]any) op.Result[jsonmodels.Configuration] {
			return s.Create(ctx, CreateOptions{Body: body, File: opt.File, URL: opt.URL})
		},
		Update: func(ctx context.Context, id string, body any) op.Result[jsonmodels.Configuration] {
			return s.update(ctx, id, body)
		},
		NewT:     jsonmodels.NewConfiguration,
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
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL("/inventory/managedObjects")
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
