package currentuser

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser/totp"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiCurrentUser = "/user/currentUser"
var apiCurrentUserPassword = "/user/currentUser/password"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:  *s,
		TOTP: servicefactory.New[*totp.Service](s),
	}
}

// Service provides api to manage the current user
type Service struct {
	svc httpcore.Service
	// TOTP provides operations for managing TOTP two-factor authentication.
	TOTP *totp.Service
}

// GetOptions are the options to get the current user. It has no fields yet.
type GetOptions struct{}

// Get the current user
func (s *Service) Get(ctx context.Context, opt GetOptions) op.Result[jsonmodels.User] {
	return httpcore.Execute(ctx, s.getB(), jsonmodels.NewUser)
}

func (s *Service) getB() *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiCurrentUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update the current user.
type UpdateOptions struct {
	// Body is the request body, sent as it is.
	Body any
}

// Update the current user. The body of the request is opt.Body.
func (s *Service) Update(ctx context.Context, opt UpdateOptions) op.Result[jsonmodels.User] {
	return httpcore.Execute(ctx, s.updateB(opt.Body), jsonmodels.NewUser)
}

func (s *Service) updateB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiCurrentUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdatePasswordOptions are the body of UpdatePassword: the current password, to
// prove who is asking, and the new password.
type UpdatePasswordOptions struct {
	// The current password of the user performing the request
	CurrentUserPassword string `json:"currentUserPassword,omitempty"`

	// The new password to be set for the user performing the request
	NewPassword string `json:"newPassword,omitempty"`
}

// UpdatePassword updates the current user's password
func (s *Service) UpdatePassword(ctx context.Context, opt UpdatePasswordOptions) op.Result[jsonmodels.User] {
	return httpcore.Execute(ctx, s.updatePasswordB(opt), jsonmodels.NewUser)
}

func (s *Service) updatePasswordB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiCurrentUserPassword)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
