package certificaterevocationlist

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var apiCertificateRevocationList = "/tenant/trusted-certificates/settings/crl"

const resultProperty = "crls"

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc: *s,
	}
}

// Service api to interact with the trusted certificates revocation list
// type Service httpcore.Service
type Service struct {
	svc httpcore.Service
}

// GetOptions are the options of [Service.Get].
type GetOptions struct{}

// Download returns the certificate revocation list as raw bytes.
func (s *Service) Download(ctx context.Context, opt GetOptions) op.Result[core.BinaryResponse] {
	return httpcore.ExecuteBinary(ctx, s.getB(opt))
}

func (s *Service) getB(opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetHeader("Accept", types.MimeTypePkixCRL).
		SetURL(apiCertificateRevocationList)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// AddOptions are the options of [Service.Add].
type AddOptions struct {
	// Body is the request body, sent as it is (a map, a json.RawMessage or
	// any value which marshals to a JSON object).
	Body any `url:"-"`
}

// Add certificates to the revocation list. The body (opt.Body) holds the
// revocation list entries.
func (s *Service) Add(ctx context.Context, opt AddOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.createB(opt.Body))
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetBody(body).
		SetURL(apiCertificateRevocationList)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// AddFileOptions are the options to add a CRL list from a file. The file is
// read from FilePath or Reader (see core.UploadFileOptions for the fields).
type AddFileOptions core.UploadFileOptions

// AddFile adds CRL list from file
func (s *Service) AddFile(ctx context.Context, opt AddFileOptions) op.Result[core.NoContent] {
	if err := core.UploadFileOptions(opt).Validate(); err != nil {
		return op.Failed[core.NoContent](err, false)
	}
	return httpcore.ExecuteNoContent(ctx, s.addFileB(core.UploadFileOptions(opt)))
}

func (s *Service) addFileB(opt core.UploadFileOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetMultipartFields(httpcore.NewMultiPartFileFields(opt)...).
		SetURL(apiCertificateRevocationList)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register(newService) }
