package versions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var (
	apiVersions      = "/application/applications/{id}/versions"
	apiVersionByID   = "/application/applications/{id}/versions/{version}"
	apiVersionByName = "/application/applications/{id}/versions"
)

var paramID = "id"
var paramVersion = "version"

const resultProperty = "applicationVersions"

// Service for managing application versions
type Service struct {
	svc httpcore.Service
}

func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// ListOptions contains options for listing versions
type ListOptions struct {
	pagination.PaginationOptions
}

// UploadFileOptions is the binary of an application version to upload: a file
// path or a reader, plus the file name and content type. It is the same type for
// every service which uploads a file.
type UploadFileOptions = core.UploadFileOptions

// CreateOptions contains options for creating application versions
type CreateOptions struct {
	Version string   `json:"version,omitempty"`
	Tags    []string `json:"tags"`

	File UploadFileOptions `json:"-"`
}

// List retrieves all versions for a specific application
func (s *Service) List(ctx context.Context, applicationID string, opt ListOptions) op.Result[jsonmodels.ApplicationVersion] {
	return httpcore.ExecuteCollection(ctx, s.listB(applicationID, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewApplicationVersion)
}

func (s *Service) listB(applicationID string, opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetPathParam(paramID, applicationID).
		SetURL(apiVersions)

	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ListAll returns an iterator for all versions
func (s *Service) ListAll(ctx context.Context, applicationID string, opts ListOptions) *pagination.Iterator[jsonmodels.ApplicationVersion] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.ApplicationVersion] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, applicationID, o)
		},
		jsonmodels.NewApplicationVersion,
	)
}

// MimeTypeApplicationVersion selects the single-version representation of the
// versions endpoint. The version/tag query parameters only take effect with
// this Accept header — with plain application/json the platform ignores them
// and returns the whole applicationVersions collection.
const MimeTypeApplicationVersion = "application/vnd.com.nsn.cumulocity.applicationversion+json"

// ListByVersionOptions are the options of [Service.ListByVersion]. It has no fields yet.
type ListByVersionOptions struct{}

// ListByVersion retrieves a specific version of an application by version string
func (s *Service) ListByVersion(ctx context.Context, applicationID string, version string, opt ListByVersionOptions) op.Result[jsonmodels.ApplicationVersion] {
	return httpcore.Execute(ctx, s.listByVersionB(applicationID, version), jsonmodels.NewApplicationVersion)
}

