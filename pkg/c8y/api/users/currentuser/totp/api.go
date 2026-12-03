// Package totp provides an API service for managing TOTP (Time-based One-Time
// Password) two-factor authentication for the current Cumulocity user.
package totp

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var (
	apiTOTPSecret         = "/user/currentUser/totpSecret"
	apiTOTPSecretVerify   = "/user/currentUser/totpSecret/verify"
	apiTOTPSecretActivity = "/user/currentUser/totpSecret/activity"
)

// TOTPChallenge describes the context in which a TOTP code is being requested.
// It is passed to a TOTPCodeFunc so the caller can tailor the prompt message.
type TOTPChallenge struct {
	// IsSetup is true when the user is enrolling TOTP for the first time and
	// must enter a code to verify that their authenticator app is working.
	// It is false for a normal login challenge where TOTP is already active.
	IsSetup bool

	// Message is any hint text surfaced from the server error, lower-cased.
	Message string
}

// TOTPCodeFunc is called whenever the login flow needs a TOTP code from the
// user. Implementations should prompt interactively (terminal, UI dialog, …)
// and return the code as a string, or an error to abort the login.
type TOTPCodeFunc func(ctx context.Context, challenge TOTPChallenge) (string, error)

// newService creates a new TOTP service.
func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// Service provides operations for managing TOTP two-factor authentication.
type Service struct {
	svc httpcore.Service
}

// GenerateSecretOptions are the options of [Service.GenerateSecret]. It has no
// fields yet.
type GenerateSecretOptions struct{}

// GenerateSecret requests a new TOTP secret for the current user.
//
// Cumulocity requires basic authentication for this endpoint; a bearer token
// is not accepted. Pass the user's tenant, username and password in auth.
func (s *Service) GenerateSecret(ctx context.Context, opt GenerateSecretOptions) op.Result[jsonmodels.TOTPSecret] {
	return httpcore.Execute(ctx, s.generateSecretB(), jsonmodels.NewTOTPSecret)
}

func (s *Service) generateSecretB() *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTOTPSecret)
	return httpcore.NewTryRequest(s.svc.Client, req).
		WithAuthType(authentication.AuthTypeBasic)
}

// VerifyCodeOptions are the options of [Service.VerifyCode]. It has no fields
// yet.
type VerifyCodeOptions struct{}

// VerifyCode checks that the given TOTP code is valid.
//
// This is called after GenerateSecret to confirm the user has successfully
// enrolled their authenticator app before activating TOTP.
func (s *Service) VerifyCode(ctx context.Context, code string, opt VerifyCodeOptions) op.Result[jsonmodels.TOTPSecret] {
	return httpcore.Execute(ctx, s.verifyCodeB(code), jsonmodels.NewTOTPSecret)
}

func (s *Service) verifyCodeB(code string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(map[string]any{"code": code}).
		SetURL(apiTOTPSecretVerify)
	return httpcore.NewTryRequest(s.svc.Client, req).WithAuthType(authentication.AuthTypeBasic)
}

// SetActivityOptions are the options of [Service.SetActivity].
type SetActivityOptions struct {
	// Active enables TOTP when true and disables it when false.
	Active bool
}

// SetActivity activates or deactivates TOTP for the current user.
//
// Set opt.Active to true to enable TOTP (call after VerifyCode succeeds), or
// to false to disable it. Like GenerateSecret, this endpoint requires basic
// authentication.
func (s *Service) SetActivity(ctx context.Context, opt SetActivityOptions) op.Result[jsonmodels.TOTPSecret] {
	return httpcore.Execute(ctx, s.setActivityB(opt.Active), jsonmodels.NewTOTPSecret)
}

func (s *Service) setActivityB(isActive bool) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(map[string]any{"isActive": isActive}).
		SetURL(apiTOTPSecretActivity)
	return httpcore.NewTryRequest(s.svc.Client, req).WithAuthType(authentication.AuthTypeBasic)
}

func init() { servicefactory.Register(newService) }
