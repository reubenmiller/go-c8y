package firmwareversions

import (
	"context"
	"fmt"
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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

const resultProperty = "managedObjects"

// resourceVersion is the resource name of a not found error of a lookup.
const resourceVersion = "firmware version"

// FragmentFirmware is the name of the fragment (c8y_Firmware) which holds the
// name, version and URL of a firmware version.
const FragmentFirmware = "c8y_Firmware"

// FragmentFirmwareBinary is the type (c8y_FirmwareBinary) of the managed objects
// which are firmware versions. The service lists, creates and finds only managed
// objects of this type.
const FragmentFirmwareBinary = "c8y_FirmwareBinary"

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

// Service api to interact with firmware versions
type Service struct {
	svc            httpcore.Service
	firmware       *firmwareitems.Service
	managedObjects *managedobjects.Service
	binaries       *binaries.Service
	resolver       *resolver
}

// CreateOptions are the options of [Service.Create]. The firmware is the
// positional parameter of Create.
type CreateOptions struct {
	Version string
	URL     string
	File    UploadFileOptions

	// Annotations are bookkeeping fragments written into the version body
	// (e.g. sync timestamps, provenance metadata)
	Annotations []model.Fragment
}

// Create a firmware version under a firmware item
// firmwareID can be a direct ID or use string-based resolver patterns (e.g., "name:MyFirmware")
// Assumes the firmware item exists (does not create it)
//
// An uploaded File is linked to the new version as a child addition. When that
// fails, the result has the error and the data of the created version.
func (s *Service) Create(ctx context.Context, firmwareID string, opt CreateOptions) op.Result[jsonmodels.FirmwareVersion] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.FirmwareVersion]{}, func(execCtx context.Context) op.Result[jsonmodels.FirmwareVersion] {
		// Resolve firmware ID if needed
		resolvedID, err := s.firmware.ResolveID(execCtx, firmwareID, nil)
		if err != nil {
			return op.Failed[jsonmodels.FirmwareVersion](
				fmt.Errorf("failed to resolve firmware ID: %w", err),
				false,
			)
		}

		// Upload binary if needed
		url, binaryID, err := s.uploadBinaryIfNeeded(execCtx, opt.URL, opt.File)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.FirmwareVersion](err)
		}

		// Build version body. url and c8y_Global are always written (url empty when
		// neither --url nor --file was given, c8y_Global as the platform marker),
		// matching the v1 New-FirmwareVersion body.
		versionBody := map[string]any{
			"type": "c8y_FirmwareBinary",
			"c8y_Firmware": map[string]any{
				"version": opt.Version,
				"url":     url,
			},
			"c8y_Global": map[string]any{},
		}
		for _, fr := range opt.Annotations {
			if fr != nil {
				versionBody[fr.FragmentKey()] = fr
			}
		}

		res := httpcore.Execute(execCtx, s.createB(resolvedID, versionBody), jsonmodels.NewFirmwareVersion)
		if res.Err != nil {
			return res
		}
		return repoitem.WithLink(res, repoitem.LinkBinary(execCtx, s.managedObjects, res.Data.ID(), binaryID))
	}), "operation", "create"))
}

// ResolveID resolves a firmware version identifier to an ID using the resolver
// This is a convenience method that wraps the Resolver.ResolveID
// Supported formats:
//   - "12345" - direct ID
//   - "version:1.0.0:firmware:12345" - lookup by version and firmware ID
//   - "version:1.0.0:name:MyFirmware" - lookup by version and firmware name
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolver.ResolveID(ctx, ref, meta)
}

// ListOptions filter firmware versions. Patches are always left out: the
// query holds not(has(c8y_Patch)); read patches with the firmwarepatches
// package.
type ListOptions struct {
	// FirmwareID is the id or the name of the firmware item.
	FirmwareID string `url:"-"`
	// Version limits the list to the versions with this number.
	Version string `url:"-"`
	// Query is added to the filter as it is, joined with "and" and without
	// parentheses, so a Query with "or" must be wrapped in parentheses, or its
	// "or" also matches patches and other types. It does not remove the patch
	// term.
	Query string `url:"-"`

	// GetOptions controls the managed-object detail returned (withParents,
	// withChildren, ...). withParents is needed to populate the parent firmware
	// references read by FirmwareID()/FirmwareName().
	managedobjects.GetOptions

	// Pagination options
	pagination.PaginationOptions
}

