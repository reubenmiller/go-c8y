package firmwarepatches

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/internal/repoitem"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/namelookup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/upsert"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

const resultProperty = "managedObjects"

// resourcePatch is the resource name of a not found error of a lookup.
const resourcePatch = "firmware patch"

func newService(s *httpcore.Service) *Service {
	service := &Service{
		svc:            *s,
		firmware:       servicefactory.New[*firmwareitems.Service](s),
		managedObjects: servicefactory.New[*managedobjects.Service](s),
		binaries:       servicefactory.New[*binaries.Service](s),
	}
	service.resolver = newResolver(service)
	return service
}

// Service provides firmware patch operations
type Service struct {
	svc            httpcore.Service
	firmware       *firmwareitems.Service
	managedObjects *managedobjects.Service
	binaries       *binaries.Service
	resolver       *resolver
}

// UploadFileOptions is the file of a firmware patch: a path or a reader.
type UploadFileOptions = core.UploadFileOptions

// CreateOptions are the options of [Service.Create]. The firmware is the
// positional parameter of Create.
type CreateOptions struct {
	Version           string
	DependencyVersion string
	// Dependency is sent as c8y_Patch.dependency instead of DependencyVersion
	// when it is set, with the JSON type it has
	Dependency any
	URL        string
	File       core.UploadFileOptions
}

// Create creates a firmware patch. An uploaded File is linked to the patch as a
// child addition. When that fails, the result has the error and the data of the
// created patch.
func (s *Service) Create(ctx context.Context, firmwareID string, opt CreateOptions) op.Result[jsonmodels.FirmwarePatch] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.FirmwarePatch]{}, func(execCtx context.Context) op.Result[jsonmodels.FirmwarePatch] {
		resolvedID, err := s.firmware.ResolveID(execCtx, firmwareID, nil)
		if err != nil {
			return op.Failed[jsonmodels.FirmwarePatch](
				fmt.Errorf("failed to resolve firmware ID: %w", err),
				false,
			)
		}

		url, binaryID, err := repoitem.UploadBinary(execCtx, s.binaries, opt.URL, opt.File)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.FirmwarePatch](err)
		}

		var dependency any = opt.DependencyVersion
		if opt.Dependency != nil {
			dependency = opt.Dependency
		}
		patchBody := map[string]any{
			"type": "c8y_FirmwareBinary",
			"c8y_Firmware": map[string]any{
				"version": opt.Version,
				"url":     url,
			},
			"c8y_Patch": map[string]any{
				"dependency": dependency,
			},
			"c8y_Global": map[string]any{},
		}

		res := httpcore.Execute(execCtx, s.createB(resolvedID, patchBody), jsonmodels.NewFirmwarePatch)
		return repoitem.LinkCreated(execCtx, s.managedObjects, res, binaryID)
	}), "operation", "create"))
}

// ListOptions are the options of List. They are filters of an inventory query
// and are not sent as query parameters: the firmware, the version, the
// dependency version, the URL and a free query. The embedded GetOptions and
// PaginationOptions apply too.
type ListOptions struct {
	FirmwareID        string `url:"-"`
	Version           string `url:"-"`
	DependencyVersion string `url:"-"`
	URL               string `url:"-"`
	Query             string `url:"-"`

	// GetOptions controls the managed-object detail returned (withParents,
	// withChildren, ...). withParents is needed to populate the parent firmware
	// references read by the patch model.
	managedobjects.GetOptions

	pagination.PaginationOptions
}

