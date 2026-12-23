package softwareversions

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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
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
const resourceVersion = "software version"

// FragmentSoftware is the name of the fragment (c8y_Software) which holds the
// name, version and URL of a software version.
const FragmentSoftware = "c8y_Software"

// FragmentSoftwareBinary is the type (c8y_SoftwareBinary) of the managed objects
// which are software versions. The service lists, creates and finds only managed
// objects of this type.
const FragmentSoftwareBinary = "c8y_SoftwareBinary"

func newService(s *httpcore.Service) *Service {
	service := &Service{
		svc:            *s,
		software:       servicefactory.New[*softwareitems.Service](s),
		managedObjects: servicefactory.New[*managedobjects.Service](s),
		binaries:       servicefactory.New[*binaries.Service](s),
	}
	service.resolver = newResolver(service)
	return service
}

// Service api to interact with software versions
type Service struct {
	svc            httpcore.Service
	software       *softwareitems.Service
	managedObjects *managedobjects.Service
	binaries       *binaries.Service
	resolver       *resolver
}

// CreateOptions are the options of [Service.Create]. The software item is the
// positional parameter of Create.
type CreateOptions struct {
	Version string
	URL     string
	File    UploadFileOptions

	// Annotations are bookkeeping fragments written into the version body
	// (e.g. sync timestamps, provenance metadata)
	Annotations []model.Fragment
}

// Create a software version under a software item
// softwareID can be a direct ID or use string-based resolver patterns (e.g., "name:MySoftware")
// Assumes the software item exists (does not create it)
//
// An uploaded File is linked to the new version as a child addition. When that
// fails, the result has the error and the data of the created version.
func (s *Service) Create(ctx context.Context, softwareID string, opt CreateOptions) op.Result[jsonmodels.SoftwareVersion] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.SoftwareVersion]{}, func(execCtx context.Context) op.Result[jsonmodels.SoftwareVersion] {
		// Resolve software ID if needed
		resolvedID, err := s.software.ResolveID(execCtx, softwareID, nil)
		if err != nil {
			return op.Failed[jsonmodels.SoftwareVersion](
				fmt.Errorf("failed to resolve software ID: %w", err),
				false,
			)
		}

		// Upload binary if needed
		url, binaryID, err := s.uploadBinaryIfNeeded(execCtx, opt.URL, opt.File)
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.SoftwareVersion](err)
		}

		// Build version body. url and c8y_Global are always written (url empty when
		// neither --url nor --file was given, c8y_Global as the platform marker),
		// matching the v1 New-SoftwareVersion body.
		versionBody := map[string]any{
			"type": "c8y_SoftwareBinary",
			"c8y_Software": map[string]any{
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

		res := httpcore.Execute(execCtx, s.createB(resolvedID, versionBody), jsonmodels.NewSoftwareVersion)
		if res.Err != nil {
			return res
		}
		return repoitem.WithLink(res, repoitem.LinkBinary(execCtx, s.managedObjects, res.Data.ID(), binaryID))
	}), "operation", "create"))
}

// ResolveID resolves a software version identifier to an ID using the resolver
// This is a convenience method that wraps the Resolver.ResolveID
// Supported formats:
//   - "12345" - direct ID
//   - "version:1.0.0:software:12345" - lookup by version and software ID
//   - "version:1.0.0:name:MySoftware" - lookup by version and software name
//   - "version:1.0.0:name:MySoftware:application" - lookup by version, software name and type
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolver.ResolveID(ctx, ref, meta)
}

// ListOptions filter software versions. Patches (managed objects with
// c8y_Patch) are always left out: the query holds not(has(c8y_Patch)).
type ListOptions struct {
	// SoftwareID is the id or the name of the software item. Empty lists the
	// versions of all software.
	SoftwareID string `url:"-"`
	// Version limits the list to the versions with this number.
	Version string `url:"-"`
	// Query is added to the filter as it is, joined with "and" and without
	// parentheses, so a Query with "or" must be wrapped in parentheses, or its
	// "or" also matches patches and other types. It does not remove the patch
	// term.
	Query string `url:"-"`

	// GetOptions controls the managed-object detail returned (withParents,
	// withChildren, ...). withParents is needed to populate the parent software
	// references read by SoftwareName()/SoftwareType().
	managedobjects.GetOptions

	// Pagination options
	pagination.PaginationOptions
}