// List firmware versions of a firmware item. Patches (managed objects with
// c8y_Patch) are left out; read them with the firmwarepatches package. The
// request holds the type term, then not(has(c8y_Patch)), then Version, Query
// and bygroupid(FirmwareID).
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.FirmwareVersion] {
	// Resolve firmware name to ID if needed. A plain numeric id is used directly:
	// this avoids a redundant GET and, under --dry, keeps the bygroupid filter
	// correct (the GET would otherwise be intercepted and return an empty id).
	if !source.IsID(opt.FirmwareID) {
		firmwareResult := s.firmware.Get(ctx, opt.FirmwareID, firmwareitems.GetOptions{})
		if firmwareResult.Err != nil {
			return httpcore.FailedBefore[jsonmodels.FirmwareVersion](
				fmt.Errorf("failed to resolve firmware name: %w", firmwareResult.Err),
			)
		}
		opt.FirmwareID = firmwareResult.Data.ID()
	}

	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewFirmwareVersion)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	listOpts := managedobjects.ListOptions{
		Query: model.NewInventoryQuery().
			AddFilterEqStr("type", "c8y_FirmwareBinary").
			AddFilterPart("not(has(c8y_Patch))").
			AddFilterEqStr("c8y_Firmware.version", opt.Version).
			AddFilterPart(opt.Query).
			ByGroupID(opt.FirmwareID).
			AddOrderBy("c8y_Firmware.version").
			AddOrderBy("creationTime").
			Build(),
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

// ListAll returns an iterator for all firmware versions of the options. It
// leaves out patches, as [Service.List] does.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.FirmwareVersion] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.FirmwareVersion] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewFirmwareVersion,
	)
}

// GetOptions are the managed object get options (withParents, withChildren,
// withChildrenCount, skipChildrenNames, withLatestValues and withGroups).
type GetOptions = managedobjects.GetOptions

// DeleteOptions options to delete a firmware version
type DeleteOptions struct {
	// ForceCascade deletes the whole hierarchy without checking the type of the managed object.
	// Nil sends forceCascade=false.
	ForceCascade *bool `url:"forceCascade,omitempty"`
}

// resolver handles firmware version resolution from various identifier formats
type resolver struct {
	service *Service
}

// ByID constructs a direct ID reference
func ByID(id string) string {
	return id
}

// The By* functions of a version write a ":" of a value as "%3A" and a "%"
// as "%25", so each value is taken literally. Build a reference with them.

// ByVersion constructs a version-based reference using firmware ID
// Example: ByVersion("1.0.0", "12345") -> "version:1.0.0:firmware:12345"
//
// The lookup leaves out patches: a patch with that number is not found, and a
// version and a patch with one number give the version. Use the firmwarepatches
// package to name a patch.
func ByVersion(version, firmwareID string) string {
	return "version:" + refpart.Escape(version) + ":firmware:" + refpart.Escape(firmwareID)
}

// ByVersionAndName constructs a version-based reference using firmware name
// Example: ByVersionAndName("1.0.0", "MyFirmware") -> "version:1.0.0:name:MyFirmware"
//
// Like [ByVersion], the lookup leaves out patches.
func ByVersionAndName(version, firmwareName string) string {
	return "version:" + refpart.Escape(version) + ":name:" + refpart.Escape(firmwareName)
}

// newResolver creates a new firmware version resolver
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

// ByVersion resolves a firmware version by version number and firmware ID
func (r *resolver) ByVersion(ctx context.Context, version, firmwareID string) (string, error) {
	return r.resolveByVersionAndFirmwareID(ctx, version, firmwareID)
}

// ByVersionAndName resolves a firmware version by version number and firmware name
func (r *resolver) ByVersionAndName(ctx context.Context, version, firmwareName string) (string, error) {
	return r.resolveByVersionAndFirmwareName(ctx, version, firmwareName)
}

