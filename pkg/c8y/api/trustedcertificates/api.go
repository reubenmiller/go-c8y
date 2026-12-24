package trustedcertificates

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificaterevocationlist"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
	"resty.dev/v3"
)

var apiTrustedCertificates = "/tenant/tenants/{tenantId}/trusted-certificates"
var apiTrustedCertificate = "/tenant/tenants/{tenantId}/trusted-certificates/{fingerprint}"

// Proof of possession
var apiProofOfPossession = "/tenant/tenants/{tenantId}/trusted-certificates-pop/{fingerprint}/pop"
var apiGenerateVerificationCode = "/tenant/tenants/{tenantId}/trusted-certificates-pop/{fingerprint}/verification-code"
var apiProofOfPossessionConfirm = "/tenant/tenants/{tenantId}/trusted-certificates-pop/{fingerprint}/confirmed"

const paramFingerprint = "fingerprint"

const resultProperty = "certificates"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:                  *s,
		CertificateAuthority: servicefactory.New[*certificateauthority.Service](s),
		RevocationList:       servicefactory.New[*certificaterevocationlist.Service](s),
	}
}

// Service api to interact with the trusted certificates
// type Service httpcore.Service
type Service struct {
	svc                  httpcore.Service
	CertificateAuthority *certificateauthority.Service
	RevocationList       *certificaterevocationlist.Service
}

// ListOptions trusted certificates filter options
type ListOptions struct {
	Tenant string `url:"-"`

	// When set to true, the tenant certificate authority will be retrieved
	CertificateAuthority bool `url:"certificateAuthority,omitempty"`

	// Pagination options
	pagination.PaginationOptions
}

// List trusted certificates
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewTrustedCertificate)
}

// ListAll returns an iterator for all trusted certificates
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.TrustedCertificate] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.TrustedCertificate] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewTrustedCertificate,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiTrustedCertificates)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// CreateOptions are the options of Create: the tenant which trusts the
// certificate, the certificate in Body, and whether it is added to the
// truststore (true when not set).
type CreateOptions struct {
	Tenant string `url:"-"`

	// Body is the request body of Create, sent as it is (the certificate).
	Body any `url:"-"`

	// If set to true the certificate is added to the truststore
	// The truststore contains all trusted certificates. A connection to a device is only established if it connects to Cumulocity with a certificate in the truststore.
	// Default: true
	AddToTrustStore *bool `url:"addToTrustStore,omitempty"`
}

// Create a trusted certificate.
// A 409 response (certificate already trusted) is an error; add .IgnoreConflict()
// to treat it as a duplicate (StatusDuplicate, Idempotent: true).
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.Execute(ctx, s.createB(opt, opt.Body), jsonmodels.NewTrustedCertificate)
}

