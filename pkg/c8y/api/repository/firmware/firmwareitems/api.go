package firmwareitems

import (
	"context"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/internal/repoitem"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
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
	body["type"] = FragmentFirmware
	body["name"] = opt.Name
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
		})

		if result.Err != nil {
			return op.Failed[jsonmodels.Firmware](result.Err, result.Retryable)
		}

		// Convert ManagedObject result to Firmware result
		firmwareResult := op.Result[jsonmodels.Firmware]{
			Data:       jsonmodels.NewFirmware(result.Data.Bytes()),
			Status:     result.Status,
			HTTPStatus: result.HTTPStatus,
			Meta:       result.Meta,
			DryRun:     result.DryRun,
			Request:    result.Request,
		}

		return firmwareResult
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
}

// List firmware items
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Firmware] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewFirmware)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	query := model.NewInventoryQuery().
		AddOrderBy("name").
		AddOrderBy("creationTime").
		AddFilterEqStr("type", FragmentFirmware).
		AddFilterEqStr("name", opt.Name).
		AddFilterPart(opt.Query)

	if opt.DeviceType != "" {
		query.AddFilterEqStr("c8y_Filter.type", opt.DeviceType)
	}

	listOpts := managedobjects.ListOptions{
		Query:      query.Build(),
		GetOptions: opt.GetOptions,
		PaginationOptions: pagination.PaginationOptions{
			CurrentPage: opt.CurrentPage,
			PageSize:    opt.PageSize,
		},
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
// By default (api.NameLookupStrict) a query which matches more than one firmware item fails with an
// error for which api.IsAmbiguous is true; api.NameLookupFirstMatch takes the first match.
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

	parts := strings.Split(identifier, ":")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid identifier format: %s", identifier)
	}

	resolverType := parts[0]

	switch resolverType {
	case "name":
		name := parts[1]
		meta["resolverType"] = "name"
		meta["name"] = name
		return r.resolveByName(ctx, name)

	case "query":
		query := strings.Join(parts[1:], ":")
		meta["resolverType"] = "query"
		meta["query"] = query
		return r.resolveByQuery(ctx, query)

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

// Delete a firmware.
//
// Binaries uploaded for the versions and patches of this firmware are managed
// objects of their own, tied to a version or patch by its url alone. Deleting
// the firmware (with or without ForceCascade) leaves every one of them in the
// tenant; each needs its own client.Binaries.Delete with the id found at the
// end of its url. For a File given to CreateOptions the firmware holds the
// binary as a child addition, and what Delete does to it was not checked.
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

// Upsert updates the firmware item which ref names with opt and creates it when
// there is none (see GetOrCreate for the ref). An update which would not change
// the item is skipped; the annotations never trigger an update by themselves.
func (s *Service) Upsert(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.Firmware] {
	return repoitem.Upsert(ctx, "upsert", s.find(ref), s.updater(opt), func(ctx context.Context) op.Result[jsonmodels.Firmware] {
		return s.Create(ctx, opt)
	})
}

// updater updates an existing firmware item to the desired state of opt.
func (s *Service) updater(opt CreateOptions) func(context.Context, op.Result[jsonmodels.Firmware]) op.Result[jsonmodels.Firmware] {
	return func(ctx context.Context, existing op.Result[jsonmodels.Firmware]) op.Result[jsonmodels.Firmware] {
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
				return httpcore.FailedBefore[jsonmodels.Firmware](err)
			}
			if url != "" {
				updateBody["url"] = url

				// If a new binary was uploaded (not just URL provided), link it as child addition
				if opt.File.FilePath != "" {
					// Extract binary ID from URL (last segment)
					// URL format: https://.../inventory/binaries/{id}
					binaryID := extractIDFromURL(url)
					if binaryID != "" {
						additionResult := s.managedObjects.ChildAdditions.Assign(ctx, existing.Data.ID(), childadditions.AssignOptions{ChildID: binaryID}).IgnoreConflict()
						if additionResult.Err != nil {
							// Don't fail the update if child addition fails, just note in meta
							updateBody["_childAdditionError"] = additionResult.Err.Error()
						}
					}
				}
			}
		}

		return s.Update(ctx, existing.Data.ID(), UpdateOptions{Body: opt.annotate(updateBody)})
	}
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
