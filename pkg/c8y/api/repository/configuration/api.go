package configuration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/tidwall/sjson"
	"resty.dev/v3"
)

var apiManagedObject = "/inventory/managedObjects/{id}"

const resultProperty = "managedObjects"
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
	File              UploadFileOptions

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
		})

		if result.IsError() {
			return op.Failed[jsonmodels.Configuration](result.Err, result.IsRetryable())
		}

		// Convert ManagedObject result to Configuration result
		configResult := op.Result[jsonmodels.Configuration]{
			Data:       jsonmodels.NewConfiguration(result.Data.Bytes()),
			Status:     result.Status,
			HTTPStatus: result.HTTPStatus,
			Err:        result.Err,
			Meta:       result.Meta,
		}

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
	binaryResult := s.binaries.Create(ctx, opt)
	if binaryResult.IsError() {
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
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.Configuration] {
	base := opts.query(opts.Strategy != pagination.StrategyIDKeyset)
	strategy, err := managedobjects.ResolveListStrategy(opts.Strategy, base, opts)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.Configuration](err)
	}
	return pagination.PaginateWith(
		ctx,
		pagination.PageRequest{PaginationOptions: opts.PaginationOptions},
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.Configuration] {
			o := opts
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

// ByName constructs a name-based reference with optional configuration type
func ByName(name string, configurationType ...string) string {
	if len(configurationType) > 0 && configurationType[0] != "" {
		return "name:" + name + ":" + configurationType[0]
	}
	return "name:" + name
}

// ByQuery constructs a custom query reference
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

	if identifier == "" {
		return "", fmt.Errorf("identifier cannot be empty")
	}

	// Direct ID (no prefix)
	if !strings.Contains(identifier, ":") {
		meta["resolverType"] = "id"
		return identifier, nil
	}

	parts := strings.Split(identifier, ":")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid identifier format: %s", identifier)
	}

	resolverType := parts[0]

	switch resolverType {
	case "id":
		meta["resolverType"] = "id"
		return strings.Join(parts[1:], ":"), nil

	case "name":
		name := parts[1]
		configurationType := ""
		if len(parts) >= 3 {
			configurationType = parts[2]
		}
		meta["resolverType"] = "name"
		meta["name"] = name
		if configurationType != "" {
			meta["configurationType"] = configurationType
		}
		return r.resolveByNameAndType(ctx, name, configurationType)

	case "query":
		query := strings.Join(parts[1:], ":")
		meta["resolverType"] = "query"
		meta["query"] = query
		return r.resolveByQuery(ctx, query)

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
			PageSize: 1,
		},
	})

	if listResult.Err != nil {
		return "", fmt.Errorf("failed to lookup configuration: %w", listResult.Err)
	}

	for item := range listResult.Data.Iter() {
		found := jsonmodels.NewConfiguration(item.Bytes())
		return found.ID(), nil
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
			PageSize: 1,
		},
	}, fullQuery)

	if moResult.Err != nil {
		return "", fmt.Errorf("failed to lookup configuration: %w", moResult.Err)
	}

	for item := range moResult.Data.Iter() {
		found := jsonmodels.NewConfiguration(item.Bytes())
		return found.ID(), nil
	}

	return "", core.ErrNotFound("configuration not found: query=%s", query)
}

