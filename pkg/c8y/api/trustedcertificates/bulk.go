package trustedcertificates

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

// apiTrustedCertificatesBulk uploads several trusted certificates at once.
var apiTrustedCertificatesBulk = "/tenant/tenants/{tenantId}/trusted-certificates/bulk"

// CreateBulkOptions are the options of [Service.CreateBulk].
type CreateBulkOptions struct {
	// Tenant defaults to the client's tenant.
	Tenant string `url:"-"`

	// Body is the request body, sent as it is: {"certificates": [...]}, each
	// entry like the body of Create.
	Body any `url:"-"`
}

// CreateBulk uploads several trusted certificates in one request. The body
// (opt.Body) is {"certificates": [...]}, each entry like the body of Create.
func (s *Service) CreateBulk(ctx context.Context, opt CreateBulkOptions) op.Result[jsonmodels.TrustedCertificate] {
	return httpcore.ExecuteCollection(ctx, s.createBulkB(opt), "certificates", "", jsonmodels.NewTrustedCertificate)
}

func (s *Service) createBulkB(opt CreateBulkOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(opt.Body).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetRetryCount(0). // a bulk request is never sent again
		SetURL(apiTrustedCertificatesBulk)
	return httpcore.NewTryRequest(s.svc.Client, req)
}