func (s *Service) createB(opt CreateOptions, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetBody(body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTrustedCertificates)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateManyOptions are the options of [Service.CreateMany]. It has the
// fields of [CreateOptions]; Body is the list of certificates, sent as it is.
type CreateManyOptions CreateOptions

// CreateMany creates several trusted certificates with one request: the
// body (opt.Body) is the list of certificates.
func (s *Service) CreateMany(ctx context.Context, opt CreateManyOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.ExecuteCollection(ctx, s.createB(CreateOptions(opt), opt.Body), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewTrustedCertificate)
}

// IsFingerprint reports whether ref looks like a certificate fingerprint: a
// lowercase hex string longer than 30 characters. This mirrors the v1 CLI
// heuristic used to decide whether a reference is a fingerprint (used directly)
// or a name (looked up).
func IsFingerprint(ref string) bool {
	if len(ref) <= 30 {
		return false
	}
	for _, c := range ref {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// ResolveID resolves a trusted-certificate reference to its fingerprint within
// the tenant of the context (see api.WithTenant), else the tenant of the
// client. A fingerprint-looking value (or an explicit "id:"/
// "fingerprint:" reference) passes through unchanged with no lookup; any other
// value (or a "name:<name>" reference) is matched case-insensitively against the
// tenant's trusted certificates by name or fingerprint (first match wins),
// mirroring the v1 by-name resolver. Resolution runs for real even under
// dry-run / deferred execution so the rendered request shows the resolved
// fingerprint. meta, when not nil, receives the "id", "name" and "source" of a
// lookup by name.
func (s *Service) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	id, err := s.resolveID(ctx, ref, meta)
	return id, core.WrapLookup("trusted certificate", ref, err)
}

func (s *Service) resolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	switch strings.TrimSpace(ref) {
	case "", "id:", "fingerprint:", "name:":
		return "", core.EmptyReference("trusted certificate reference")
	}
	if value, ok := strings.CutPrefix(ref, "id:"); ok {
		return value, nil
	}
	if value, ok := strings.CutPrefix(ref, "fingerprint:"); ok {
		return value, nil
	}
	name := ref
	if value, ok := strings.CutPrefix(ref, "name:"); ok {
		name = value
	} else if IsFingerprint(ref) {
		return ref, nil
	}

	ctx = contexthelpers.ResolutionContext(ctx)
	opt := ListOptions{}
	opt.PageSize = 100
	for cert, err := range s.ListAll(ctx, opt).Items() {
		if err != nil {
			return "", err
		}
		if strings.EqualFold(cert.Name(), name) || strings.EqualFold(cert.Fingerprint(), name) {
			if meta != nil {
				meta["id"] = cert.Fingerprint()
				meta["name"] = cert.Name()
				meta["source"] = "name"
			}
			return cert.Fingerprint(), nil
		}
	}
	return "", core.NewNameNotFoundError("trusted certificate", name, "trusted certificate not found: %s", name)
}

// GetOptions are the options to get a trusted certificate.
type GetOptions struct {
	// Tenant is the tenant of the certificate. Defaults to the tenant of the client.
	Tenant string `url:"-"`
}

// Get a trusted certificate
func (s *Service) Get(ctx context.Context, fingerprint string, opt GetOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.Execute(ctx, s.getB(fingerprint, opt), jsonmodels.NewTrustedCertificate)
}

func (s *Service) getB(fingerprint string, opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramFingerprint, fingerprint).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTrustedCertificate)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a trusted certificate.
type UpdateOptions struct {
	// Tenant is the tenant of the certificate. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update a trusted certificate
func (s *Service) Update(ctx context.Context, fingerprint string, opt UpdateOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.Execute(ctx, s.updateB(fingerprint, opt), jsonmodels.NewTrustedCertificate)
}

func (s *Service) updateB(fingerprint string, opt UpdateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramFingerprint, fingerprint).
		SetBody(opt.Body).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiTrustedCertificate)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a trusted certificate.
type DeleteOptions struct {
	// Tenant is the tenant of the certificate. Defaults to the tenant of the client.
	Tenant string `url:"-"`
}

// Delete a trusted certificate
func (s *Service) Delete(ctx context.Context, fingerprint string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(fingerprint, opt))
}

func (s *Service) deleteB(fingerprint string, opt DeleteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramFingerprint, fingerprint).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiTrustedCertificate)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

/*
  Proof of Possession
*/

// ProofOptions are the options of [Service.Proof]: the proof of possession
// verification options.
type ProofOptions struct {
	Tenant string `url:"-"`

	// Verification code. If left blank then it will be fetched
	Code string `url:"-"`

	// Path to the private key to use to verify the code
	PrivateKey string `url:"-"`
}

// ProofEndToEndOptions are the options of [Service.ProofEndToEnd]. It has the
// fields of [ProofOptions]; PrivateKey is used to sign the verification code.
type ProofEndToEndOptions ProofOptions