// Get retrieves a configuration
func (s *Service) Get(ctx context.Context, ID string, opt GetOptions) op.Result[jsonmodels.Configuration] {
	// Resolve ID (supports "name:...", "query:...", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ID
	id, err := s.resolver.ResolveID(resolutionCtx, ID, meta)
	if err != nil {
		return op.Failed[jsonmodels.Configuration](err, false)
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
	// configuration as a child addition.
	File UploadFileOptions
}

// Update a configuration. The ref is an id or a resolver form (name:, query:).
//
// With a File in the options, the upload, the update and the link run in one
// deferred operation, so confirmation and dry run apply to all of them.
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.Configuration] {
	if opt.File.IsZero() {
		return s.update(ctx, ref, opt.Body)
	}
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Configuration]{}, func(execCtx context.Context) op.Result[jsonmodels.Configuration] {
		id, err := s.resolveRef(execCtx, ref, nil)
		if err != nil {
			return op.Failed[jsonmodels.Configuration](err, false)
		}
		body, binaryID, err := s.uploadAndSetURL(execCtx, opt.Body, opt.File)
		if err != nil {
			return op.Failed[jsonmodels.Configuration](err, true)
		}
		res := httpcore.Execute(execCtx, s.updateB(id, body), jsonmodels.NewConfiguration)
		if res.Err != nil {
			return res
		}
		s.linkBinary(execCtx, id, binaryID)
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
		return op.Failed[jsonmodels.Configuration](err, false)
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
	if opt.File.IsZero() {
		body, err := opt.applyTo(withDefaults(opt.Body))
		if err != nil {
			return op.Failed[jsonmodels.Configuration](err, false)
		}
		return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewConfiguration)
	}
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Configuration]{}, func(execCtx context.Context) op.Result[jsonmodels.Configuration] {
		body, binaryID, err := s.uploadAndSetURL(execCtx, opt.Body, opt.File)
		if err != nil {
			return op.Failed[jsonmodels.Configuration](err, true)
		}
		body, err = opt.applyTo(withDefaults(body))
		if err != nil {
			return op.Failed[jsonmodels.Configuration](err, false)
		}
		res := httpcore.Execute(execCtx, s.createB(body), jsonmodels.NewConfiguration)
		if res.Err != nil {
			return res
		}
		s.linkBinary(execCtx, res.Data.ID(), binaryID)
		return res
	}), "operation", "create"))
}

// applyTo applies the typed fields which are not empty over the body. A body
// which no typed field changes is returned as it is.
func (opt CreateOptions) applyTo(body any) (any, error) {
	values := map[string]any{}
	set := func(key, value string) {
		if value != "" {
			values[key] = value
		}
	}
	set("name", opt.Name)
	set("configurationType", opt.ConfigurationType)
	set("description", opt.Description)
	set("url", opt.URL)
	set("deviceType", opt.DeviceType)
	for _, list := range [][]model.Fragment{opt.Fragments, opt.Annotations} {
		for _, fr := range list {
			if fr != nil {
				values[fr.FragmentKey()] = fr
			}
		}
	}
	if len(values) == 0 {
		return body, nil
	}
	switch b := body.(type) {
	case map[string]any:
		for key, value := range values {
			b[key] = value
		}
		return b, nil
	case json.RawMessage:
		return setKeys(b, values)
	case []byte:
		return setKeys(b, values)
	default:
		return body, nil
	}
}

func setKeys(body []byte, values map[string]any) (any, error) {
	var err error
	for key, value := range values {
		if body, err = sjson.SetBytes(body, key, value); err != nil {
			return nil, err
		}
	}
	return json.RawMessage(body), nil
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

// uploadAndSetURL uploads the binary file and writes its self url onto the body,
// returning the updated body and the uploaded binary's id.
//
// The upload runs for real even under dry run (like a name to id resolution):
// the url of the configuration must reference an uploaded binary for the
// rendered request to be meaningful.
func (s *Service) uploadAndSetURL(ctx context.Context, body any, file UploadFileOptions) (any, string, error) {
	res := s.binaries.Create(ctxhelpers.ResolutionContext(ctx), file)
	if res.IsError() {
		return body, "", fmt.Errorf("failed to upload binary: %w", res.Err)
	}
	out, err := setURL(body, res.Data.Self())
	if err != nil {
		return body, "", err
	}
	return out, res.Data.ID(), nil
}

// setURL writes the url onto a body which is nil, a map, a json.RawMessage or
// bytes; another kind of body is returned unchanged.
func setURL(body any, url string) (any, error) {
	switch b := body.(type) {
	case nil:
		return map[string]any{"url": url}, nil
	case map[string]any:
		b["url"] = url
		return b, nil
	case json.RawMessage:
		return sjson.SetBytes(b, "url", url)
	case []byte:
		return sjson.SetBytes(b, "url", url)
	default:
		return body, nil
	}
}

// linkBinary links an uploaded binary to the configuration as a child addition.
// It is best effort: a missing id (a dry run) or a failure of the link does not
// fail the create or update.
func (s *Service) linkBinary(ctx context.Context, moID, binaryID string) {
	if moID == "" || binaryID == "" {
		return
	}
	_ = s.managedObjects.ChildAdditions.Assign(ctx, moID, binaryID)
}

// Delete a configuration. The ID is an id or a resolver form (name:, query:); a
// reference which matches no configuration is an error, a configuration which
// is already deleted (404) is not.
func (s *Service) Delete(ctx context.Context, ID string, opt DeleteOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "name:...", "query:...", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ID
	id, err := s.resolver.ResolveID(resolutionCtx, ID, meta)
	if err != nil {
		return op.Failed[core.NoContent](err, false)
	}
	meta["id"] = id

	return httpcore.ExecuteNoContent(ctx, s.deleteB(id, opt), meta).IgnoreNotFound()
}

// GetOrCreate searches by name and optional configuration type, creating if not found
func (s *Service) GetOrCreate(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Configuration] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Configuration]{}, func(execCtx context.Context) op.Result[jsonmodels.Configuration] {
		finder := func(ctx context.Context) (op.Result[jsonmodels.Configuration], bool) {
			listResult := s.List(ctx, ListOptions{
				Name:              opt.Name,
				ConfigurationType: opt.ConfigurationType,
				PaginationOptions: pagination.PaginationOptions{
					PageSize: 1,
				},
			})

			if listResult.Err != nil {
				return op.Result[jsonmodels.Configuration]{}, false
			}

			for item := range listResult.Data.Iter() {
				found := jsonmodels.NewConfiguration(item.Bytes())
				result := op.OK(found)
				result.HTTPStatus = listResult.HTTPStatus
				result.Meta["lookupMethod"] = "name"
				return result, true
			}

			return op.Result[jsonmodels.Configuration]{}, false
		}

		creator := func(ctx context.Context) op.Result[jsonmodels.Configuration] {
			return s.Create(ctx, opt)
		}

		return op.GetOrCreateR(execCtx, finder, creator)
	}), "operation", "getOrCreate"))
}

