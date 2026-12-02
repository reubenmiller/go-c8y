// Package accessmappings provides access to a login option's access mappings
// (/tenant/loginOptions/{typeOrId}/accessMappings), which map a condition to the
// applications and groups granted to a user on SSO login.
package accessmappings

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

var apiAccessMappings = "/tenant/loginOptions/{typeOrId}/accessMappings"
var apiAccessMapping = "/tenant/loginOptions/{typeOrId}/accessMappings/{id}"

const (
	paramTypeOrID = "typeOrId"
	paramID       = "id"
)

const resultProperty = "accessMappings"

// Service provides access to a login option's access mappings.
type Service struct{ svc httpcore.Service }

func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// ListOptions are the options to list an access mapping. It has no fields yet.
type ListOptions struct{}

// List returns all access mappings for a login option (identified by type or id).
func (s *Service) List(ctx context.Context, typeOrID string, opt ListOptions) op.Result[jsonmodels.AccessMapping] {
	return httpcore.ExecuteCollection(ctx, s.listB(typeOrID), resultProperty, "", jsonmodels.NewAccessMapping)
}

func (s *Service) listB(typeOrID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramTypeOrID, typeOrID).
		SetURL(apiAccessMappings)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get an access mapping. It has no fields yet.
type GetOptions struct{}

// Get retrieves a single access mapping by id.
func (s *Service) Get(ctx context.Context, typeOrID, id string, opt GetOptions) op.Result[jsonmodels.AccessMapping] {
	return httpcore.Execute(ctx, s.getB(typeOrID, id), jsonmodels.NewAccessMapping)
}

func (s *Service) getB(typeOrID, id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramTypeOrID, typeOrID).
		SetPathParam(paramID, id).
		SetURL(apiAccessMapping)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create an access mapping.
type CreateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Create adds a new access mapping to a login option.
func (s *Service) Create(ctx context.Context, typeOrID string, opt CreateOptions) op.Result[jsonmodels.AccessMapping] {
	return httpcore.Execute(ctx, s.createB(typeOrID, opt.Body), jsonmodels.NewAccessMapping)
}

func (s *Service) createB(typeOrID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetPathParam(paramTypeOrID, typeOrID).
		SetBody(body).
		SetURL(apiAccessMappings)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update an access mapping.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update modifies an existing access mapping.
func (s *Service) Update(ctx context.Context, typeOrID, id string, opt UpdateOptions) op.Result[jsonmodels.AccessMapping] {
	return httpcore.Execute(ctx, s.updateB(typeOrID, id, opt.Body), jsonmodels.NewAccessMapping)
}

func (s *Service) updateB(typeOrID, id string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeApplicationJSON).
		SetPathParam(paramTypeOrID, typeOrID).
		SetPathParam(paramID, id).
		SetBody(body).
		SetURL(apiAccessMapping)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete an access mapping. It has no fields yet.
type DeleteOptions struct{}

// Delete removes an access mapping.
func (s *Service) Delete(ctx context.Context, typeOrID, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(typeOrID, id))
}

func (s *Service) deleteB(typeOrID, id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramTypeOrID, typeOrID).
		SetPathParam(paramID, id).
		SetURL(apiAccessMapping)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
