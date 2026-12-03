// Package jobs provides access to DataHub (Dremio) query jobs.
package jobs

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiSQL = "/service/datahub/dremio/api/v3/sql"
var apiJob = "/service/datahub/dremio/api/v3/job/{id}"
var apiJobCancel = "/service/datahub/dremio/api/v3/job/{id}/cancel"
var apiJobResults = "/service/datahub/dremio/api/v3/job/{id}/results"

const paramID = "id"

const resultProperty = "rows"

// Service interacts with DataHub query jobs.
type Service struct {
	svc httpcore.Service
}

// newService creates a DataHub jobs service.
func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// CreateOptions are the options to create a DataHub job.
type CreateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Create submits a SQL query as a job and returns its id/state.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.DataHubJob] {
	return httpcore.Execute(ctx, s.createB(opt.Body), jsonmodels.NewDataHubJob)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiSQL)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetOptions are the options to get a DataHub job. It has no fields yet.
type GetOptions struct{}

// Get returns a job's status by id.
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.DataHubJob] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewDataHubJob)
}

func (s *Service) getB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, id).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiJob)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CancelOptions are the options to cancel a DataHub job. It has no fields yet.
type CancelOptions struct{}

// Cancel cancels a running job.
func (s *Service) Cancel(ctx context.Context, id string, opt CancelOptions) op.Result[jsonmodels.DataHubJob] {
	return httpcore.Execute(ctx, s.cancelB(id), jsonmodels.NewDataHubJob)
}

func (s *Service) cancelB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(paramID, id).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiJobCancel)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetResultsOptions filters paginated job results.
type GetResultsOptions struct {
	Offset int `url:"offset,omitempty"`
}

// GetResults returns the result rows of a completed job.
func (s *Service) GetResults(ctx context.Context, id string, opt GetResultsOptions) op.Result[jsonmodels.DataHubResult] {
	return httpcore.ExecuteCollection(ctx, s.getResultsB(id, opt), resultProperty, "", jsonmodels.NewDataHubResult)
}

func (s *Service) getResultsB(id string, opt GetResultsOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(paramID, id).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiJobResults)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

func init() { servicefactory.Register(newService) }