// ProofEndToEnd submits the proof of possession of the certificate with the
// fingerprint. When opt.PrivateKey is set the verification code of the
// certificate is signed with the key (a new code is requested when the current
// one has expired); otherwise opt.Code is sent as it is.
func (s *Service) ProofEndToEnd(ctx context.Context, fingerprint string, opt ProofEndToEndOptions) op.Result[jsonmodels.TrustedCertificate] {
	if opt.PrivateKey != "" {
		key, err := certutil.PrivateKeyFromFile(opt.PrivateKey)
		if err != nil {
			return op.Failed[jsonmodels.TrustedCertificate](fmt.Errorf("failed to get private key. %w", err), false)
		}
		signer, err := certutil.NewSignerFromKey(key)
		if err != nil {
			return op.Failed[jsonmodels.TrustedCertificate](fmt.Errorf("failed to create signer for private key. %w", err), false)
		}

		certResult := s.Get(ctx, fingerprint, GetOptions{Tenant: opt.Tenant})
		if certResult.Err != nil {
			return certResult
		}

		verificationCode := certResult.Data.ProofOfPossessionUnsignedVerificationCode()

		// Request a proof of possession code if the current one has expired
		if time.Now().After(certResult.Data.ProofOfPossessionVerificationCodeUsableUntil()) {
			// regeneration code
			certResult := s.CreateVerificationCode(ctx, fingerprint, CreateVerificationCodeOptions{
				Tenant: opt.Tenant,
			})
			if certResult.Err != nil {
				return certResult
			}
			verificationCode = certResult.Data.ProofOfPossessionUnsignedVerificationCode()
		}

		code, err := signer.SignSHA256([]byte(verificationCode))
		if err != nil {
			return op.Failed[jsonmodels.TrustedCertificate](fmt.Errorf("failed to sign verification code. %w", err), false)
		}

		opt.Code = base64.StdEncoding.EncodeToString(code)
	}
	return s.Proof(ctx, fingerprint, ProofOptions(opt))
}

// Proof submits the proof of possession (opt.Code, the signed verification
// code) of the certificate with the fingerprint.
func (s *Service) Proof(ctx context.Context, fingerprint string, opt ProofOptions) op.Result[jsonmodels.TrustedCertificate] {
	body := &model.ProofOfPossession{
		ProofOfPossessionSignedVerificationCode: opt.Code,
	}
	return httpcore.Execute(ctx, s.proofB(fingerprint, opt, body), jsonmodels.NewTrustedCertificate)
}

func (s *Service) proofB(fingerprint string, opt ProofOptions, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramFingerprint, fingerprint).
		SetBody(body).
		SetContentType(types.MimeTypeApplicationJSON).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiProofOfPossession)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// CreateVerificationCodeOptions are the options of [Service.CreateVerificationCode].
type CreateVerificationCodeOptions struct {
	Tenant string `url:"-"`
}

// CreateVerificationCode generates a verification code for the proof of
// possession operation for the certificate (by a given fingerprint)
func (s *Service) CreateVerificationCode(ctx context.Context, fingerprint string, opt CreateVerificationCodeOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.Execute(ctx, s.createVerificationCodeB(fingerprint, opt), jsonmodels.NewTrustedCertificate)
}

func (s *Service) createVerificationCodeB(fingerprint string, opt CreateVerificationCodeOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramFingerprint, fingerprint).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiGenerateVerificationCode)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ConfirmOptions are the options of [Service.Confirm].
type ConfirmOptions struct {
	Tenant string `url:"-"`
}

// Confirm the proof of possession of an already uploaded certificate (by a given fingerprint) for a specific tenant.
//
// The platform only allows this request for a user with the role
// ROLE_TENANT_MANAGEMENT_ADMIN or ROLE_TENANT_ADMIN of the management tenant, so
// it fails with 403 Forbidden for any other tenant or user. A tenant provides
// the proof of possession of its own certificates with ProofEndToEnd instead.
func (s *Service) Confirm(ctx context.Context, fingerprint string, opt ConfirmOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.Execute(ctx, s.confirmB(fingerprint, opt), jsonmodels.NewTrustedCertificate)
}

func (s *Service) confirmB(fingerprint string, opt ConfirmOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramFingerprint, fingerprint).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetURL(apiProofOfPossessionConfirm)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
