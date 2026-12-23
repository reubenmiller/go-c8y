package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var (
	apiPlugins = "/application/applications"
	apiPlugin  = "/application/applications/{id}"
)

var paramID = "id"

const resultProperty = "applications"

// CumulocityUIManifestFile is the name of the manifest file (cumulocity.json) in
// the package of a UI plugin.
const CumulocityUIManifestFile = "cumulocity.json"

// ApplicationTagLatest is the tag of the newest version of a UI plugin.
const ApplicationTagLatest = "latest"

// Service manages UI plugins: web applications which extend the web applications
// of the platform.
type Service struct {
	svc httpcore.Service
	// Resolver lookup function (name -> id), scoped to UI plugins
	lookupByName func(ctx context.Context, name string) (string, map[string]any, error)
	resolvers    *source.Registry
}

func newService(s *httpcore.Service) *Service {
	service := &Service{
		svc: *s,
	}
	service.resolvers = service.newResolvers()

	service.lookupByName = service.findByName
	return service
}

// findByName looks a UI plugin up by its name or its context path, which is
// commonly used to reference a plugin. A UI plugin is a HOSTED application that
// has versions, so only these are searched.
//
// The plugins which the current tenant owns come first, then the ones which any
// tenant shares: a plugin of another tenant with the same name is never used in
// place of the own one. The match is exact, so a lookup never selects (and
// deletes) a plugin with a similar name.
func (s *Service) findByName(ctx context.Context, name string) (string, map[string]any, error) {
	owner := ""
	if s.svc.Tenant != nil {
		tenant, err := s.svc.Tenant(ctx)
		if err != nil {
			return "", nil, fmt.Errorf("failed to get the current tenant. %w", err)
		}
		owner = tenant
	}
	searches := []ListOptions{{Owner: owner}}
	if owner != "" {
		searches = append(searches, ListOptions{Availability: types.ApplicationAvailabilityShared})
	}
	for _, opts := range searches {
		opts.Type = []types.ApplicationType{types.ApplicationTypeHosted}
		opts.MaxItems = 2000
		plugin, found, err := pagination.FindFirst(s.ListAll(ctx, opts), func(p jsonmodels.UIPlugin) bool {
			return p.Name() == name || p.ContextPath() == name
		})
		if err != nil {
			return "", nil, err
		}
		if found {
			return plugin.ID(), map[string]any{
				"id":   plugin.ID(),
				"name": plugin.Name(),
				"type": plugin.Type(),
			}, nil
		}
	}
	return "", nil, core.NewNameNotFoundError("ui plugin", name, "ui plugin not found with name: %s", name)
}

// Plugin represents a UI plugin/extension
type Plugin struct {
	ID              string    `json:"id,omitempty"`
	Name            string    `json:"name,omitempty"`
	Key             string    `json:"key,omitempty"`
	Type            string    `json:"type,omitempty"`
	ContextPath     string    `json:"contextPath,omitempty"`
	Availability    string    `json:"availability,omitempty"`
	ActiveVersionID string    `json:"activeVersionId,omitempty"`
	Manifest        *Manifest `json:"manifest,omitempty"`
}

// Manifest is the manifest of a UI plugin: its package name, and whether it is a
// package.
type Manifest struct {
	Package   string `json:"package,omitempty"`
	IsPackage *bool  `json:"isPackage,omitempty"`
}

// WithIsPackage sets IsPackage and returns the manifest, so that calls can be
// chained.
func (m *Manifest) WithIsPackage(v bool) *Manifest {
	m.IsPackage = &v
	return m
}

// WithPackage sets Package and returns the manifest, so that calls can be
// chained.
func (m *Manifest) WithPackage(v string) *Manifest {
	m.Package = v
	return m
}

// ManifestFile represents the contents of cumulocity.json in a plugin zip
type ManifestFile struct {
	Name        string `json:"name,omitempty"`
	Key         string `json:"key,omitempty"`
	ContextPath string `json:"contextPath,omitempty"`
	Package     string `json:"package,omitempty"`
	IsPackage   bool   `json:"isPackage,omitempty"`
	Version     string `json:"version,omitempty"`

	Author                  string              `json:"author"`
	Description             string              `json:"description,omitempty"`
	License                 string              `json:"license"`
	Remotes                 map[string][]string `json:"remotes"`
	RequiredPlatformVersion string              `json:"requiredPlatformVersion"`
}