// UpsertByName searches by name and optional configuration type, updating if found or creating if not found
func (s *Service) UpsertByName(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Configuration] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Configuration]{}, func(execCtx context.Context) op.Result[jsonmodels.Configuration] {
		finder := func(ctx context.Context) (op.Result[jsonmodels.Configuration], bool) {
			listResult := s.List(ctx, ListOptions{
				Name:              opt.Name,
				ConfigurationType: opt.ConfigurationType,
				PaginationOptions: pagination.PaginationOptions{
					PageSize: 1,
				},
			})

			if listResult.Err != nil {
				return op.Result[jsonmodels.Configuration]{}, false
			}

			for item := range listResult.Data.Iter() {
				found := jsonmodels.NewConfiguration(item.Bytes())
				result := op.OK(found)
				result.HTTPStatus = listResult.HTTPStatus
				result.Meta["lookupMethod"] = "name"
				return result, true
			}

			return op.Result[jsonmodels.Configuration]{}, false
		}

		updater := func(ctx context.Context, existing op.Result[jsonmodels.Configuration]) op.Result[jsonmodels.Configuration] {
			updateBody := opt.desiredBody()

			// Skip the update when the desired state already matches and no
			// binary needs replacing; annotations are excluded from the
			// comparison so they never force an update
			if opt.File.IsZero() && op.DesiredStateMatches(updateBody, existing.Data.Bytes()) {
				result := op.Skipped(existing.Data, "no changes detected")
				result.HTTPStatus = existing.HTTPStatus
				return result
			}

			// Handle binary upload and child addition linking
			if opt.URL != "" || opt.File.FilePath != "" {
				url, err := s.uploadBinaryIfNeeded(ctx, opt.URL, opt.File)
				if err != nil {
					return op.Failed[jsonmodels.Configuration](err, true)
				}
				if url != "" {
					updateBody["url"] = url

					// If a new binary was uploaded (not just URL provided), link it as child addition
					if opt.File.FilePath != "" {
						// Extract binary ID from URL (last segment)
						// URL format: https://.../inventory/binaries/{id}
						binaryID := extractIDFromURL(url)
						if binaryID != "" {
							additionResult := s.managedObjects.ChildAdditions.Create(ctx, existing.Data.ID(), binaryID)
							if additionResult.IsError() {
								// Don't fail the update if child addition fails, just note in meta
								updateBody["_childAdditionError"] = additionResult.Err.Error()
							}
						}
					}
				}
			}

			return s.Update(ctx, existing.Data.ID(), UpdateOptions{Body: opt.annotate(updateBody)})
		}

		creator := func(ctx context.Context) op.Result[jsonmodels.Configuration] {
			return s.Create(ctx, opt)
		}

		return op.UpsertR(execCtx, finder, updater, creator)
	}), "operation", "upsertByName"))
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