// ResolveID resolves a firmware version identifier string to an ID
// Supported formats:
//   - "12345" - direct ID
//   - "version:1.0.0:firmware:12345" - lookup by version and firmware ID
//   - "version:1.0.0:name:MyFirmware" - lookup by version and firmware name
func (r *resolver) ResolveID(ctx context.Context, identifier string, meta map[string]any) (_ string, resolveErr error) {
	defer func() { resolveErr = core.WrapLookup(resourceVersion, identifier, resolveErr) }()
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

	parts := strings.Split(identifier, ":")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid identifier format: %s", identifier)
	}
	// the values of the By* functions are escaped
	for i := range parts {
		parts[i] = refpart.Unescape(parts[i])
	}

	resolverType := parts[0]

	switch resolverType {
	case "version":
		// Format: "version:1.0.0:firmware:12345" or "version:1.0.0:name:MyFirmware"
		if len(parts) < 4 {
			return "", fmt.Errorf("version resolver requires format 'version:VERSION:firmware:ID' or 'version:VERSION:name:NAME': %s", identifier)
		}
		version := parts[1]
		lookupType := parts[2]
		lookupValue := parts[3]
		// a part too many is a ":" which is not escaped: fail instead of
		// looking up a shortened name
		if len(parts) > 4 {
			return "", fmt.Errorf("too many parts in the version reference: %s", identifier)
		}

		meta["resolverType"] = "version"
		meta["version"] = version

		switch lookupType {
		case "firmware":
			// Direct firmware ID
			meta["firmwareID"] = lookupValue
			return r.resolveByVersionAndFirmwareID(ctx, version, lookupValue)

		case "name":
			// Firmware name
			meta["firmwareName"] = lookupValue
			return r.resolveByVersionAndFirmwareName(ctx, version, lookupValue)

		default:
			return "", fmt.Errorf("unsupported version lookup type: %s (must be 'firmware' or 'name')", lookupType)
		}

	default:
		return "", fmt.Errorf("unsupported resolver type: %s (must be 'version')", resolverType)
	}
}

// resolveByVersionAndFirmwareID resolves by version number and firmware ID
func (r *resolver) resolveByVersionAndFirmwareID(ctx context.Context, version, firmwareID string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("version cannot be empty")
	}
	if firmwareID == "" {
		return "", fmt.Errorf("firmwareID cannot be empty")
	}

	listResult := r.service.List(ctx, ListOptions{
		FirmwareID: firmwareID,
		Version:    version,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: namelookup.PageSize(ctx, r.service.svc.NameLookup),
		},
	})

	if listResult.Err != nil {
		return "", fmt.Errorf("failed to lookup version: %w", listResult.Err)
	}

	// Check if any items were found
	if id, err := namelookup.First(ctx, r.service.svc.NameLookup, resourceVersion, version, listResult.Data.Iter()); err != nil || id != "" {
		return id, err
	}

	return "", core.NewNameNotFoundError(resourceVersion, version, "version not found: firmware=%s, version=%s", firmwareID, version)
}

// resolveByVersionAndFirmwareName resolves by version number and firmware name
func (r *resolver) resolveByVersionAndFirmwareName(ctx context.Context, version, firmwareName string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("version cannot be empty")
	}
	if firmwareName == "" {
		return "", fmt.Errorf("firmware name cannot be empty")
	}

	// First resolve firmware name to ID
	identifier := "name:" + firmwareName

	firmwareResult := r.service.firmware.Get(ctx, identifier, firmwareitems.GetOptions{})
	if firmwareResult.Err != nil {
		return "", fmt.Errorf("failed to resolve firmware name: %w", firmwareResult.Err)
	}

	firmwareID := firmwareResult.Data.ID()
	return r.resolveByVersionAndFirmwareID(ctx, version, firmwareID)
}

// Get retrieves a firmware version
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "version:1.0.0:firmware:12345" - lookup by version and firmware ID
//   - "version:1.0.0:name:MyFirmware" - lookup by version and firmware name
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.FirmwareVersion] {
	// Resolve ID (supports "version:1.0.0:firmware:12345", "version:1.0.0:name:MyFirmware", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.FirmwareVersion](err)
	}
	meta["id"] = id

	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewFirmwareVersion, meta)
}

// UpdateOptions are the options to update a firmware version (see
// managedobjects.UpdateOptions): the update sends Body with the typed fields
// applied over it.
type UpdateOptions = managedobjects.UpdateOptions

