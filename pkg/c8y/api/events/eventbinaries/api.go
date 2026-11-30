package eventbinaries

import (
	"context"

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

// Download returns the content of the binary attached to an event as raw bytes.
func (s *Service) Download(ctx context.Context, eventID string) op.Result[core.BinaryResponse] {
	return httpcore.ExecuteBinary(ctx, s.getB(eventID))
}

func (s *Service) getB(eventID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, eventID).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

type UploadFileOptions = core.UploadFileOptions

// Upload a binary file to an event
func (s *Service) Create(ctx context.Context, eventID string, opt UploadFileOptions) op.Result[jsonmodels.EventBinary] {
	return httpcore.Execute(ctx, s.createB(eventID, opt), jsonmodels.NewEventBinary)
}

func (s *Service) createB(eventID string, opt UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetMultipartFields(httpcore.NewMultiPartFileFields(opt)...).
		SetPathParam(paramID, eventID).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Create or replace an event binary
//
// It will first try to add a new binary to an event, but if a binary already exists (as indicated by a http 409 response)
// then it is replaced by sending a PUT.
// If the existing binary is only replaced, then some meta information might not be updated
func (s *Service) Upsert(ctx context.Context, eventID string, opt UploadFileOptions) op.Result[jsonmodels.EventBinary] {
	// slog.Debug("Replacing existing event binary", "eventID", eventID)
	result := httpcore.Execute(ctx, s.createB(eventID, opt), jsonmodels.NewEventBinary)
	if result.Err == nil {
		return result
	}

	if !core.ErrHasStatus(result.Err, 409) {
		return result
	}
	return httpcore.Execute(ctx, s.updateB(eventID, opt), jsonmodels.NewEventBinary)
}

// Update an event binary
func (s *Service) Update(ctx context.Context, eventID string, opt UploadFileOptions) op.Result[jsonmodels.EventBinary] {
	return httpcore.Execute(ctx, s.updateB(eventID, opt), jsonmodels.NewEventBinary)
}

func (s *Service) updateB(eventID string, opt UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, eventID).
		SetBody(opt.GetReader()).
		SetContentType(types.MimeTypeApplicationOctetStream).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// Delete an event binary
func (s *Service) Delete(ctx context.Context, eventID string) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(eventID)).IgnoreNotFound()
}

func (s *Service) deleteB(eventID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, eventID).
		SetURL(apiEventBinary)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