// List lists firmware patches
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.FirmwarePatch] {
	// Resolve firmware name to ID if needed. A plain numeric id is used directly:
	// this avoids a redundant GET and, under --dry, keeps the bygroupid filter
	// correct (the GET would otherwise be intercepted and return an empty id).
	if !source.IsID(opt.FirmwareID) {
		firmwareResult := s.firmware.Get(ctx, opt.FirmwareID, firmwareitems.GetOptions{})
		if firmwareResult.Err != nil {
			return httpcore.FailedBefore[jsonmodels.FirmwarePatch](
				fmt.Errorf("failed to resolve firmware: %w", firmwareResult.Err),
			)
		}
		opt.FirmwareID = firmwareResult.Data.ID()
	}

	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewFirmwarePatch)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	// Filter order matches the v1 query builder: the group/fragment scope
	// (bygroupid, has(c8y_Patch)) precedes the c8y_Patch.dependency comparison.
	// AND is commutative so this is purely cosmetic for the request, but the
	// golden tests assert the exact ordering.
	query := model.NewInventoryQuery().
		AddFilterEqStr("type", "c8y_FirmwareBinary").
		AddFilterEqStr("c8y_Firmware.version", opt.Version).
		AddFilterEqStr("c8y_Firmware.url", opt.URL).
		AddFilterPart(opt.Query).
		ByGroupID(opt.FirmwareID).
		HasFragment("c8y_Patch").
		AddFilterEqStr("c8y_Patch.dependency", opt.DependencyVersion).
		AddOrderBy("c8y_Firmware.version").
		AddOrderBy("creationTime")

	listOpts := managedobjects.ListOptions{
		Query:             query.Build(),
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

// ListAll returns an iterator for all firmware patches
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.FirmwarePatch] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.FirmwarePatch] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewFirmwarePatch,
	)
}

// GetOptions are the managed object get options (withParents, withChildren,
// withChildrenCount, skipChildrenNames, withLatestValues and withGroups).
type GetOptions = managedobjects.GetOptions

// Get retrieves a firmware patch
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.FirmwarePatch] {
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.FirmwarePatch](err)
	}
	meta["id"] = id

	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewFirmwarePatch, meta)
}

// UpdateOptions are the options to update a firmware patch (see
// managedobjects.UpdateOptions): the update sends Body with the typed fields
// applied over it.
type UpdateOptions = managedobjects.UpdateOptions

// Update updates a firmware patch. The ref is an id or a resolver form (see
// ResolveID).
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.FirmwarePatch] {
	return repoitem.Update(ctx, s.resolver.ResolveID, ref, opt, s.updateB, jsonmodels.NewFirmwarePatch)
}

// DeleteOptions are the options of Delete. ForceCascade, when true, deletes the
// whole hierarchy without checking the type of the managed object.
type DeleteOptions struct {
	// ForceCascade deletes the whole hierarchy without checking the type of the managed object.
	// Nil sends forceCascade=false.
	ForceCascade *bool `url:"forceCascade,omitempty"`
}

// Delete deletes a firmware patch. With ForceCascade the uploaded binary, which
// is a child addition of it, is removed too. Without ForceCascade the binary
// stays; client.Binaries.Delete removes it (the id ends the url).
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

// ResolveID resolves a firmware patch identifier to an ID using the resolver.
// This is a convenience method that wraps the Resolver.ResolveID.
// Supported formats:
//   - "12345" - direct ID
//   - "version:1.0.1:firmware:12345" - by version and firmware ID
//   - "version:1.0.1:name:MyFirmware" - by version and firmware name
//   - "version:1.0.1:dependency:1.0.0:firmware:12345" - by version, dependency and firmware ID
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolver.ResolveID(ctx, ref, meta)
}

// resolver handles firmware patch resolution
type resolver struct {
	service *Service
}

// newResolver creates a new firmware patch resolver
func newResolver(service *Service) *resolver {
	return &resolver{service: service}
}

// ByID constructs a direct ID reference
func ByID(id string) string {
	return id
}

// The By* functions of a version write a ":" of a value as "%3A" and a "%"
// as "%25", so each value is taken literally. Build a reference with them.

// ByVersion constructs a version-based reference using firmware ID
func ByVersion(version, firmwareID string) string {
	return refpart.Join("version", version, "firmware", firmwareID)
}

// ByVersionAndName constructs a version-based reference using firmware name
func ByVersionAndName(version, firmwareName string) string {
	return refpart.Join("version", version, "name", firmwareName)
}

// ByVersionAndDependency constructs a version with dependency reference
func ByVersionAndDependency(version, dependency, firmwareID string) string {
	return refpart.Join("version", version, "dependency", dependency, "firmware", firmwareID)
}

