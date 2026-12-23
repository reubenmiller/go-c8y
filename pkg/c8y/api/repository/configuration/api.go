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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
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

// desiredBody returns the managed-fields body used for change detection:
// everything Create writes except c8y_Global (a marker the platform manages)
// and the binary file (which cannot be compared by value).
func (opt CreateOptions) desiredBody() map[string]any {
	body := make(map[string]any)
	for _, fr := range opt.Fragments {
		if fr != nil {
			body[fr.FragmentKey()] = fr
		}
	}
	body["type"] = FragmentConfiguration
	body["name"] = opt.Name
	body["configurationType"] = opt.ConfigurationType
	if opt.Description != "" {
		body["description"] = opt.Description
	}
	if opt.URL != "" {
		body["url"] = opt.URL
	}
	if opt.DeviceType != "" {
		body["deviceType"] = opt.DeviceType
	}
	return body
}

// annotate merges the annotation fragments into a body
func (opt CreateOptions) annotate(body map[string]any) map[string]any {
	for _, fr := range opt.Annotations {
		if fr != nil {
			body[fr.FragmentKey()] = fr
		}
	}
	return body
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

		// a failed link has the error and the data of the created object
		if result.Err != nil && len(result.Data.Bytes()) == 0 {
			return op.Failed[jsonmodels.Configuration](result.Err, result.Retryable)
		}

		// Convert ManagedObject result to Configuration result
		configResult := op.Result[jsonmodels.Configuration]{
			Data:       jsonmodels.NewConfiguration(result.Data.Bytes()),
			Status:     result.Status,
			HTTPStatus: result.HTTPStatus,
			Meta:       result.Meta,
			DryRun:     result.DryRun,
			Request:    result.Request,
		}

		// not op.Failed: a failed link keeps the data of the item
		configResult.Err = result.Err
		return configResult
	}), "operation", "create"))
}

// uploadBinaryIfNeeded uploads a binary file if needed, or returns the provided URL
func (s *Service) uploadBinaryIfNeeded(ctx context.Context, binaryUrl string, opt UploadFileOptions) (string, error) {
	// If URL is already provided, use it
	if binaryUrl != "" {
		return binaryUrl, nil
	}

	// If no file provided, return empty
	if opt.FilePath == "" {
		return "", nil
	}

	// Upload the file
	binaryResult := s.binaries.Create(ctx, binaries.CreateOptions(opt))
	if binaryResult.Err != nil {
		return "", fmt.Errorf("failed to upload binary: %w", binaryResult.Err)
	}

	return binaryResult.Data.Self(), nil
}

// extractIDFromURL extracts the ID from a Cumulocity URL
// Example: https://tenant.cumulocity.com/inventory/binaries/12345 -> "12345"
func extractIDFromURL(url string) string {
	if url == "" {
		return ""
	}
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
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
// By default (api.NameLookupStrict) a query which matches more than one configuration fails with an
// error for which api.IsAmbiguous is true; api.NameLookupFirstMatch takes the first match.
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
	case "id":
		meta["resolverType"] = "id"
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

// Upsert updates the configuration which ref names with opt and creates it
// when there is none (see GetOrCreate for the ref). An update which would not
// change the configuration is skipped; the annotations never trigger an update
// by themselves.
func (s *Service) Upsert(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.Configuration] {
	return repoitem.Upsert(ctx, "upsert", s.find(ref), s.updater(opt), func(ctx context.Context) op.Result[jsonmodels.Configuration] {
		return s.Create(ctx, opt)
	})
}

// updater updates an existing configuration to the desired state of opt.
func (s *Service) updater(opt CreateOptions) func(context.Context, op.Result[jsonmodels.Configuration]) op.Result[jsonmodels.Configuration] {
	return func(ctx context.Context, existing op.Result[jsonmodels.Configuration]) op.Result[jsonmodels.Configuration] {
		updateBody := opt.desiredBody()

		// Skip the update when the desired state already matches and no
		// binary needs replacing; annotations are excluded from the
		// comparison so they never force an update
		if opt.File.IsZero() && op.DesiredStateMatches(updateBody, existing.Data.Bytes()) {
			result := op.Skipped(existing.Data, "no changes detected")
			result.HTTPStatus = existing.HTTPStatus
			return result
		}

		var link op.Result[core.NoContent]
		// Handle binary upload and child addition linking
		if opt.URL != "" || opt.File.FilePath != "" {
			url, err := s.uploadBinaryIfNeeded(ctx, opt.URL, opt.File)
			if err != nil {
				return httpcore.FailedBefore[jsonmodels.Configuration](err)
			}
			if url != "" {
				updateBody["url"] = url

				// If a new binary was uploaded (not just URL provided), link it as child addition
				if opt.File.FilePath != "" {
					// Extract binary ID from URL (last segment)
					// URL format: https://.../inventory/binaries/{id}
					binaryID := extractIDFromURL(url)
					if binaryID != "" {
						link = repoitem.LinkBinary(ctx, s.managedObjects, existing.Data.ID(), binaryID)
					}
				}
			}
		}

		return repoitem.WithLink(s.Update(ctx, existing.Data.ID(), UpdateOptions{Body: opt.annotate(updateBody)}), link)
	}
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
