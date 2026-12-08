package logintokens

import (
	"context"
	"net/http"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiOAuth = "/tenant/oauth"
var apiOAuthToken = "/tenant/oauth/token"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service provides api to get/set/delete events in Cumulocity
type Service struct {
	svc httpcore.Service
}

// CreateOptions are the options to obtain an access token.
type CreateOptions struct {
	// Unique identifier of a Cumulocity tenant. If not provided, the tenant is calculated based on the request domain
	Tenant string `url:"-"`

	// Used in case of SSO login. A code received from the external authentication server is exchanged to an internal access token
	Code string `url:"code,omitempty"`

	// Dependent on the authentication type. PASSWORD is used for OAI-Secure
	GrantType string `url:"grant_type,omitempty"`

	// Used in case of OAI-Secure authentication
	Password string `url:"password,omitempty"`

	// Current TFA code, sent by the user, if a TFA code is required to log in. Used in case of OAI-Secure authentication
	TFACode string `url:"tfa_code,omitempty"`

	// Used in case of OAI-Secure authentication
	Username string `url:"username,omitempty"`

	// Value to be used in the REQUEST_ORIGIN cookie to indicate the request origin
	// Typically used during OAuth2
	RequestOrigin string `url:"-"`

	// CodeVerifier is the PKCE code verifier (RFC 7636). Set when the
	// authorization request was made with a code_challenge; the server uses
	// this to verify the exchange. Leave empty when PKCE is not in use.
	CodeVerifier string `url:"code_verifier,omitempty"`
}

// Create obtains an OAI-Secure access token
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.OAIToken] {
	return httpcore.Execute(ctx, s.createB(opt), jsonmodels.NewOAIToken)
}

// Obtain an OAI-Secure access token
func (s *Service) createB(opt CreateOptions) *httpcore.TryRequest {
	params := map[string]string{}
	if opt.Tenant != "" {
		params["tenant_id"] = opt.Tenant
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetQueryParams(params).
		SetFormDataFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiOAuthToken).
		SetRetryCount(1).
		SetRetryDelayStrategy(func(r *resty.Response, err error) (time.Duration, error) {
			return 100 * time.Millisecond, nil
		}).
		SetRetryAllowNonIdempotent(true).
		AddRetryConditions(func(r *resty.Response, err error) bool {
			// The first token request after a new login or token can fail with
			// 400 because the authorization provider is not ready yet, while the
			// request sent right after succeeds. Retry it once (see SetRetryCount).
			shouldRetry := r != nil && r.StatusCode() == 400
			return shouldRetry
		})

	if opt.RequestOrigin != "" {
		req.SetCookie(&http.Cookie{
			Name:  "REQUEST_ORIGIN",
			Value: opt.RequestOrigin,
		})
	}

	// The response might not have the Content-Type set
	req.SetResponseForceContentType(types.MimeTypeApplicationJSON)
	return httpcore.NewTryRequest(s.svc.Client, req).WithNoAuth()
}

var (
	// CookieAuthorization is the name of the cookie which holds the token of a
	// login.
	CookieAuthorization = "authorization"
	// CookieXSRFToken is the name of the cookie which holds the cross site request
	// forgery token of a login.
	CookieXSRFToken = "XSRF-TOKEN"
)

// CreateCookies obtains an OAI-Secure and XSRF tokens in cookies
func (s *Service) CreateCookies(ctx context.Context, opt CreateOptions) error {
	resp, err := httpcore.ExecuteResponseOnly(ctx, s.createCookiesB(opt))
	if err != nil {
		return err
	}
	s.svc.Client.SetCookies(resp.Cookies())
	return nil
}

// Obtain an OAI-Secure and XSRF tokens in cookies
func (s *Service) createCookiesB(opt CreateOptions) *httpcore.TryRequest {
	params := map[string]string{}
	if opt.Tenant != "" {
		params["tenant_id"] = opt.Tenant
	}
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetQueryParams(params).
		SetFormDataFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiOAuth)
	return httpcore.NewTryRequest(s.svc.Client, req).WithNoAuth()
}

func init() { servicefactory.Register(newService) }
