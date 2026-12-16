package certificateauthority

import (
	"context"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiCertificateAuthority = "/certificate-authority"
var apiCertificateAuthorityRenew = "/certificate-authority/renew"
var apiTrustedCertificates = "/tenant/tenants/{tenantId}/trusted-certificates"
var apiTrustedCertificate = "/tenant/tenants/{tenantId}/trusted-certificates/{fingerprint}"

const paramFingerprint = "fingerprint"

const resultProperty = "certificates"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service inventory api to interact with the current tenant
// type Service httpcore.Service
type Service struct {
	svc httpcore.Service
}

// CreateOptions are the settings of a new certificate authority. Settings
// that are not set keep the platform's defaults.
type CreateOptions struct {
	Tenant string `url:"-"`

	// Status (ENABLED or DISABLED) is set after the certificate authority is
	// created, when it differs. Empty keeps the status.
	Status types.TrustedCertificateStatus `url:"-"`

	// AutoRegistrationEnabled is set after the certificate authority is
	// created, when it differs. nil keeps the setting.
	AutoRegistrationEnabled *bool `url:"-"`
}

// GetOptions are the options of [Service.Get]: the tenant whose certificate authority is read.
type GetOptions struct {
	Tenant string `url:"-"`
}

// Get the certificate authority
func (s *Service) Get(ctx context.Context, opt GetOptions) op.Result[jsonmodels.TrustedCertificate] {
	result := httpcore.ExecuteCollection(ctx, s.getB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewTrustedCertificate)
	if result.Err != nil {
		return result
	}
	// Get first item from iterator
	for doc := range result.Data.Iter() {
		cert := jsonmodels.NewTrustedCertificate(doc.Bytes())
		return op.Result[jsonmodels.TrustedCertificate]{
			Data:       cert,
			Status:     result.Status,
			HTTPStatus: result.HTTPStatus,
			Attempts:   result.Attempts,
			Duration:   result.Duration,
			RequestID:  result.RequestID,
			Meta:       result.Meta,
		}
	}
	// No certificate found - simulate a not found error
	notFound := op.FailedWithStatus[jsonmodels.TrustedCertificate](
		&core.Error{Code: http.StatusNotFound, Type: "certificate/notFound", Message: "no certificate authority found"},
		http.StatusNotFound, false)
	copyCallInfo(&notFound, result)
	return notFound
}

// copyCallInfo copies what describes the request of from (the attempts, the
// duration, the request id and the metadata) to a failure which is reported for
// it.
func copyCallInfo[T, U any](to *op.Result[T], from op.Result[U]) {
	to.Attempts = from.Attempts
	to.Duration = from.Duration
	to.RequestID = from.RequestID
	if from.Meta != nil {
		to.Meta = from.Meta
	}
}

func (s *Service) getB(opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetQueryParam("certificateAuthority", "true").
		SetURL(apiTrustedCertificates)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// Create certificate authority.
// A 409 response (already exists) is an error; add .IgnoreConflict() to accept
// it. Status and AutoRegistrationEnabled are applied with Update when the
// created certificate authority differs (not in a dry run, where nothing was
// created).
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.TrustedCertificate] {
	result := httpcore.Execute(ctx, s.createB(opt), jsonmodels.NewTrustedCertificate)
	if result.Err != nil || ctxhelpers.IsDryRun(ctx) || ctxhelpers.IsDeferredExecution(ctx) {
		return result
	}
	return s.applySettings(ctx, opt, result)
}

// applySettings updates the certificate authority with the Status and
// AutoRegistrationEnabled of opt when current differs.
func (s *Service) applySettings(ctx context.Context, opt CreateOptions, result op.Result[jsonmodels.TrustedCertificate]) op.Result[jsonmodels.TrustedCertificate] {
	changes := map[string]any{}
	if opt.Status != "" && !strings.EqualFold(string(opt.Status), string(result.Data.Status())) {
		changes["status"] = opt.Status
	}
	if opt.AutoRegistrationEnabled != nil && *opt.AutoRegistrationEnabled != result.Data.Get("autoRegistrationEnabled").Bool() {
		changes["autoRegistrationEnabled"] = *opt.AutoRegistrationEnabled
	}
	if len(changes) == 0 {
		return result
	}
	return httpcore.Execute(ctx, s.updateB(opt.Tenant, result.Data.Fingerprint(), changes), jsonmodels.NewTrustedCertificate)
}

// UpdateOptions options to update the tenant CA certificate
type UpdateOptions struct {
	Tenant string `url:"-"`

	// Body is the request body, sent as it is (for example
	// {"status": "DISABLED"}).
	Body any `url:"-"`
}

// Update changes the tenant's CA certificate, e.g.
// {"status": "DISABLED", "autoRegistrationEnabled": false}. The certificate
// authority is looked up first to get its fingerprint; that lookup is always
// sent, also in a dry run, so the update request is complete.
func (s *Service) Update(ctx context.Context, opt UpdateOptions) op.Result[jsonmodels.TrustedCertificate] {
	cert := s.Get(ctxhelpers.ResolutionContext(ctx), GetOptions{Tenant: opt.Tenant})
	if cert.Err != nil {
		return cert
	}
	return httpcore.Execute(ctx, s.updateB(opt.Tenant, cert.Data.Fingerprint(), opt.Body), jsonmodels.NewTrustedCertificate)
}

func (s *Service) updateB(tenantID, fingerprint string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(core.PathParamTenantID, tenantID).
		SetPathParam(paramFingerprint, fingerprint).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiTrustedCertificate)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func (s *Service) createB(opt CreateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiCertificateAuthority)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GetOrCreate gets or creates a certificate authority.
// If the certificate does not exist it will be created, with the settings of
// opt as Create applies them. The certificate authority of opt.Tenant is
// returned. The result does not set Meta["found"]: it is the certificate
// authority as Get returns it, so its Status is op.StatusOK also when the
// call created it.
//
// In a dry run the create is not sent and the result is the lookup of the
// certificate authority, so it is the not found error when the tenant has none.
// The value never has the id core.DryRunID.
func (s *Service) GetOrCreate(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.TrustedCertificate] {
	result := s.Create(ctx, opt)
	if result.Err != nil && !core.ErrHasStatus(result.Err, http.StatusConflict) {
		return result
	}
	existing := s.Get(ctx, GetOptions{Tenant: opt.Tenant})
	if result.Err != nil && existing.Err == nil && !ctxhelpers.IsDryRun(ctx) && !ctxhelpers.IsDeferredExecution(ctx) {
		// The certificate authority exists: apply the settings as Create does
		return s.applySettings(ctx, opt, existing)
	}
	return existing
}

// DeleteOptions options to delete the tenant CA certificate
type DeleteOptions struct {
	Tenant string `url:"-"`
}

// Delete removes the tenant's CA certificate from the trusted certificates repository.
// It first fetches the CA certificate to obtain its fingerprint, then deletes it via
// the trusted-certificates API.
// If no CA certificate exists the result is the not-found error of the lookup;
// add .IgnoreNotFound() to accept it.
func (s *Service) Delete(ctx context.Context, opt DeleteOptions) op.Result[core.NoContent] {
	// Step 1: get the CA certificate so we can extract the fingerprint. The
	// lookup is always sent, also in a dry run, so the delete is complete.
	cert := s.Get(ctxhelpers.ResolutionContext(ctx), GetOptions(opt))
	if cert.Err != nil {
		failed := op.FailedWithStatus[core.NoContent](cert.Err, cert.HTTPStatus, cert.Retryable)
		copyCallInfo(&failed, cert)
		return failed
	}
	// Step 2: delete by fingerprint
	return httpcore.ExecuteNoContent(ctx, s.deleteB(opt, cert.Data.Fingerprint()))
}

func (s *Service) deleteB(opt DeleteOptions, fingerprint string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramFingerprint, fingerprint).
		SetURL(apiTrustedCertificate)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// RenewOptions are the options of [Service.Renew]. It has no fields yet.
type RenewOptions struct{}

// Renew certificate authority
func (s *Service) Renew(ctx context.Context, opt RenewOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.Execute(ctx, s.renewB(), jsonmodels.NewTrustedCertificate)
}

func (s *Service) renewB() *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiCertificateAuthorityRenew)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