// List software versions of a software item. Objects with c8y_Patch are left
// out. The request holds the type term, then not(has(c8y_Patch)), then Version,
// Query and bygroupid(SoftwareID).
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.SoftwareVersion] {
	// Resolve a software name to its ID. A plain numeric id is used directly,
	// and an empty software means "all versions" (no bygroupid scoping): both
	// skip the redundant GET and, under --dry, keep the bygroupid filter correct
	// (the GET would otherwise be intercepted and return an empty id).
	if opt.SoftwareID != "" && !source.IsID(opt.SoftwareID) {
		softwareResult := s.software.Get(ctx, opt.SoftwareID, softwareitems.GetOptions{})
		if softwareResult.Err != nil {
			return httpcore.FailedBefore[jsonmodels.SoftwareVersion](
				fmt.Errorf("failed to resolve software name: %w", softwareResult.Err),
			)
		}
		opt.SoftwareID = softwareResult.Data.ID()
	}

	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewSoftwareVersion)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	listOpts := managedobjects.ListOptions{
		Query: model.NewInventoryQuery().
			AddFilterEqStr("type", "c8y_SoftwareBinary").
			AddFilterPart("not(has(c8y_Patch))").
			AddFilterEqStr("c8y_Software.version", opt.Version).
			AddFilterPart(opt.Query).
			ByGroupID(opt.SoftwareID).
			AddOrderBy("c8y_Software.version").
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

// ListAll returns an iterator for all software versions of the options. It
// leaves out patches, as [Service.List] does.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.SoftwareVersion] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.SoftwareVersion] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewSoftwareVersion,
	)
}

// GetOptions are the managed object get options (withParents, withChildren,
// withChildrenCount, skipChildrenNames, withLatestValues and withGroups).
type GetOptions = managedobjects.GetOptions

// DeleteOptions options to delete a software version
type DeleteOptions struct {
	// ForceCascade deletes the whole hierarchy without checking the type of the managed object.
	// Nil sends forceCascade=false.
	ForceCascade *bool `url:"forceCascade,omitempty"`
}

// resolver handles software version resolution from various identifier formats
type resolver struct {
	service *Service
}

// ByID constructs a direct ID reference
func ByID(id string) string {
	return id
}

// The By* functions of a version write a ":" of a value as "%3A" and a "%"
// as "%25", so each value is taken literally. Build a reference with them.

// ByVersion constructs a version-based reference using software ID. The lookup
// leaves out objects with c8y_Patch.
// Example: ByVersion("1.0.0", "12345") -> "version:1.0.0:software:12345"
func ByVersion(version, softwareID string) string {
	return "version:" + refpart.Escape(version) + ":software:" + refpart.Escape(softwareID)
}

// ByVersionAndName constructs a version-based reference using software name with optional type.
// The lookup leaves out objects with c8y_Patch.
// Examples:
//   - ByVersionAndName("1.0.0", "MySoftware") -> "version:1.0.0:name:MySoftware"
//   - ByVersionAndName("1.0.0", "MySoftware", "application") -> "version:1.0.0:name:MySoftware:application"
func ByVersionAndName(version, softwareName string, softwareType ...string) string {
	if len(softwareType) > 0 && softwareType[0] != "" {
		return "version:" + refpart.Escape(version) + ":name:" + refpart.Escape(softwareName) + ":" + refpart.Escape(softwareType[0])
	}
	return "version:" + refpart.Escape(version) + ":name:" + refpart.Escape(softwareName)
}

// newResolver creates a new software version resolver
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

// ByVersion resolves a software version by version number and software ID
func (r *resolver) ByVersion(ctx context.Context, version, softwareID string) (string, error) {
	return r.resolveByVersionAndSoftwareID(ctx, version, softwareID)
}

