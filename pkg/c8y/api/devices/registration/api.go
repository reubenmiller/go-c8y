package registration

import (
	"context"
	"errors"
	"time"

	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/bodydoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/password"
	"resty.dev/v3"
)

var apiDeviceRequests = "/devicecontrol/newDeviceRequests"
var apiDeviceRequest = "/devicecontrol/newDeviceRequests/{id}"
var apiBulkDeviceRequests = "/devicecontrol/bulkNewDeviceRequests"

var apiDeviceCredentials = "/devicecontrol/deviceCredentials"

var paramID = "id"

const resultProperty = "newDeviceRequests"

// Service provides api to get/set/delete device requests in Cumulocity
type Service struct {
	svc      httpcore.Service
	groups   *devicegroups.Service
	identity *identity.Service
}

func newService(common *httpcore.Service) *Service {
	return &Service{svc: *common, groups: servicefactory.New[*devicegroups.Service](common), identity: servicefactory.New[*identity.Service](common)}
}

// ListOptions to list the device requests
type ListOptions struct {
	pagination.PaginationOptions
}

// List returns all device requests
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.DeviceRequest] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewDeviceRequest)
}

// ListAll returns an iterator over all device requests, following pagination.
func (s *Service) ListAll(ctx context.Context, opt ListOptions) *pagination.Iterator[jsonmodels.DeviceRequest] {
	return pagination.Paginate(
		ctx,
		opt.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.DeviceRequest] {
			o := opt
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewDeviceRequest,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiDeviceRequests)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// GetOptions are the options to get a device request. It has no fields yet.
type GetOptions struct{}

// Get retrieves a device request
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.DeviceRequest] {
	return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewDeviceRequest)
}

func (s *Service) getB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, id).
		SetURL(apiDeviceRequest)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create a device request.
type CreateOptions struct {
	// Body is the request body, sent as it is (a map, a json.RawMessage). The
	// typed fields which are set are written over it. A device group reference
	// in "groupId" which is not an id (for example "name:My Group") is
	// resolved to the group id. Without a Body the typed fields are the
	// request body.
	Body any `json:"-"`

	// External ID of the device
	ID string `json:"id,omitempty"`

	// ID of the group to which the device will be assigned
	GroupID string `json:"groupId,omitempty"`

	// Type of the device
	Type string `json:"type,omitempty"`

	// When creating a new device enrollment request this field is treated as device's one time password (OTP)
	EnrollmentToken string `json:"enrollmentToken,omitempty"`
}

// Create creates a new device request. With opt.Body, the request body is the
// body with the typed fields written over it, and a device group reference in
// "groupId" that is not an id (e.g. "My Group") is resolved to the group id
// first.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.DeviceRequest] {
	var body any = opt
	if opt.Body != nil {
		var err error
		body, err = bodydoc.Apply(opt.Body, []bodydoc.Value{
			{Path: "id", Value: opt.ID},
			{Path: "groupId", Value: opt.GroupID},
			{Path: "type", Value: opt.Type},
			{Path: "enrollmentToken", Value: opt.EnrollmentToken},
		}, nil)
		if err == nil {
			body, err = source.ResolveBodyRefs(ctx, body, func(ctx context.Context, ref string) (string, error) {
				return s.groups.ResolveID(ctxhelpers.ResolutionContext(ctx), ref, nil)
			}, "groupId")
		}
		if err != nil {
			return httpcore.FailedBefore[jsonmodels.DeviceRequest](err)
		}
	}
	return httpcore.Execute(ctx, s.createB(body), jsonmodels.NewDeviceRequest)
}

func (s *Service) createB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeNewDeviceRequest).
		SetBody(body).
		SetURL(apiDeviceRequests)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a device request.
type UpdateOptions struct {
	// Body is the request body, sent as it is (a map, a json.RawMessage). The
	// typed fields which are set are written over it. Without a Body the typed
	// fields are the request body.
	Body any `json:"-"`

	// Status of this new device request
	Status types.DeviceRequestStatus `json:"status,omitempty"`

	// When accepting a device request, the security token is verified against the token submitted
	// by the device when requesting credentials. See Security token policy for details on configuration.
	// See Create device credentials for details on creating token for device registration.
	// securityToken parameter can be added only when submitting ACCEPTED status.
	SecurityToken string `json:"securityToken,omitempty"`

	// When creating a new device enrollment request this field is treated as device's one time password (OTP)
	EnrollmentToken string `json:"enrollmentToken,omitempty"`
}

// Update a specific new device request (by a given ID). You can only update its status
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.DeviceRequest] {
	var body any = opt
	if opt.Body != nil {
		var err error
		body, err = bodydoc.Apply(opt.Body, []bodydoc.Value{
			{Path: "status", Value: opt.Status},
			{Path: "securityToken", Value: opt.SecurityToken},
			{Path: "enrollmentToken", Value: opt.EnrollmentToken},
		}, nil)
		if err != nil {
			return op.Failed[jsonmodels.DeviceRequest](err, false)
		}
	}
	return httpcore.Execute(ctx, s.updateB(id, body), jsonmodels.NewDeviceRequest)
}

func (s *Service) updateB(id string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetPathParam(paramID, id).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeNewDeviceRequest).
		SetBody(body).
		SetURL(apiDeviceRequest)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a device request. It has no fields yet.
type DeleteOptions struct{}

// Delete removes a device request
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id))
}

func (s *Service) deleteB(id string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, id).
		SetURL(apiDeviceRequest)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

/*
* Device Credentials
 */

