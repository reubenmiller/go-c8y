package users

import (
	"context"
	"net/url"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/devicepermissions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

var (
	apiUsers              = "/user/{tenantId}/users"
	apiUser               = "/user/{tenantId}/users/{id}"
	apiUserTFA            = "/user/{tenantId}/users/{id}/tfa"
	apiUserTOTPRevoke     = "/user/{tenantId}/users/{id}/totpSecret/revoke"
	apiUserGroupsWithUser = "/user/{tenantId}/users/{id}/groups"
	apiUserByName         = "/user/{tenantId}/userByName/{username}"
	apiLogout             = "/user/logout"
	apiLogoutAllUsers     = "/user/logout/{tenantId}/allUsers"
	apiPasswordReset      = "/user/passwordReset"
)

var paramID = "id"
var paramUsername = "username"

// PasswordStrength represents the Cumulocity password-strength classification
// returned by the server and accepted by the password-reset API.
type PasswordStrength string

const (
	PasswordStrengthRed    PasswordStrength = "RED"
	PasswordStrengthYellow PasswordStrength = "YELLOW"
	PasswordStrengthGreen  PasswordStrength = "GREEN"
)

const (
	passwordLower  = "abcdefghijklmnopqrstuvwxyz"
	passwordUpper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	passwordDigits = "0123456789"
)

// CalculatePasswordStrength returns the Cumulocity password-strength level for
// the given password. The classification mirrors the algorithm used by the
// official @c8y/client TypeScript library:
//
//   - GREEN  — all four character classes (lower, upper, digit, symbol) present
//     and length ≥ 8
//   - YELLOW — two or three character classes present and length ≥ 8
//   - RED    — fewer than two character classes OR length < 8
func CalculatePasswordStrength(password string) PasswordStrength {
	if len(password) < 8 {
		return PasswordStrengthRed
	}
	var classes int
	if strings.ContainsAny(password, passwordLower) {
		classes++
	}
	if strings.ContainsAny(password, passwordUpper) {
		classes++
	}
	if strings.ContainsAny(password, passwordDigits) {
		classes++
	}
	for _, c := range password {
		if !strings.ContainsRune(passwordLower+passwordUpper+passwordDigits, c) {
			classes++
			break
		}
	}
	switch {
	case classes >= 4:
		return PasswordStrengthGreen
	case classes >= 2:
		return PasswordStrengthYellow
	default:
		return PasswordStrengthRed
	}
}

const resultProperty = "users"

// newService creates the users service. moService resolves the device
// references of the device permissions.
func newService(s *httpcore.Service, moService *managedobjects.Service) *Service {
	return &Service{
		svc:               *s,
		Current:           servicefactory.New[*currentuser.Service](s),
		DevicePermissions: servicefactory.New1[*devicepermissions.Service](s, moService),
	}
}

// Service provides api to manage users
type Service struct {
	svc httpcore.Service

	// Current is the current-user sub-resource (/user/currentUser). This is
	// the canonical name, matching Tenants.Current and Applications.Current.
	Current *currentuser.Service

	// DevicePermissions is the device permissions sub-resource.
	DevicePermissions *devicepermissions.Service
}

// ListOptions to filter the users by
type ListOptions struct {
	// Defaults to the current tenant
	Tenant string `url:"-"`

	Username string `url:"username,omitempty"`

	Groups []string `url:"groups,omitempty"`

	// Exact username
	Owner string `url:"owner,omitempty"`

	// OnlyDevices If set to "true", result will contain only users created during bootstrap process (starting with "device_"). If flag is absent (or false) the result will not contain "device_" users.
	OnlyDevices bool `url:"onlyDevices,omitempty"`

	// WithSubusersCount if set to "true", then each of returned users will contain additional field "subusersCount" - number of direct subusers (users with corresponding "owner").
	WithSubusersCount bool `url:"withSubusersCount,omitempty"`

	pagination.PaginationOptions
}

// Retrieve all users in the tenant
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[jsonmodels.User] {
	return httpcore.ExecuteCollection(ctx, s.listB(opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewUser)
}

// ListAll returns an iterator for all users
func (s *Service) ListAll(ctx context.Context, opts ListOptions) *pagination.Iterator[jsonmodels.User] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.User] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.List(ctx, o)
		},
		jsonmodels.NewUser,
	)
}

func (s *Service) listB(opt ListOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiUsers)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ByID creates a direct-ID user reference. No resolution is performed;
// the provided id is used as-is in the API call.
func ByID(id string) string { return id }

// ByDeviceUser creates a user reference for the bootstrapped device user account
// that Cumulocity creates during bulk registration. The convention is that devices
// registered with ID "abc123" get a user account named "device_abc123".
func ByDeviceUser(deviceID string) string { return "device_" + deviceID }