// ByVersionAndName resolves a software version by version number and software name (optionally with type)
func (r *resolver) ByVersionAndName(ctx context.Context, version, softwareName, softwareType string) (string, error) {
	return r.resolveByVersionAndSoftwareName(ctx, version, softwareName, softwareType)
}

// ResolveID resolves a software version identifier string to an ID
// Supported formats:
//   - "12345" - direct ID
//   - "version:1.0.0:software:12345" - lookup by version and software ID
//   - "version:1.0.0:name:MySoftware" - lookup by version and software name
//   - "version:1.0.0:name:MySoftware:application" - lookup by version, software name and type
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
		// Format: "version:1.0.0:software:12345" or "version:1.0.0:name:MySoftware" or "version:1.0.0:name:MySoftware:application"
		if len(parts) < 4 {
			return "", fmt.Errorf("version resolver requires format 'version:VERSION:software:ID' or 'version:VERSION:name:NAME[:TYPE]': %s", identifier)
		}
		version := parts[1]
		lookupType := parts[2]
		lookupValue := parts[3]
		// a part too many is a ":" which is not escaped: fail instead of
		// looking up a shortened name
		if len(parts) > 5 || (len(parts) == 5 && lookupType != "name") {
			return "", fmt.Errorf("too many parts in the version reference: %s", identifier)
		}

		meta["resolverType"] = "version"
		meta["version"] = version

		switch lookupType {
		case "software":
			// Direct software ID
			meta["softwareID"] = lookupValue
			return r.resolveByVersionAndSoftwareID(ctx, version, lookupValue)

		case "name":
			// Software name (optionally with type)
			// Check if there's a 5th part for software type
			softwareType := ""
			if len(parts) == 5 {
				softwareType = parts[4]
			}
			meta["softwareName"] = lookupValue
			if softwareType != "" {
				meta["softwareType"] = softwareType
			}
			return r.resolveByVersionAndSoftwareName(ctx, version, lookupValue, softwareType)

		default:
			return "", fmt.Errorf("unsupported version lookup type: %s (must be 'software' or 'name')", lookupType)
		}

	default:
		return "", fmt.Errorf("unsupported resolver type: %s (must be 'version')", resolverType)
	}
}

// resolveByVersionAndSoftwareID resolves by version number and software ID
func (r *resolver) resolveByVersionAndSoftwareID(ctx context.Context, version, softwareID string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("version cannot be empty")
	}
	if softwareID == "" {
		return "", fmt.Errorf("softwareID cannot be empty")
	}

	listResult := r.service.List(ctx, ListOptions{
		SoftwareID: softwareID,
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

	return "", core.NewNameNotFoundError(resourceVersion, version, "version not found: software=%s, version=%s", softwareID, version)
}

// resolveByVersionAndSoftwareName resolves by version number and software name (optionally with type)
func (r *resolver) resolveByVersionAndSoftwareName(ctx context.Context, version, softwareName, softwareType string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("version cannot be empty")
	}
	if softwareName == "" {
		return "", fmt.Errorf("software name cannot be empty")
	}

	// First resolve software name to ID
	identifier := softwareitems.ByName(softwareName, softwareType)

	softwareResult := r.service.software.Get(ctx, identifier, softwareitems.GetOptions{})
	if softwareResult.Err != nil {
		return "", fmt.Errorf("failed to resolve software name: %w", softwareResult.Err)
	}

	softwareID := softwareResult.Data.ID()
	return r.resolveByVersionAndSoftwareID(ctx, version, softwareID)
}

// Get retrieves a software version
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "version:1.0.0:software:12345" - lookup by version and software ID
//   - "version:1.0.0:name:MySoftware" - lookup by version and software name
//   - "version:1.0.0:name:MySoftware:application" - lookup by version, software name and type
func (s *Service) Get(ctx context.Context, ref string, opt GetOptions) op.Result[jsonmodels.SoftwareVersion] {
	// Resolve ID (supports "version:1.0.0:software:12345", "version:1.0.0:name:MySoftware", etc.)
	// If deferred execution is enabled, we still need to resolve the ID first
	// But do it in a normal context so the resolution actually completes
	resolutionCtx := ctxhelpers.ResolutionContext(ctx)

	meta := make(map[string]any)
	meta["identifier"] = ref
	id, err := s.resolver.ResolveID(resolutionCtx, ref, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.SoftwareVersion](err)
	}
	meta["id"] = id

	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewSoftwareVersion, meta)
}