// ListOptions are the filters of List (name, owner, availability, subscriber,
// tenant, type, user and whether it has versions), and the pagination.
type ListOptions struct {
	Name         string                        `url:"name,omitempty"`
	Owner        string                        `url:"owner,omitempty"`
	Availability types.ApplicationAvailability `url:"availability,omitempty"`
	ProvidedFor  string                        `url:"providedFor,omitempty"`
	Subscriber   string                        `url:"subscriber,omitempty"`
	Tenant       string                        `url:"tenant,omitempty"`
	Type         []types.ApplicationType       `url:"type,comma,omitempty"`
	User         string                        `url:"user,omitempty"`
	HasVersions  bool                          `url:"hasVersions,omitempty"`
	pagination.PaginationOptions
}

// CreateOptions are the options to create a UI plugin.
type CreateOptions struct {
	// Body is the request body, sent as it is: a *Plugin (see [NewPlugin]) or
	// any raw JSON-serializable value (a map or a json.RawMessage).
	Body any
}

// Version is a version of a UI plugin and the tags which point to it.
type Version struct {
	Version string   `json:"version,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

// NewPlugin creates a new UI plugin with default settings
func NewPlugin(name string) *Plugin {
	isPackage := true
	return &Plugin{
		Name:        name,
		Key:         name + "-key",
		ContextPath: name,
		Type:        string(types.ApplicationTypeHosted),
		Manifest: &Manifest{
			Package:   "plugin",
			IsPackage: &isPackage,
		},
	}
}

// GetManifestContents reads the cumulocity.json manifest from a zip file
func GetManifestContents(zipFilename string, contents any) error {
	reader, err := zip.OpenReader(zipFilename)
	if err != nil {
		return err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if strings.EqualFold(file.Name, CumulocityUIManifestFile) {
			rc, err := file.Open()
			if err != nil {
				return err
			}
			defer rc.Close()

			buf := new(bytes.Buffer)
			if _, err := buf.ReadFrom(rc); err != nil {
				return err
			}

			if err := json.Unmarshal(buf.Bytes(), &contents); err != nil {
				return err
			}
			return nil
		}
	}
	return fmt.Errorf("manifest file %s not found in zip", CumulocityUIManifestFile)
}

// NewPluginFromFile creates a Plugin from a zip file by reading its manifest
func (s *Service) NewPluginFromFile(filename string) (*Plugin, error) {
	manifestFile := &ManifestFile{}
	if err := GetManifestContents(filename, manifestFile); err != nil {
		return nil, err
	}

	plugin := &Plugin{
		Name:        manifestFile.Name,
		Key:         manifestFile.Key,
		Type:        string(types.ApplicationTypeHosted),
		ContextPath: manifestFile.ContextPath,
		Manifest:    &Manifest{},
	}
	plugin.Manifest.WithIsPackage(manifestFile.IsPackage)
	plugin.Manifest.WithPackage(manifestFile.Package)

	return plugin, nil
}

// HasTag checks if a tag exists in a list of tags
func HasTag(tags []string, tag string) bool {
	for _, v := range tags {
		if strings.EqualFold(v, tag) {
			return true
		}
	}
	return false
}

// List returns UI plugins with version support
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.UIPlugin] {
	opt.HasVersions = true
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewUIPlugin)
}

// ListAll returns an iterator over every UI plugin matching opts, with version support.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.UIPlugin] {
	opt.HasVersions = true
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.UIPlugin] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewUIPlugin,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiPlugins)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get a UI plugin. It has no fields yet.
type GetOptions struct{}

// Get retrieves a UI plugin by ID or resolver string
// Examples:
//   - Get(ctx, "12345") - direct ID
//   - Get(ctx, "name:my-plugin") - lookup by name or contextPath
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.UIPlugin] {
	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(ctxhelpers.ResolutionContext(ctx), id, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.UIPlugin](err)
	}
	return httpcore.Execute(ctx, s.getB(resolvedID), jsonmodels.NewUIPlugin, meta)
}

func (s *Service) getB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, id).
		SetURL(apiPlugin)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Create creates a new UI plugin. The body of the request is opt.Body.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.UIPlugin] {
	return httpcore.Execute(ctx, s.createB(opt.Body), jsonmodels.NewUIPlugin)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiPlugins)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a UI plugin.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update updates a UI plugin's properties by ID or resolver string.
// The body may be a *Plugin or any raw JSON-serializable value (e.g. a
// map[string]any / json.RawMessage built CLI-side from --data/--template).
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.UIPlugin] {
	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(ctxhelpers.ResolutionContext(ctx), id, meta)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.UIPlugin](err)
	}
	return httpcore.Execute(ctx, s.updateB(resolvedID, opt.Body), jsonmodels.NewUIPlugin, meta)
}

func (s *Service) updateB(id string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetPathParam(paramID, id).
		SetBody(body).
		SetURL(apiPlugin)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a UI plugin. It has no fields yet.
type DeleteOptions struct{}

// Delete deletes a UI plugin by ID or resolver string
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	meta := make(map[string]any)
	resolvedID, err := s.ResolveID(ctxhelpers.ResolutionContext(ctx), id, meta)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.deleteB(resolvedID), meta)
}

func (s *Service) deleteB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, id).
		SetURL(apiPlugin)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ActivateOptions are the options of [Service.Activate]. It has no fields yet.
type ActivateOptions struct{}

// Activate sets a specific version as the active version for a plugin
func (s *Service) Activate(ctx context.Context, appID string, binaryID string, opt ActivateOptions) op.Result[jsonmodels.UIPlugin] {
	return httpcore.Execute(ctx, s.updateB(appID, &Plugin{ActiveVersionID: binaryID}), jsonmodels.NewUIPlugin)
}

// nameResolver looks up a UI plugin by name (or contextPath)
type nameResolver struct {
	Name   string
	Lookup func(ctx context.Context, name string) (string, map[string]any, error)
}

func (n nameResolver) ResolveID(ctx context.Context) (source.ResolveResult, error) {
	if n.Lookup == nil {
		return source.ResolveResult{}, fmt.Errorf("no lookup function configured for ui plugin name")
	}
	id, meta, err := n.Lookup(ctx, n.Name)
	if err != nil {
		return source.ResolveResult{}, err
	}
	if meta == nil {
		meta = make(map[string]any)
	}
	meta["namePattern"] = n.Name
	meta["source"] = "name"
	return source.ResolveResult{ID: id, Meta: meta}, nil
}

func (n nameResolver) String() string {
	return fmt.Sprintf("name:%s", n.Name)
}

// newResolvers builds the reference schemes of UI plugins:
//   - "12345" -> direct ID
//   - "id:12345" -> direct ID
//   - "name:my-plugin" -> name/contextPath lookup
//   - "custom:..." -> custom resolver (if registered)
func (s *Service) newResolvers() *source.Registry {
	return source.NewRegistry("ui plugin", map[string]source.SchemeParser{
		"name": func(value string) (source.Resolver, error) {
			return nameResolver{Name: value, Lookup: func(ctx context.Context, name string) (string, map[string]any, error) {
				return s.lookupByName(ctx, name)
			}}, nil
		},
	})
}

// ByName creates a name-based reference string for UI plugin lookup.
// The actual lookup is performed when this string is resolved via ResolveID: the
// name or the context path must match exactly, and a plugin of the current
// tenant wins over a shared one of another tenant.
func (s *Service) ByName(name string) string {
	return fmt.Sprintf("name:%s", name)
}

// ResolveID resolves a UI plugin ID string that may contain a resolver scheme.
// Plain IDs pass through unchanged (so it is safe under --dry); "name:" refs
// trigger a lookup. Any resolved metadata is merged into meta.
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	return s.resolvers.Resolve(ctx, ref, meta)
}

// RegisterResolver allows registering custom ID resolvers for use with ResolveID
func (s *Service) RegisterResolver(scheme string, resolver source.Resolver) {
	s.resolvers.Register(scheme, resolver)
}

func init() { servicefactory.Register(newService) }