// Update a firmware version
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "version:1.0.0:firmware:12345" - lookup by version and firmware ID
//   - "version:1.0.0:name:MyFirmware" - lookup by version and firmware name
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.FirmwareVersion] {
	return repoitem.Update(ctx, s.resolver.ResolveID, ref, opt, s.updateB, jsonmodels.NewFirmwareVersion)
}

// Delete a firmware version. With ForceCascade the uploaded binary, which is a
// child addition of it, is removed too. Without ForceCascade the binary stays;
// client.Binaries.Delete removes it (the id ends the url).
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "version:1.0.0:firmware:12345" - lookup by version and firmware ID
//   - "version:1.0.0:name:MyFirmware" - lookup by version and firmware name
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "version:1.0.0:firmware:12345", "version:1.0.0:name:MyFirmware", etc.)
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

// UploadFileOptions is the file of a firmware version: a path or a reader.
type UploadFileOptions = core.UploadFileOptions

// CreateVersionOptions are the options of CreateVersion. FirmwareName or FirmwareID
// names the firmware, which is created when it is missing. Annotations are saved with
// the version but never trigger an update on their own.
type CreateVersionOptions struct {
	FirmwareName string
	FirmwareID   string

	Version string
	URL     string
	File    UploadFileOptions

	// Annotations are written together with the version body on create and on
	// every real update, but are excluded from the upsert change detection so
	// they never trigger an update by themselves (e.g. sync timestamps,
	// provenance metadata).
	Annotations []model.Fragment
}

// CreateVersion creates a firmware version, automatically handling firmware item lookup/creation and binary upload
func (s *Service) CreateVersion(ctx context.Context, opt CreateVersionOptions) op.Result[jsonmodels.FirmwareVersion] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.FirmwareVersion]{}, func(execCtx context.Context) op.Result[jsonmodels.FirmwareVersion] {
		// Step 1: Get or create firmware item
		var firmwareID string
		if opt.FirmwareID != "" {
			firmwareID = opt.FirmwareID
		} else if opt.FirmwareName != "" {
			firmwareResult := s.firmware.GetOrCreate(execCtx, firmwareitems.ByName(opt.FirmwareName), firmwareitems.CreateOptions{
				Name: opt.FirmwareName,
			})
			if firmwareResult.Err != nil {
				return httpcore.FailedBefore[jsonmodels.FirmwareVersion](
					fmt.Errorf("failed to get/create firmware item: %w", firmwareResult.Err),
				)
			}
			firmwareID = firmwareResult.Data.ID()
		} else {
			return op.Failed[jsonmodels.FirmwareVersion](
				fmt.Errorf("must specify FirmwareID or FirmwareName"),
				false,
			)
		}

		// Step 2: Create version (handles binary upload internally)
		createOpt := CreateOptions{
			Version:     opt.Version,
			URL:         opt.URL,
			File:        opt.File,
			Annotations: opt.Annotations,
		}
		return s.Create(execCtx, firmwareID, createOpt)
	}), "operation", "createVersion"))
}

// find returns the lookup of the firmware version a reference names.
func (s *Service) find(ref string) repoitem.Find[jsonmodels.FirmwareVersion] {
	return repoitem.FindByRef(s.resolver.ResolveID, ref, func(ctx context.Context, id string) op.Result[jsonmodels.FirmwareVersion] {
		return s.Get(ctx, id, GetOptions{})
	})
}

// GetOrCreate returns the firmware version which ref names and creates it from
// opt when there is none. The ref is an id or a resolver form: ByVersion(version, id)
// or ByVersionAndName(version, name). opt is what CreateVersion would send
// (it names the firmware item, the version and the binary). The lookup leaves
// out patches, so a ref with the number of a patch creates a version with that
// number and leaves the patch.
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
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateVersionOptions) op.Result[jsonmodels.FirmwareVersion] {
	return repoitem.GetOrCreate(ctx, "getOrCreate", s.find(ref), func(ctx context.Context) op.Result[jsonmodels.FirmwareVersion] {
		return s.CreateVersion(ctx, opt)
	})
}

// DeleteAndCreateOptions are the options of [Service.DeleteAndCreate]: the
// version to create, the same as [CreateVersionOptions].
type DeleteAndCreateOptions CreateVersionOptions

