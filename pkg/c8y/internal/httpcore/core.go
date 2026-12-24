package httpcore

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"strings"

	"github.com/google/go-querystring/query"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/wsdial"
	"resty.dev/v3"
)

type Service struct {
	Client *resty.Client
	// Realtime returns the realtime client of the api.Client, created on the
	// first call. Call it for every use: it is nil only in tests which build a
	// Service by hand.
	Realtime func() *realtime.Client
	// Connector opens websocket connections with the client's TLS, proxy,
	// authorization, middleware and dry-run handling (see api.Client.DialWebsocket).
	Connector wsdial.Connector
	// MTLSPort is the port used for the mutual-TLS device-certificate token endpoint.
	// Defaults to "8443" when empty.
	MTLSPort string
	// NameLookup is ClientOptions.NameLookup of the client the service belongs
	// to; a context set with api.WithNameLookup wins over it.
	NameLookup types.NameLookup
	// CertChainHeader is the pre-computed value for the X-SSL-CERT-CHAIN header.
	// It is non-empty only when a client certificate with an intermediate chain was
	// supplied via ClientOptions.Auth. Set on the request by any service that
	// requires mTLS (e.g. the device access-token endpoint).
	CertChainHeader string
	// Logger is ClientOptions.Logger of the client the service belongs to; nil
	// uses slog.Default(). Services log through Log.
	Logger *slog.Logger
	// Tenant returns the tenant the {tenantId} path parameter of a request
	// with ctx would get when the call gives none: the tenant of WithTenant, of
	// the credentials of ctx, or of the client (looked up when it is not known,
	// unless nothing is sent). It is nil only in tests which build a Service by
	// hand.
	Tenant func(ctx context.Context) (string, error)
}