// ResolveID resolves a firmware patch identifier to an ID
// Supported formats:
//   - "12345" - direct ID
//   - "version:1.0.1:firmware:12345" - by version and firmware ID
//   - "version:1.0.1:name:MyFirmware" - by version and firmware name
//   - "version:1.0.1:dependency:1.0.0:firmware:12345" - by version, dependency and firmware ID
func (r *resolver) ResolveID(ctx context.Context, identifier string, meta map[string]any) (_ string, resolveErr error) {
	defer func() { resolveErr = core.WrapLookup(resourcePatch, identifier, resolveErr) }()
	if meta == nil {
		meta = make(map[string]any)
	}

	if strings.TrimSpace(identifier) == "" {
		return "", core.EmptyReference("identifier")
	}

	if !strings.Contains(identifier, ":") {
		meta["resolverType"] = "id"
		return identifier, nil
	}

	// the values of the By* functions are escaped
	parts := refpart.Split(identifier)
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid identifier format: %s", identifier)
	}

	resolverType := parts[0]

	switch resolverType {
	case "version":
		if len(parts) < 4 {
			return "", fmt.Errorf("version resolver requires format 'version:VERSION:firmware:ID' or 'version:VERSION:name:NAME': %s", identifier)
		}
		version := parts[1]
		lookupType := parts[2]

		meta["resolverType"] = "version"
		meta["version"] = version

		// a part too many is a ":" which is not escaped: fail instead of
		// looking up a shortened name
		expected := 4
		if lookupType == "dependency" {
			expected = 6
		}
		if len(parts) > expected {
			return "", fmt.Errorf("too many parts in the version reference: %s", identifier)
		}

		switch lookupType {
		case "firmware":
			firmwareID := parts[3]
			meta["firmwareID"] = firmwareID
			return r.resolveByVersionAndFirmwareID(ctx, version, "", firmwareID)

		case "name":
			firmwareName := parts[3]
			meta["firmwareName"] = firmwareName
			return r.resolveByVersionAndFirmwareName(ctx, version, "", firmwareName)

		case "dependency":
			if len(parts) < 6 {
				return "", fmt.Errorf("dependency resolver requires format 'version:VERSION:dependency:DEP:firmware:ID': %s", identifier)
			}
			dependency := parts[3]
			lookupType2 := parts[4]
			lookupValue2 := parts[5]

			meta["dependency"] = dependency

			switch lookupType2 {
			case "firmware":
				meta["firmwareID"] = lookupValue2
				return r.resolveByVersionAndFirmwareID(ctx, version, dependency, lookupValue2)

			case "name":
				meta["firmwareName"] = lookupValue2
				return r.resolveByVersionAndFirmwareName(ctx, version, dependency, lookupValue2)

			default:
				return "", fmt.Errorf("unsupported dependency lookup type: %s", lookupType2)
			}

		default:
			return "", fmt.Errorf("unsupported version lookup type: %s", lookupType)
		}

	default:
		return "", fmt.Errorf("unsupported resolver type: %s", resolverType)
	}
}

func (r *resolver) resolveByVersionAndFirmwareID(ctx context.Context, version, dependency, firmwareID string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("version cannot be empty")
	}
	if firmwareID == "" {
		return "", fmt.Errorf("firmwareID cannot be empty")
	}

	listResult := r.service.List(ctx, ListOptions{
		FirmwareID:        firmwareID,
		Version:           version,
		DependencyVersion: dependency,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	})

	if listResult.Err != nil {
		return "", fmt.Errorf("failed to lookup patch: %w", listResult.Err)
	}

	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, resourcePatch, version, listResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	if dependency != "" {
		return "", core.NewNameNotFoundError(resourcePatch, version, "patch not found: firmware=%s, version=%s, dependency=%s", firmwareID, version, dependency)
	}
	return "", core.NewNameNotFoundError(resourcePatch, version, "patch not found: firmware=%s, version=%s", firmwareID, version)
}