// GetOptions are the options to get a user.
type GetOptions struct {
	// Tenant is the tenant of the user. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// WithCertificates includes the user's provisioned (trusted) certificates
	// as provisionedCertificates (serialNumber, notBefore, notAfter).
	// Note: Cumulocity omits the "enabled" field in this response.
	// withCertificates and provisionedCertificates are not in the public core
	// OpenAPI spec; they may change without notice.
	WithCertificates bool `url:"withCertificates,omitempty"`
}

// Get a user. id is the id (the user name) of the user.
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) op.Result[jsonmodels.User] {
	return httpcore.Execute(ctx, s.getB(id, opt), jsonmodels.NewUser)
}

func (s *Service) getB(id string, opt GetOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, id).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

type GetByUsernameOptions struct {
	Username string
	Tenant   string
}

// Get a user by username
func (s *Service) GetByUsername(ctx context.Context, opt GetByUsernameOptions) op.Result[jsonmodels.User] {
	return httpcore.Execute(ctx, s.getByUsernameB(opt), jsonmodels.NewUser)
}

func (s *Service) getByUsernameB(opt GetByUsernameOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUsername, opt.Username).
		SetURL(apiUserByName)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// CreateOptions are the options to create a user.
type CreateOptions struct {
	// Tenant is the tenant of the user. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body is the request body, sent as it is (userName, password, email, ...).
	Body any `url:"-"`
}

// Create a user. The body of the request is opt.Body.
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[jsonmodels.User] {
	return httpcore.Execute(ctx, s.createB(opt), jsonmodels.NewUser)
}

func (s *Service) createB(opt CreateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetBody(opt.Body).
		SetURL(apiUsers)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateOptions are the options to update a user.
type UpdateOptions struct {
	// Tenant is the tenant of the user. Defaults to the tenant of the client.
	Tenant string `url:"-"`

	// Body is the request body, sent as it is.
	Body any `url:"-"`
}

// Update a user. id is the id (the user name) of the user; the body of the
// request is opt.Body.
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[jsonmodels.User] {
	return httpcore.Execute(ctx, s.updateB(id, opt), jsonmodels.NewUser)
}

func (s *Service) updateB(id string, opt UpdateOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, id).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetBody(opt.Body).
		SetURL(apiUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteOptions are the options to delete a user.
type DeleteOptions struct {
	// Tenant is the tenant of the user. Defaults to the tenant of the client.
	Tenant string `url:"-"`
}

// Delete a user. id is the id (the user name) of the user.
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteB(id, opt)).IgnoreNotFound()
}

func (s *Service) deleteB(id string, opt DeleteOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(paramID, id).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetURL(apiUser)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ListGroupsWithUserOptions are the options of [Service.ListGroupsWithUser] and
// [Service.ListAllGroupsWithUser]: they filter the user groups which contain a
// given user.
type ListGroupsWithUserOptions struct {
	// Defaults to the current tenant
	Tenant string `url:"-"`

	UserID string `url:"-"`

	pagination.PaginationOptions
}

// List groups that contain a given user in the tenant
func (s *Service) ListGroupsWithUser(ctx context.Context, opt ListGroupsWithUserOptions) op.Result[jsonmodels.UserGroup] {
	return httpcore.ExecuteCollection(ctx, s.listGroupsWithUserB(opt), "references.#.group", types.ResponseFieldStatistics, jsonmodels.NewUserGroup)
}

// ListAllGroupsWithUser returns an iterator that transparently pages through all
// groups containing the given user.
func (s *Service) ListAllGroupsWithUser(ctx context.Context, opts ListGroupsWithUserOptions) *pagination.Iterator[jsonmodels.UserGroup] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.UserGroup] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.ListGroupsWithUser(ctx, o)
		},
		jsonmodels.NewUserGroup,
	)
}

func (s *Service) listGroupsWithUserB(opt ListGroupsWithUserOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, opt.UserID).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiUserGroupsWithUser)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// UserSelfLink returns the self link for a user reference, suitable for the body
// of an AssignUser (add-user-to-group) call. A value that already looks like a
// user self link (it contains the "/users/" segment) is returned unchanged, so a
// piped user's self passes through; a bare user id/name is turned into its
// canonical self link using the client base URL and the given tenant. An empty
// ref (or empty tenant when one is needed) yields "".
//
// A user's self link is deterministic from its id (a user id equals its
// userName) and tenant, so this needs no network round-trip and works under
// dry-run. The user-name segment is percent-encoded the way Cumulocity stores it
// (e.g. "@" -> "%40").
func (s *Service) UserSelfLink(tenant, ref string) string {
	if ref == "" {
		return ""
	}
	if strings.Contains(ref, "/users/") {
		return ref
	}
	if tenant == "" {
		return ""
	}
	path := strings.ReplaceAll(apiUsers, "{"+core.PathParamTenantID+"}", tenant)
	return strings.TrimRight(s.svc.Client.BaseURL(), "/") + path + "/" + url.QueryEscape(ref)
}