// Log returns the logger of the client (ClientOptions.Logger), or the default
// logger when none was given. The default is read on every call, so a later
// slog.SetDefault is honored.
func (s *Service) Log() *slog.Logger {
	if s != nil && s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

type TryRequest struct {
	Request  *resty.Request
	Client   *resty.Client
	Property string
	// authType overrides the per-request authentication strategy.
	// Zero value (AuthTypeUnset) means "use client default" (token source runs normally).
	authType authentication.AuthType

	// KeepResponse makes Execute retain the whole body in Result.Response. It is
	// set when the data of the result is only a part of the body, e.g. the child
	// of a managed object reference.
	KeepResponse bool

	// attempts and requestID describe the request after it was sent, see
	// ExecuteResponseOnly: the number of attempts (the first one and the
	// retries) and the X-Request-ID header of the last response.
	attempts  int
	requestID string

	// upload is set when the request is sent, see PrepareUpload
	upload *UploadState
}

// prepareUpload makes the multipart parts of the request safe to send again on
// a retry, once. It is a no-op for a request without multipart parts.
func (r *TryRequest) prepareUpload() {
	if r.upload == nil {
		r.upload = PrepareUpload(r.Request)
	}
}

// closeUpload closes the upload readers the request opened or was given.
func (r *TryRequest) closeUpload() {
	r.upload.Close()
}

func NewTryRequest(client *resty.Client, req *resty.Request, prop ...string) *TryRequest {
	property := ""
	if len(prop) > 0 {
		property = prop[0]
	}
	return &TryRequest{
		Client:   client,
		Request:  req,
		Property: property,
	}
}

func (r *TryRequest) URL() *url.URL {
	if u, err := url.Parse(r.Request.URL); err == nil {
		return u
	}
	return &url.URL{}
}

// templatePath returns the path the request builder passed to SetURL, before
// path parameters are filled in (see TemplatePath).
func (r *TryRequest) templatePath() string {
	return TemplatePath(r.Request.URL)
}

// TemplatePath returns the path of a request URL as the request template has it
// (api.RequestTemplateFromContext): without a query or a fragment, and only the
// path of a full URL. Placeholders such as {id} are kept.
func TemplatePath(rawURL string) string {
	p := rawURL
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if strings.Contains(p, "://") {
		if u, err := url.Parse(p); err == nil {
			return u.Path
		}
	}
	return p
}

func (r *TryRequest) SetContext(ctx context.Context) *TryRequest {
	r.Request.SetContext(ctx)
	// Apply context-driven request options (processing mode, custom headers/query)
	r.ApplyContextRequestOptions(ctx)
	return r
}

// ApplyProcessingModeFromContext sets the processing mode header if one is specified in the context
func (r *TryRequest) ApplyProcessingModeFromContext(ctx context.Context) *TryRequest {
	if mode := ctxhelpers.GetProcessingMode(ctx); mode != "" {
		r.SetProcessingMode(mode)
	}
	return r
}

// ApplyContextRequestOptions applies every context-driven request option that
// resty's own SetContext does not know about: the processing mode header and the
// CLI's global custom headers (--header) and query parameters
// (--customQueryParam). It must be called before each Send (including the
// dry-run/deferred paths, which re-set the context on the raw resty request).
func (r *TryRequest) ApplyContextRequestOptions(ctx context.Context) *TryRequest {
	r.ApplyProcessingModeFromContext(ctx)
	for k, v := range ctxhelpers.GetExtraHeaders(ctx) {
		r.Request.SetHeader(k, v)
	}
	SetExtraQueryParams(r.Request, ctxhelpers.GetExtraQueryParams(ctx))
	return r
}

// SetExtraQueryParams sets custom query parameters on a request: each key's
// values replace the request's own values for that key, and every value of a
// repeated key is kept.
func SetExtraQueryParams(req *resty.Request, params url.Values) {
	for k, values := range params {
		req.QueryParams.Del(k)
		for _, v := range values {
			req.QueryParams.Add(k, v)
		}
	}
}

// WithAuthType forces a specific authentication strategy for this request,
// overriding the client's default token-source behaviour.
//
//   - AuthTypeUnset (default): the client's AuthType applies (token source runs
//     normally when it is unset).
//   - AuthTypeBasic: skip token source; use basic auth (client's credentials or
//     those set by SetBasicAuth). Bearer token is suppressed.
//   - AuthTypeBearer: token source runs normally, even when the client's AuthType
//     is basic or none.
//   - AuthTypeNone: no Authorization header is sent (public endpoints).
func (r *TryRequest) WithAuthType(t authentication.AuthType) *TryRequest {
	r.authType = t
	return r
}

// SkipTokenSource is sugar for WithAuthType(AuthTypeBasic). Use it when the
// resty client's configured basic-auth credentials should be applied directly
// without acquiring a bearer token first.
func (r *TryRequest) SkipTokenSource() *TryRequest {
	return r.WithAuthType(authentication.AuthTypeBasic)
}

// WithNoAuth is sugar for WithAuthType(AuthTypeNone). Use it for public
// endpoints that must be reached without any Authorization header.
func (r *TryRequest) WithNoAuth() *TryRequest {
	return r.WithAuthType(authentication.AuthTypeNone)
}

// SetBasicAuth sets explicit basic-auth credentials for this request and marks
// it as AuthTypeBasic so that the token source is bypassed and no bearer token
// overrides the credentials.
func (r *TryRequest) SetBasicAuth(username, password string) *TryRequest {
	// Request-level credentials take precedence over client-level credentials
	// inside resty's addCredentials step.
	r.Request.SetBasicAuth(username, password)
	return r.WithAuthType(authentication.AuthTypeBasic)
}

func (r *TryRequest) SetToken(token string) *TryRequest {
	r.Request.
		SetAuthScheme("Bearer").
		SetAuthToken(token)
	return r
}

func (r *TryRequest) SetProcessingMode(mode types.ProcessingMode) *TryRequest {
	r.Request.SetHeader(types.HeaderProcessingMode, string(mode))
	return r
}

func (r *TryRequest) SetProcessingModePersistent() *TryRequest {
	return r.SetProcessingMode(types.ProcessingModePersistent)
}

func (r *TryRequest) SetProcessingModeTransient() *TryRequest {
	return r.SetProcessingMode(types.ProcessingModeTransient)
}

func (r *TryRequest) SetProcessingModeCEP() *TryRequest {
	return r.SetProcessingMode(types.ProcessingModeCEP)
}

func (r *TryRequest) SetProcessingModeQuiescent() *TryRequest {
	return r.SetProcessingMode(types.ProcessingModeQuiescent)
}

func (r *TryRequest) SetNoResponse() *TryRequest {
	r.Request.Header.Del("Accept")
	return r
}

func (r *TryRequest) SetResponseBodyUnlimitedReads(v bool) *TryRequest {
	r.Request.SetResponseBodyUnlimitedReads(v)
	return r
}

func (r *TryRequest) SetOutputFileName(file string) *TryRequest {
	r.Request.SetResponseSaveFileName(file)
	return r
}

func (r *TryRequest) SetSaveResponse(v bool) *TryRequest {
	r.Request.SetResponseSaveToFile(v)
	return r
}

func (r *TryRequest) Funcs(funcs ...resty.RequestFunc) *TryRequest {
	r.Request.Funcs(funcs...)
	return r
}

func (r *TryRequest) SetResult(v any) *TryRequest {
	r.Request.SetResult(v)
	return r
}

func (r *TryRequest) SetDefaultAcceptHeader() *TryRequest {
	if r.Request.Header.Get("Accept") == "" {
		r.Request.SetHeader("Accept", types.MimeTypeApplicationJSON)
	}
	return r
}

func closeq(v any) {
	if c, ok := v.(io.Closer); ok {
		silently(c.Close())
	}
}

func silently(_ ...any) {}

func (r *TryRequest) Send() (*Response, error) {
	r.prepareUpload()
	defer r.closeUpload()
	resp, err := r.Request.Send()

	// close body quietly to cleanup results
	closeq(r.Request.Body)

	return &Response{
		Request:  r,
		Response: resp,
	}, err
}

func QueryParameters(opt any) url.Values {
	v, _ := query.Values(opt)
	return v
}