func (r *resolver) resolveByVersionAndFirmwareName(ctx context.Context, version, dependency, firmwareName string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("version cannot be empty")
	}
	if firmwareName == "" {
		return "", fmt.Errorf("firmware name cannot be empty")
	}

	identifier := "name:" + firmwareName
	firmwareResult := r.service.firmware.Get(ctx, identifier, firmwareitems.GetOptions{})
	if firmwareResult.Err != nil {
		return "", fmt.Errorf("failed to resolve firmware name: %w", firmwareResult.Err)
	}

	firmwareID := firmwareResult.Data.ID()
	return r.resolveByVersionAndFirmwareID(ctx, version, dependency, firmwareID)
}

// CreatePatchOptions are the options of CreatePatch: the firmware (by name or by
// id) which the patch belongs to, the version and dependency version of the
// patch, a URL or a file for the binary.
type CreatePatchOptions struct {
	FirmwareName      string
	FirmwareID        string
	Version           string
	DependencyVersion string
	// Dependency is sent as c8y_Patch.dependency instead of DependencyVersion
	// when it is set, with the JSON type it has.
	Dependency any
	URL        string
	File       core.UploadFileOptions
}

// CreatePatch creates a firmware patch with automatic firmware resolution
func (s *Service) CreatePatch(ctx context.Context, opt CreatePatchOptions) op.Result[jsonmodels.FirmwarePatch] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.FirmwarePatch]{}, func(execCtx context.Context) op.Result[jsonmodels.FirmwarePatch] {
		var firmwareID string
		if opt.FirmwareID != "" {
			firmwareID = opt.FirmwareID
		} else if opt.FirmwareName != "" {
			firmwareResult := s.firmware.Get(execCtx, firmwareitems.ByName(opt.FirmwareName), firmwareitems.GetOptions{})
			if firmwareResult.Err != nil {
				return httpcore.FailedBefore[jsonmodels.FirmwarePatch](
					fmt.Errorf("failed to resolve firmware: %w", firmwareResult.Err),
				)
			}
			firmwareID = firmwareResult.Data.ID()
		} else {
			return op.Failed[jsonmodels.FirmwarePatch](
				fmt.Errorf("must specify FirmwareID or FirmwareName"),
				false,
			)
		}

		createOpt := CreateOptions{
			Version:           opt.Version,
			DependencyVersion: opt.DependencyVersion,
			Dependency:        opt.Dependency,
			URL:               opt.URL,
			File:              opt.File,
		}
		return s.Create(execCtx, firmwareID, createOpt)
	}), "operation", "createPatch"))
}

// find returns the lookup of the firmware patch a reference names.
func (s *Service) find(ref string) repoitem.Find[jsonmodels.FirmwarePatch] {
	return repoitem.FindByRef(s.resolver.ResolveID, ref, func(ctx context.Context, id string) op.Result[jsonmodels.FirmwarePatch] {
		return s.Get(ctx, id, GetOptions{})
	})
}

// GetOrCreate returns the firmware patch which ref names and creates it from
// opt when there is none. The ref is an id or a resolver form: ByVersion,
// ByVersionAndName or ByVersionAndDependency. opt is what CreatePatch would
// send (it names the firmware, the version, the dependency and the binary).
//
// The result has Status [op.StatusCreated] when it created the object and
// [op.StatusOK] when it found one, and Meta["found"] is a bool (true when it
// found one).
//
// Only a not found result creates: any other lookup error (401, 500, a timeout)
// ends the call with that error, and nothing is created. In a dry run the lookup
// and the read of the found object are sent for real; the create is not sent,
// and its result has ID() == core.DryRunID, so test Result.DryRun before you
// use the id. A patch needs its firmware: when the firmware does not exist, a
// dry run fails with the not found error of the firmware lookup.
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreatePatchOptions) op.Result[jsonmodels.FirmwarePatch] {
	return repoitem.GetOrCreate(ctx, "getOrCreate", s.find(ref), func(ctx context.Context) op.Result[jsonmodels.FirmwarePatch] {
		return s.CreatePatch(ctx, opt)
	})
}