// UpdateOptions are the options to update a software version (see
// managedobjects.UpdateOptions): the update sends Body with the typed fields
// applied over it.
type UpdateOptions = managedobjects.UpdateOptions

// Update a software version
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "version:1.0.0:software:12345" - lookup by version and software ID
//   - "version:1.0.0:name:MySoftware" - lookup by version and software name
//   - "version:1.0.0:name:MySoftware:application" - lookup by version, software name and type
func (s *Service) Update(ctx context.Context, ref string, opt UpdateOptions) op.Result[jsonmodels.SoftwareVersion] {
	return repoitem.Update(ctx, s.resolver.ResolveID, ref, opt, s.updateB, jsonmodels.NewSoftwareVersion)
}

// Delete a software version. With ForceCascade the uploaded binary, which is a
// child addition of it, is removed too. Without ForceCascade the binary stays;
// client.Binaries.Delete removes it (the id ends the url).
// ID supports both direct IDs and string-based resolver patterns:
//   - "12345" - direct ID
//   - "version:1.0.0:software:12345" - lookup by version and software ID
//   - "version:1.0.0:name:MySoftware" - lookup by version and software name
//   - "version:1.0.0:name:MySoftware:application" - lookup by version, software name and type
func (s *Service) Delete(ctx context.Context, ref string, opt DeleteOptions) op.Result[core.NoContent] {
	// Resolve ID (supports "version:1.0.0:software:12345", "version:1.0.0:name:MySoftware", etc.)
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

// UploadFileOptions is the file of a software version: a path or a reader.
type UploadFileOptions = core.UploadFileOptions

// CreateVersionOptions are the options of CreateVersion: the software to add the
// version to (found by name and type, or by id; created when missing), the version,
// a URL or a file for the binary, and annotations that do not cause an update.
type CreateVersionOptions struct {
	SoftwareName string
	SoftwareType string
	SoftwareID   string

	Version string
	URL     string
	File    UploadFileOptions

	// Annotations are written together with the version body on create and on
	// every real update, but are excluded from the upsert change detection so
	// they never trigger an update by themselves (e.g. sync timestamps,
	// provenance metadata).
	Annotations []model.Fragment
}

// CreateVersion creates a software version, automatically handling software item lookup/creation and binary upload
func (s *Service) CreateVersion(ctx context.Context, opt CreateVersionOptions) op.Result[jsonmodels.SoftwareVersion] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.SoftwareVersion]{}, func(execCtx context.Context) op.Result[jsonmodels.SoftwareVersion] {
		// Step 1: Get or create software item
		var softwareID string
		if opt.SoftwareID != "" {
			softwareID = opt.SoftwareID
		} else if opt.SoftwareName != "" {
			softwareResult := s.software.GetOrCreate(execCtx, softwareitems.ByName(opt.SoftwareName, opt.SoftwareType), softwareitems.CreateOptions{Body: map[string]any{
				"name":         opt.SoftwareName,
				"type":         "c8y_Software",
				"softwareType": opt.SoftwareType,
			}})
			if softwareResult.Err != nil {
				return httpcore.FailedBefore[jsonmodels.SoftwareVersion](
					fmt.Errorf("failed to get/create software item: %w", softwareResult.Err),
				)
			}
			softwareID = softwareResult.Data.ID()
		} else {
			return op.Failed[jsonmodels.SoftwareVersion](
				fmt.Errorf("must specify SoftwareID or SoftwareName"),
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
		return s.Create(execCtx, softwareID, createOpt)
	}), "operation", "createVersion"))
}

// find returns the lookup of the software version a reference names.
func (s *Service) find(ref string) repoitem.Find[jsonmodels.SoftwareVersion] {
	return repoitem.FindByRef(s.resolver.ResolveID, ref, func(ctx context.Context, id string) op.Result[jsonmodels.SoftwareVersion] {
		return s.Get(ctx, id, GetOptions{})
	})
}

