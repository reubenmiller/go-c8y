package eventbinaries

import (
	"bytes"
	"context"
	"io"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiEventBinary = "/event/events/{id}/binaries"

var paramID = "id"

// Service provides api to get/set/delete audit entries in Cumulocity
type Service struct{ svc httpcore.Service }

func newService(common *httpcore.Service) *Service {
	return &Service{svc: *common}
}

// DownloadOptions are the options to download the binary of an event. It has no fields yet.
type DownloadOptions struct{}

// Download returns the content of the binary attached to an event as raw bytes.
func (s *Service) Download(ctx context.Context, eventID string, opt DownloadOptions) op.Result[core.BinaryResponse] {
	return httpcore.ExecuteBinary(ctx, s.getB(eventID))
}

func (s *Service) getB(eventID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, eventID).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to upload a binary file to an event, and what
// Upsert sends. The file is read from FilePath or Reader (see
// core.UploadFileOptions for the fields).
type CreateOptions core.UploadFileOptions

// UpdateOptions are the options to replace the binary of an event. The new
// content is read from FilePath or Reader (see core.UploadFileOptions for the
// fields).
type UpdateOptions core.UploadFileOptions

// Create uploads a binary file to an event
func (s *Service) Create(ctx context.Context, eventID string, opt CreateOptions) op.Result[jsonmodels.EventBinary] {
	if err := core.UploadFileOptions(opt).Validate(); err != nil {
		return op.Failed[jsonmodels.EventBinary](err, false)
	}
	return httpcore.Execute(ctx, s.createB(eventID, core.UploadFileOptions(opt)), jsonmodels.NewEventBinary)
}

// fileFields is the multipart body of the upload of an event binary: the file
// alone, as go-c8y v1 sent it (the name and the content type are those of the
// file part). The "object" part of an inventory binary is only sent when
// opt.Properties has something for it.
func fileFields(opt core.UploadFileOptions) []*resty.MultipartField {
	fields := httpcore.NewMultiPartFileFields(opt)
	if len(opt.Properties) == 0 {
		fields = fields[:1]
	}
	return fields
}

func (s *Service) createB(eventID string, opt core.UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetMultipartFields(fileFields(opt)...).
		SetPathParam(paramID, eventID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Upsert creates or replace an event binary
//
// It will first try to add a new binary to an event, but if a binary already exists (as indicated by a http 409 response)
// then it is replaced by sending a PUT.
// If the existing binary is only replaced, then some meta information might not be updated.
//
// A Reader is read again for the PUT: it is rewound to where it was when it is
// an io.Seeker which can seek (a pipe such as os.Stdin cannot), otherwise its
// content is buffered in memory before the upload.
func (s *Service) Upsert(ctx context.Context, eventID string, opt CreateOptions) op.Result[jsonmodels.EventBinary] {
	upload := core.UploadFileOptions(opt)
	if err := upload.Validate(); err != nil {
		return op.Failed[jsonmodels.EventBinary](err, false)
	}
	var rewind func() error
	if upload.FilePath == "" && upload.Reader != nil {
		var err error
		upload.Reader, rewind, err = replayable(upload.Reader)
		if err != nil {
			return op.Failed[jsonmodels.EventBinary](err, false)
		}
	}
	result := httpcore.Execute(ctx, s.createB(eventID, upload), jsonmodels.NewEventBinary)
	if result.Err == nil {
		return result
	}

	if !core.ErrHasStatus(result.Err, 409) {
		return result
	}
	if rewind != nil {
		if err := rewind(); err != nil {
			return op.Failed[jsonmodels.EventBinary](err, false)
		}
	}
	return httpcore.Execute(ctx, s.updateB(eventID, upload), jsonmodels.NewEventBinary)
}

// replayable returns a reader with the content of r and a function which
// rewinds it to where it starts. r itself is used when it can seek, otherwise
// its content is buffered in memory.
func replayable(r io.Reader) (io.Reader, func() error, error) {
	if rs, ok := r.(io.ReadSeeker); ok {
		if start, err := rs.Seek(0, io.SeekCurrent); err == nil {
			return rs, func() error {
				_, err := rs.Seek(start, io.SeekStart)
				return err
			}, nil
		}
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	br := bytes.NewReader(data)
	return br, func() error {
		_, err := br.Seek(0, io.SeekStart)
		return err
	}, nil
}

// Update an event binary
func (s *Service) Update(ctx context.Context, eventID string, opt UpdateOptions) op.Result[jsonmodels.EventBinary] {
	if err := core.UploadFileOptions(opt).Validate(); err != nil {
		return op.Failed[jsonmodels.EventBinary](err, false)
	}
	return httpcore.Execute(ctx, s.updateB(eventID, core.UploadFileOptions(opt)), jsonmodels.NewEventBinary)
}

func (s *Service) updateB(eventID string, opt core.UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, eventID).
		SetBody(opt.GetReader()).
		SetContentType(types.MimeTypeApplicationOctetStream).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete the binary of an event. It has no fields yet.
type DeleteOptions struct{}

// Delete an event binary
func (s *Service) Delete(ctx context.Context, eventID string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(eventID))
}

func (s *Service) deleteB(eventID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, eventID).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