func (s *Service) listByVersionB(applicationID string, version string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", MimeTypeApplicationVersion).
		SetPathParam(paramID, applicationID).
		SetQueryParam("version", version).
		SetURL(apiVersionByName)

	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListByTagOptions are the options of [Service.ListByTag]. It has no fields yet.
type ListByTagOptions struct{}

// ListByTag retrieves a specific version of an application by tag
func (s *Service) ListByTag(ctx context.Context, applicationID string, tag string, opt ListByTagOptions) op.Result[jsonmodels.ApplicationVersion] {
	return httpcore.Execute(ctx, s.listByTagB(applicationID, tag), jsonmodels.NewApplicationVersion)
}

func (s *Service) listByTagB(applicationID string, tag string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", MimeTypeApplicationVersion).
		SetPathParam(paramID, applicationID).
		SetQueryParam("tag", tag).
		SetURL(apiVersionByName)

	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Create creates a new version of an application
func (s *Service) Create(ctx context.Context, applicationID string, opts CreateOptions) op.Result[jsonmodels.ApplicationVersion] {
	if err := opts.File.Validate(); err != nil {
		return op.Failed[jsonmodels.ApplicationVersion](err, false)
	}
	return httpcore.Execute(ctx, s.createB(applicationID, opts), jsonmodels.NewApplicationVersion)
}

func (s *Service) createB(applicationID string, opts CreateOptions) *httpcore.TryRequest {
	filename := opts.File.FilePath
	if filename == "" {
		filename = "application.zip"
	}

	applicationVersion, _ := json.Marshal(opts)

	// GetReader honours FilePath as well as Reader, and the progress callback.
	// A Reader wins over FilePath, which CreateFromFile may set to a URL.
	upload := opts.File
	if upload.Reader != nil {
		upload.FilePath = ""
	}
	binary, _ := upload.GetReader().(io.Reader)

	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, applicationID).
		SetMultipartField("applicationBinary", filename, types.MimeTypeApplicationOctetStream, binary).
		SetMultipartField("applicationVersion", "", types.MimeTypeApplicationJSON, bytes.NewReader(applicationVersion)).
		SetURL(apiVersions)

	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateFromFileOptions are the options of [Service.CreateFromFile].
type CreateFromFileOptions struct {
	// Tags are the tags of the new version.
	Tags []string
}

// CreateFromFile creates a new version from a file path or URL
func (s *Service) CreateFromFile(ctx context.Context, applicationID string, filenameOrURL string, version string, opt CreateFromFileOptions) op.Result[jsonmodels.ApplicationVersion] {
	var file *os.File
	var err error
	var shouldCleanup bool

	if isURL(filenameOrURL) {
		// Download from URL to temp file
		file, err = os.CreateTemp("", "application-*.zip")
		if err != nil {
			return op.Failed[jsonmodels.ApplicationVersion](fmt.Errorf("could not create temp file: %w", err), false)
		}
		shouldCleanup = true

		resp, downloadErr := http.Get(filenameOrURL)
		if downloadErr != nil {
			file.Close()
			os.Remove(file.Name())
			return httpcore.FailedBefore[jsonmodels.ApplicationVersion](fmt.Errorf("failed to download from url: %w", downloadErr))
		}
		defer resp.Body.Close()

		if _, writeErr := io.Copy(file, resp.Body); writeErr != nil {
			file.Close()
			os.Remove(file.Name())
			return op.Failed[jsonmodels.ApplicationVersion](fmt.Errorf("failed to write downloaded content: %w", writeErr), false)
		}

		// Seek back to start for reading
		if _, seekErr := file.Seek(0, 0); seekErr != nil {
			file.Close()
			os.Remove(file.Name())
			return op.Failed[jsonmodels.ApplicationVersion](fmt.Errorf("failed to seek file: %w", seekErr), false)
		}
	} else {
		// Open local file
		file, err = os.Open(filenameOrURL)
		if err != nil {
			return op.Failed[jsonmodels.ApplicationVersion](fmt.Errorf("failed to open file: %w", err), false)
		}
	}

	// Ensure cleanup
	if shouldCleanup {
		defer func() {
			file.Close()
			os.Remove(file.Name())
		}()
	} else {
		defer file.Close()
	}

	opts := CreateOptions{
		Version: version,
		Tags:    opt.Tags,
		File: UploadFileOptions{
			FilePath: filenameOrURL,
			Reader:   file,
		},
	}

	return s.Create(ctx, applicationID, opts)
}

// UpdateOptions are the options to update a version of an application.
type UpdateOptions struct {
	// Tags are the tags of the version. They replace the tags the version has.
	Tags []string
}

// Update updates the tags of a specific application version. The tags are
// opt.Tags.
func (s *Service) Update(ctx context.Context, applicationID string, version string, opt UpdateOptions) op.Result[jsonmodels.ApplicationVersion] {
	return httpcore.Execute(ctx, s.updateB(applicationID, version, opt.Tags), jsonmodels.NewApplicationVersion)
}

func (s *Service) updateB(applicationID string, version string, tags []string) *httpcore.TryRequest {
	body := map[string]any{
		"tags": tags,
	}

	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetPathParam(paramID, applicationID).
		SetPathParam(paramVersion, version).
		SetBody(body).
		SetURL(apiVersionByID)

	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteByVersionOptions are the options of [Service.DeleteByVersion]. It has no fields yet.
type DeleteByVersionOptions struct{}

// DeleteByVersion removes a specific version of an application by version string
func (s *Service) DeleteByVersion(ctx context.Context, applicationID string, version string, opt DeleteByVersionOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteByVersionB(applicationID, version))
}

func (s *Service) deleteByVersionB(applicationID string, version string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, applicationID).
		SetQueryParam("version", version).
		SetURL(apiVersionByName)

	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteByTagOptions are the options of [Service.DeleteByTag]. It has no fields yet.
type DeleteByTagOptions struct{}

// DeleteByTag removes a specific version of an application by tag
func (s *Service) DeleteByTag(ctx context.Context, applicationID string, tag string, opt DeleteByTagOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteByTagB(applicationID, tag))
}

func (s *Service) deleteByTagB(applicationID string, tag string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, applicationID).
		SetQueryParam("tag", tag).
		SetURL(apiVersionByName)

	return httpcore.NewTryRequest(s.svc.Client, req)
}

// isURL checks if a string is a URL
func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func init() { servicefactory.Register(newService) }