// UserID returns the user id (which equals the user name in Cumulocity) for a
// user reference, suitable for the {id} path segment of an unassign call. It
// accepts the forms the CLI may supply: a bare id/name (returned unchanged), a
// self link (".../users/<id>", reduced to its last segment, percent-decoded), or
// a user / user-reference document (the embedded user id or name is used). An
// empty ref yields "". Like UserSelfLink this needs no network round-trip.
func (s *Service) UserID(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "{") {
		doc := jsondoc.New([]byte(ref))
		for _, p := range []string{"id", "userName", "user.id", "user.userName"} {
			if v := doc.Get(p).String(); v != "" {
				return v
			}
		}
		return ref
	}
	if i := strings.LastIndex(ref, "/users/"); i >= 0 {
		seg := strings.Trim(ref[i+len("/users/"):], "/")
		if dec, err := url.PathUnescape(seg); err == nil {
			return dec
		}
		return seg
	}
	return ref
}

// LogoutOptions are the options of [Service.Logout]. It has no fields yet.
type LogoutOptions struct{}

// Logout terminates the current user's session and invalidates platform access tokens.
// Requires an active cookie-based or OAI-Secure session.
func (s *Service) Logout(ctx context.Context, opt LogoutOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.logoutB())
}

func (s *Service) logoutB() *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetURL(apiLogout)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// LogoutAllUsersOptions are the options of [Service.LogoutAllUsers]. It has no
// fields yet.
type LogoutAllUsersOptions struct{}

// LogoutAllUsers terminates all token-based sessions for every user in the given tenant.
// Requires ROLE_USER_MANAGEMENT_ADMIN and must be the current tenant.
func (s *Service) LogoutAllUsers(ctx context.Context, tenantID string, opt LogoutAllUsersOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.logoutAllUsersB(tenantID))
}

func (s *Service) logoutAllUsersB(tenantID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetPathParam(core.PathParamTenantID, tenantID).
		SetURL(apiLogoutAllUsers)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ResetPasswordOptions contains the data needed for a token-based forced
// password reset triggered during login (when the server returns a 401 with a
// non-empty "passwordresettoken" response header).
type ResetPasswordOptions struct {
	// Tenant is the tenant ID the user belongs to.
	// When empty the server infers it from the request domain.
	Tenant string `url:"tenantId,omitempty" json:"-"`

	// Token is the one-time reset token from the 401 "passwordresettoken" header.
	Token string `json:"token"`

	// Email is the user's email / login name (the value typed in the login form).
	Email string `json:"email"`

	// NewPassword is the replacement password chosen by the user.
	NewPassword string `json:"newPassword"`

	// PasswordStrength indicates the complexity of NewPassword. Use CalculatePasswordStrength
	// to derive this value; the server still requires it even though it is
	// deprecated in the upstream TypeScript client library.
	PasswordStrength PasswordStrength `json:"passwordStrength"`
}

// ResetPassword performs a token-based forced password reset.
// This is called during login when the server returns a 401 with a
// "passwordresettoken" response header, signalling that the user must change
// their password before they can proceed.
func (s *Service) ResetPassword(ctx context.Context, opt ResetPasswordOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.resetPasswordB(opt))
}

func (s *Service) resetPasswordB(opt ResetPasswordOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetBody(opt).
		SetURL(apiPasswordReset)
	return httpcore.NewTryRequest(s.svc.Client, req).WithNoAuth()
}

// GetTFAOptions are the options of [Service.GetTFA].
type GetTFAOptions struct {
	// Tenant defaults to the current context tenant.
	Tenant string `url:"-"`
}

// GetTFA retrieves the two-factor authentication settings for a specific user.
// Leave Tenant empty to use the current context tenant.
func (s *Service) GetTFA(ctx context.Context, id string, opt GetTFAOptions) op.Result[jsonmodels.UserTFA] {
	return httpcore.Execute(ctx, s.getTFAB(id, opt), jsonmodels.NewUserTFA)
}

func (s *Service) getTFAB(id string, opt GetTFAOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, id).
		SetURL(apiUserTFA)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// RevokeTOTPSecretOptions are the options of [Service.RevokeTOTPSecret].
type RevokeTOTPSecretOptions struct {
	// Tenant defaults to the current context tenant.
	Tenant string `url:"-"`
}

// RevokeTOTPSecret revokes (deletes) a user's TOTP (two-factor authentication)
// secret, forcing them to set up TFA again on next login. This is used by an
// administrator when a user loses their TFA configuration or it is compromised.
// Leave Tenant empty to use the current context tenant. A 204 No Content
// response indicates success.
func (s *Service) RevokeTOTPSecret(ctx context.Context, id string, opt RevokeTOTPSecretOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.revokeTOTPSecretB(id, opt))
}

func (s *Service) revokeTOTPSecretB(id string, opt RevokeTOTPSecretOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramID, id).
		SetURL(apiUserTOTPRevoke)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register1(newService) }