// DeleteAndCreate deletes the version versionID (a missing version is not an
// error) and creates a new version from opt, as [Service.CreateVersion] does.
func (s *Service) DeleteAndCreate(ctx context.Context, versionID string, opt DeleteAndCreateOptions) op.Result[jsonmodels.FirmwareVersion] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.FirmwareVersion]{}, func(execCtx context.Context) op.Result[jsonmodels.FirmwareVersion] {
		// Step 1: Delete any existing version (if it exists)
		deleteResult := s.Delete(execCtx, versionID, DeleteOptions{}).IgnoreNotFound()
		if deleteResult.Err != nil {
			return httpcore.FailedBefore[jsonmodels.FirmwareVersion](
				fmt.Errorf("failed to delete existing version: %w", deleteResult.Err),
			)
		}

		// Step 2: Create new version
		return s.CreateVersion(execCtx, CreateVersionOptions(opt))
	}), "operation", "deleteAndCreate"))
}

// Upsert updates the firmware version which ref names with opt and creates it
// when there is none (see GetOrCreate for the ref).
//
// With a File and no URL, the file is uploaded as a new binary on every call
// and its url is written, also when its bytes are the same as before (a URL
// wins over a File, which is then not uploaded). With no File, the update is
// skipped when the version and the url already match; annotations alone never
// cause an update.
//
// The update succeeds first. Then the old binary is deleted, if the tenant hosts
// it and the url changed, whether the new content came as a File path, a File
// reader or a URL. A failed upload or update keeps the old binary. The result
// has Meta["found"] set.
//
// The uploaded binary is linked as a child addition; a failed link fails the
// call, after the write and the removal of the old binary.
func (s *Service) Upsert(ctx context.Context, ref string, opt CreateVersionOptions) op.Result[jsonmodels.FirmwareVersion] {
	return repoitem.Upsert(ctx, "upsert", s.find(ref), s.updater(opt), func(ctx context.Context) op.Result[jsonmodels.FirmwareVersion] {
		return s.CreateVersion(ctx, opt)
	})
}

// updater updates an existing firmware version to the desired state of opt.
func (s *Service) updater(opt CreateVersionOptions) func(context.Context, op.Result[jsonmodels.FirmwareVersion]) op.Result[jsonmodels.FirmwareVersion] {
	return func(ctx context.Context, existing op.Result[jsonmodels.FirmwareVersion]) op.Result[jsonmodels.FirmwareVersion] {
		return repoitem.UpdateVersion(ctx, existing, repoitem.VersionUpdate[jsonmodels.FirmwareVersion]{
			Fragment:    "c8y_Firmware",
			Version:     opt.Version,
			URL:         opt.URL,
			File:        opt.File,
			Annotations: opt.Annotations,
			MO:          s.managedObjects,
			Upload: func(ctx context.Context) (string, string, error) {
				return s.uploadBinaryIfNeeded(ctx, opt.URL, opt.File)
			},
			Update: func(ctx context.Context, id string, body map[string]any) op.Result[jsonmodels.FirmwareVersion] {
				return s.Update(ctx, id, UpdateOptions{Body: body})
			},
			Binaries: s.binaries,
			Log:      s.svc.Log(),
		})
	}
}

// uploadBinaryIfNeeded uploads a binary file if needed, or returns the provided URL
// It returns the binary URL and, for an uploaded file, the id of the binary
// (empty in a dry run, as there is no binary then).
func (s *Service) uploadBinaryIfNeeded(ctx context.Context, binaryUrl string, opt UploadFileOptions) (string, string, error) {
	// If URL is already provided, use it
	if binaryUrl != "" {
		return binaryUrl, "", nil
	}

	// No URL and no file: nothing to upload (e.g. a blank/URL-less version). An
	// empty UploadFileOptions would otherwise be sent as a multipart upload of an
	// empty file, which panics the HTTP client under --dry and creates a bogus
	// binary against a real tenant.
	if opt.IsZero() {
		return "", "", nil
	}

	// Upload the file
	binaryResult := s.binaries.Create(ctx, binaries.CreateOptions(opt))
	if binaryResult.Err != nil {
		return "", "", fmt.Errorf("failed to upload binary: %w", binaryResult.Err)
	}

	id := binaryResult.Data.ID()
	if ctxhelpers.IsDryRun(ctx) {
		id = ""
	}
	return binaryResult.Data.Self(), id, nil
}

// Builder methods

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
