package binaries

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiBinaries = "/inventory/binaries"
var apiBinary = "/inventory/binaries/{id}"

var paramID = "id"

const resultProperty = "managedObjects"

// Service to manage binaries
// Managed objects can perform operations to store, retrieve and delete binaries. One binary can store only one file. Together with the binary, a managed object is created which acts as a metadata information for the binary.
type Service struct{ svc httpcore.Service }

func newService(common *httpcore.Service) *Service {
	return &Service{svc: *common}
}

// ListOptions is generated from the OpenAPI spec — see zz_generated_options.go.
// (The former hand-written `Text` field was dropped: it was a copy-paste from the
// inventory options and is not a parameter of GET /inventory/binaries.)

// List binaries
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.Binary] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewBinary)
}

// ListAll returns an iterator for all binaries
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.Binary] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.Binary] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewBinary,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiBinaries)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// DownloadOptions are the options to download a binary. It has no fields yet.
type DownloadOptions struct{}

// Download returns the content of a binary as raw bytes.
func (s *Service) Download(ctx context.Context, id string, opt DownloadOptions) op.Result[core.BinaryResponse] {
	return httpcore.ExecuteBinary(ctx, s.getB(id))
}

func (s *Service) getB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, ID).
		SetURL(apiBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to upload a binary. The file is read from
// FilePath or Reader (see core.UploadFileOptions for the fields).
type CreateOptions core.UploadFileOptions

// UpdateOptions are the options to replace the content of a binary. The new
// content is read from FilePath or Reader (see core.UploadFileOptions for the
// fields).
type UpdateOptions core.UploadFileOptions

// Create/Upload a binary
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.Binary] {
	if err := core.UploadFileOptions(opt).Validate(); err != nil {
		return op.Failed[jsonmodels.Binary](err, false)
	}
	return httpcore.Execute(ctx, s.createB(core.UploadFileOptions(opt)), jsonmodels.NewBinary)
}

func (s *Service) createB(opt core.UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetMultipartFields(httpcore.NewMultiPartFileFields(opt)...).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiBinaries)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Update/replace a binary
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.Binary] {
	if err := core.UploadFileOptions(opt).Validate(); err != nil {
		return op.Failed[jsonmodels.Binary](err, false)
	}
	return httpcore.Execute(ctx, s.updateB(id, core.UploadFileOptions(opt)), jsonmodels.NewBinary)
}

func (s *Service) updateB(eventID string, opt core.UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, eventID).
		SetBody(opt.GetReader()).
		SetContentType(types.MimeTypeApplicationOctetStream).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a binary. It has no fields yet.
type DeleteOptions struct{}

// Delete a binary
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id))
}

func (s *Service) deleteB(ID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, ID).
		SetURL(apiBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