// CreateCredentialsOptions are the options to request device credentials. The
// external ID of the device is a parameter of [Service.CreateCredentials].
type CreateCredentialsOptions struct {
	// Body is the request body, sent as it is (a map, a json.RawMessage). The
	// typed fields which are set (and the external ID of the device) are
	// written over it. Without a Body they are the request body.
	Body any `json:"-"`

	// Security token which is required and verified against during device request acceptance.
	// See Security token policy for more details on configuration. See Update specific new device
	// request status for details on submitting token upon device acceptance.
	SecurityToken string `json:"securityToken,omitempty"`
}

// CreateCredentials requests device credentials for a device that does not yet
// have credentials. It posts to the device-credentials endpoint, which is
// distinct from the new-device-requests endpoint used by Create. The id is the
// external ID of the device.
func (s *Service) CreateCredentials(ctx context.Context, id string, opt CreateCredentialsOptions) op.Result[jsonmodels.DeviceCredentials] {
	var body any = credentialsRequest{ID: id, SecurityToken: opt.SecurityToken}
	if opt.Body != nil {
		var err error
		body, err = bodydoc.Apply(opt.Body, []bodydoc.Value{
			{Path: "id", Value: id},
			{Path: "securityToken", Value: opt.SecurityToken},
		}, nil)
		if err != nil {
			return op.Failed[jsonmodels.DeviceCredentials](err, false)
		}
	}
	return httpcore.Execute(ctx, s.createCredentialsB(body), jsonmodels.NewDeviceCredentials)
}

// credentialsRequest is the body of the request for device credentials, when
// the options have no Body.
type credentialsRequest struct {
	ID            string `json:"id,omitempty"`
	SecurityToken string `json:"securityToken,omitempty"`
}

func (s *Service) createCredentialsB(body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetContentType(types.MimeTypeDeviceCredentials).
		SetBody(body).
		SetURL(apiDeviceCredentials)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// PollNewDeviceRequest continuously polls a device request for a specified id at defined intervals. The func will wait until the device request has been set to ACCEPTED.
// If the device request does not reach the ACCEPTED state in the defined timeout period, then an error will be returned.
func (s *Service) PollNewDeviceRequest(ctx context.Context, id string, interval time.Duration, timeout time.Duration) (<-chan struct{}, <-chan error) {
	ticker := time.NewTicker(interval)
	timeoutTimer := time.NewTimer(timeout)

	done := make(chan struct{})
	err := make(chan error)

	go func() {
		defer func() {
			ticker.Stop()
			timeoutTimer.Stop()
		}()
		for {
			select {
			case <-ctx.Done():
				err <- ctx.Err()
				return

			case <-ticker.C:
				s.svc.Log().Info("Polling for device request")
				result := s.Get(ctx, id, GetOptions{})
				if result.Err != nil {
					continue
				}
				if result.Data.Status() == types.DeviceRequestStatusPendingAccepted {
					done <- struct{}{}
				}

			case <-timeoutTimer.C:
				err <- errors.New("timeout waiting for device request to reach ACCEPTED state")
				return
			}
		}
	}()

	return done, err
}

// CreateBulkOptions are the options to register devices in bulk. The CSV file
// is read from FilePath or Reader (see core.UploadFileOptions for the fields).
type CreateBulkOptions core.UploadFileOptions

/*
* Bulk Registration
 */

// CreateBulk registers several devices in one request. The file is a CSV
// file with a header row and one row per device (see the Cumulocity bulk
// registration documentation for the columns). It is sent as the only part of
// the multipart request; Name and ContentType name the part. Rows that fail
// are listed in the result's FailedCreationList, the request itself succeeds.
func (s *Service) CreateBulk(ctx context.Context, opt CreateBulkOptions) op.Result[jsonmodels.BulkNewDeviceRequests] {
	if err := core.UploadFileOptions(opt).Validate(); err != nil {
		return op.Failed[jsonmodels.BulkNewDeviceRequests](err, false)
	}
	return httpcore.Execute(ctx, s.createBulkB(core.UploadFileOptions(opt)), jsonmodels.NewBulkNewDeviceRequests)
}

// createBulkB builds the request of CreateBulk. A bulk registration is a
// multipart request, which the HTTP client cannot send again. It closes the file of FilePath after the first
// attempt and cannot rewind a form field or a reader without Seek, so a retry
// would fail with a seek error instead of the error of the response. The two
// builders below send the request once; a 429 or a 503 with Retry-After still
// gives a Retryable result (design.md D8 of paging-and-composite-correctness,
// implementation note).
func (s *Service) createBulkB(opt core.UploadFileOptions) *httpcore.TryRequest {
	// The endpoint takes only the file, without the "object" metadata part
	// that binary uploads carry.
	file := httpcore.NewMultiPartFileFields(opt)[0]
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetMultipartFields(file).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetRetryCount(0). // a multipart request is sent once, see createBulkB
		SetURL(apiBulkDeviceRequests)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// createBulkFieldB builds the bulk registration request of Register: the CSV
// is the plain "file" form field, without a file name and a content type (the
// request go-c8y-cli v2 sent). The platform reads the part by its name.
func (s *Service) createBulkFieldB(csv []byte) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetMultipartFields(&resty.MultipartField{Name: "file", Values: []string{string(csv)}}).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetRetryCount(0). // a multipart request is sent once, see createBulkB
		SetURL(apiBulkDeviceRequests)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// GeneratePassword generates a device password with the recommended password length by default
// and uses symbols which are compatible with the Bulk Registration API.
func (s *Service) GeneratePassword(opts ...password.PasswordOption) (string, error) {
	defaults := []password.PasswordOption{
		// enforce min/max that the api supports
		password.WithLengthConstraints(8, 32),

		// use max length
		password.WithLength(32),

		// use all available symbols to increase complexity
		password.WithSymbols(2),
	}
	defaults = append(defaults, opts...)
	return password.NewRandomPassword(defaults...)
}

func init() { servicefactory.Register(newService) }