// GetOrCreate returns the software version which ref names and creates it from
// opt when there is none. The ref is an id or a resolver form: ByVersion(version, id)
// or ByVersionAndName(version, name). opt is what CreateVersion would send
// (it names the software item, the version and the binary). The lookup leaves
// out objects with c8y_Patch, so a ref with the number of one creates a version
// and leaves that object.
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
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateVersionOptions) op.Result[jsonmodels.SoftwareVersion] {
	return repoitem.GetOrCreate(ctx, "getOrCreate", s.find(ref), func(ctx context.Context) op.Result[jsonmodels.SoftwareVersion] {
		return s.CreateVersion(ctx, opt)
	})
}

// DeleteAndCreateOptions are the options of [Service.DeleteAndCreate]: the
// version to create, the same as [CreateVersionOptions].
type DeleteAndCreateOptions CreateVersionOptions

// DeleteAndCreate deletes the version versionID (a missing version is not an
// error) and creates a new version from opt, as [Service.CreateVersion] does.
func (s *Service) DeleteAndCreate(ctx context.Context, versionID string, opt DeleteAndCreateOptions) op.Result[jsonmodels.SoftwareVersion] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.SoftwareVersion]{}, func(execCtx context.Context) op.Result[jsonmodels.SoftwareVersion] {
		// Step 1: Delete any existing version (if it exists)
		deleteResult := s.Delete(execCtx, versionID, DeleteOptions{}).IgnoreNotFound()
		if deleteResult.Err != nil {
			return httpcore.FailedBefore[jsonmodels.SoftwareVersion](
				fmt.Errorf("failed to delete existing version: %w", deleteResult.Err),
			)
		}

		// Step 2: Create new version
		return s.CreateVersion(execCtx, CreateVersionOptions(opt))
	}), "operation", "deleteAndCreate"))
}

// Upsert updates the software version which ref names with opt and creates it
// when there is none (see GetOrCreate for the ref).
//
// A software version that gets a File always receives a fresh upload and the
// url of that upload, even if the bytes did not change, unless opt also has a
// URL: the URL is then written and the File is not uploaded. A call without a
// File changes nothing when version and url match (annotations never count).
//
// Once the update has succeeded, the binary that the version pointed to before
// is removed, provided the tenant hosts it and the url is a different one. That
// holds for a File path, a File reader and a URL. If the upload or the update
// fails, that binary stays. The result has Meta["found"] set.
//
// The uploaded binary is linked as a child addition; a failed link fails the
// call, after the write and the removal of the old binary.
func (s *Service) Upsert(ctx context.Context, ref string, opt CreateVersionOptions) op.Result[jsonmodels.SoftwareVersion] {
	return repoitem.Upsert(ctx, "upsert", s.find(ref), s.updater(opt), func(ctx context.Context) op.Result[jsonmodels.SoftwareVersion] {
		return s.CreateVersion(ctx, opt)
	})
}

// updater updates an existing software version to the desired state of opt.
func (s *Service) updater(opt CreateVersionOptions) func(context.Context, op.Result[jsonmodels.SoftwareVersion]) op.Result[jsonmodels.SoftwareVersion] {
	return func(ctx context.Context, existing op.Result[jsonmodels.SoftwareVersion]) op.Result[jsonmodels.SoftwareVersion] {
		return repoitem.UpdateVersion(ctx, existing, repoitem.VersionUpdate[jsonmodels.SoftwareVersion]{
			Fragment:    "c8y_Software",
			Version:     opt.Version,
			URL:         opt.URL,
			File:        opt.File,
			Annotations: opt.Annotations,
			MO:          s.managedObjects,
			Upload: func(ctx context.Context) (string, string, error) {
				return s.uploadBinaryIfNeeded(ctx, opt.URL, opt.File)
			},
			Update: func(ctx context.Context, id string, body map[string]any) op.Result[jsonmodels.SoftwareVersion] {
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

func (s *Service) createB(softwareID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam("id", softwareID).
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