// Upsert updates the firmware patch which ref names with opt and creates it
// when there is none (see GetOrCreate for the ref).
//
// A patch which has the values of opt already is not written
// ([op.StatusSkipped]), and a dependency or url which is not given stays. A File
// in opt is uploaded as a new binary each time, also
// for identical bytes, and the new url is stored; a URL in opt wins over a
// File, which is then not uploaded.
//
// After the write succeeded, the previous binary of the patch is deleted when
// the tenant hosts it and its url differs from the new one (File path, File
// reader or URL alike). When the upload or the write fails, it is kept. The
// result has Meta["found"] set.
//
// The uploaded binary is linked as a child addition; a failed link fails the
// call, after the write and the removal of the old binary.
func (s *Service) Upsert(ctx context.Context, ref string, opt CreatePatchOptions) op.Result[jsonmodels.FirmwarePatch] {
	return repoitem.Upsert(ctx, "upsert", s.find(ref), s.updater(opt), func(ctx context.Context) op.Result[jsonmodels.FirmwarePatch] {
		return s.CreatePatch(ctx, opt)
	})
}

// updater updates an existing firmware patch to the desired state of opt.
func (s *Service) updater(opt CreatePatchOptions) func(context.Context, op.Result[jsonmodels.FirmwarePatch]) op.Result[jsonmodels.FirmwarePatch] {
	return func(ctx context.Context, existing op.Result[jsonmodels.FirmwarePatch]) op.Result[jsonmodels.FirmwarePatch] {
		current, err := upsert.DecodeObject(existing.Data.Bytes())
		if err != nil {
			return op.Failed[jsonmodels.FirmwarePatch](err, false)
		}
		if opt.File.IsZero() {
			wanted, err := upsert.Values(opt.updateBody(current, opt.URL))
			if err != nil {
				return op.Failed[jsonmodels.FirmwarePatch](err, false)
			}
			if !upsert.Changes(wanted, current) {
				result := op.Skipped(existing.Data, "no changes detected")
				result.HTTPStatus = existing.HTTPStatus
				return result
			}
		}

		url, binaryID, err := repoitem.UploadBinary(ctx, s.binaries, opt.URL, opt.File)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.FirmwarePatch](err)
		}
		updateBody := opt.updateBody(current, url)

		updateResult := s.Update(ctx, existing.Data.ID(), UpdateOptions{Body: updateBody})
		if updateResult.Err != nil {
			return updateResult
		}
		link := repoitem.LinkBinary(ctx, s.managedObjects, existing.Data.ID(), binaryID)

		// The update succeeded: delete the old binary of a replaced url. A file
		// (path or reader) or a url replaces it; an unchanged url keeps it.
		if !opt.File.IsZero() || opt.URL != "" {
			repoitem.DeleteReplacedBinary(ctx, s.binaries, s.svc.Log(), existing.Data.URL(), url)
		}
		return repoitem.WithLink(updateResult, link)
	}
}

func (s *Service) createB(firmwareID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam("id", firmwareID).
		SetBody(body).
		SetContentType(types.MimeTypeManagedObject).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL("/inventory/managedObjects/{id}/childAdditions")
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func (s *Service) getB(ID string, opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam("id", ID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL("/inventory/managedObjects/{id}")
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func (s *Service) updateB(ID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam("id", ID).
		SetBody(body).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL("/inventory/managedObjects/{id}")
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
		SetURL("/inventory/managedObjects/{id}")
	return httpcore.NewTryRequest(s.svc.Client, req, "")
}

func init() { servicefactory.Register(newService) }

// updateBody returns the body of the update of the current patch. An update
// replaces a whole fragment, so the values which are not given are sent too.
func (opt CreatePatchOptions) updateBody(current map[string]any, url string) map[string]any {
	fragment := func(name string) map[string]any {
		values, _ := current[name].(map[string]any)
		out := map[string]any{}
		maps.Copy(out, values)
		return out
	}
	firmware := fragment("c8y_Firmware")
	firmware["version"] = opt.Version
	if url != "" {
		firmware["url"] = url
	}
	body := map[string]any{"c8y_Firmware": firmware}
	if opt.Dependency != nil || opt.DependencyVersion != "" {
		patch := fragment("c8y_Patch")
		patch["dependency"] = opt.Dependency
		if opt.Dependency == nil {
			patch["dependency"] = opt.DependencyVersion
		}
		body["c8y_Patch"] = patch
	}
	return body
}
