package authentication

import (
	"fmt"
	"strings"
)

// AuthOptions holds the credentials a client may authenticate with (username and
// password, a token, or a client certificate) and the authentication types it
// tries, in order.
type AuthOptions struct {
	// Username / Password Auth
	Tenant   string
	Username string
	Password string

	// Token Auth
	Token string

	// Client Certificate Auth
	// Certificate key file path or contents
	CertificateKey string

	// Certificate public file path or contents
	Certificate string

	// CertificateTransport selects how Certificate is exchanged for a token:
	// HTTPS for RSA keys, mTLS (port 8443) for others, by default. See
	// CertificateTransport.
	CertificateTransport CertificateTransport

	// Auth preference (to control which credentials are used when more than 1 value is provided)
	AuthType []AuthType

	// TokenSource is an optional bearer-token provider.
	// When set it takes precedence over the static Token field and enables
	// automatic token renewal. Provide this for external OAuth2 providers
	// (e.g. client credentials, authorization code, or device flow with refresh).
	// For username/password and device-certificate authentication the client
	// creates an internal TokenSource automatically — you do not need to set this.
	TokenSource TokenSource

	// DisableAutoLogin stops the client from signing in by itself with
	// Username and Password, or with the certificate. No token is requested
	// before a request, and none after a 401: the credentials are sent as they
	// are (the Token when there is one, otherwise Basic auth). The Login method of the client
	// still signs in when you call it, and a TokenSource which you set is still
	// used. Use it for a program which must not send the password, for example
	// because repeated logins with an old password can lock the account.
	DisableAutoLogin bool
}

// GetAuthTypes returns the authentication types to try, in order. It returns a
// single AuthTypeUnset when none is set, so that the caller picks a default.
func (a *AuthOptions) GetAuthTypes() []AuthType {
	if len(a.AuthType) > 0 {
		return a.AuthType
	}
	return []AuthType{AuthTypeUnset}
}

// AuthType request authorization type
type AuthType int

const (
	// AuthTypeUnset no auth type set
	AuthTypeUnset AuthType = 0

	// AuthTypeNone don't use an Authorization
	AuthTypeNone AuthType = 1

	// AuthTypeBasic Basic Authorization
	AuthTypeBasic AuthType = 2

	// AuthTypeBearer Bearer Authorization
	AuthTypeBearer AuthType = 3
)

// String returns the name of the authentication type in upper case (BASIC,
// BEARER, NONE, UNSET), or UNKNOWN for a value that is not declared.
func (a AuthType) String() string {
	switch a {
	case AuthTypeUnset:
		return "UNSET"
	case AuthTypeNone:
		return "NONE"
	case AuthTypeBasic:
		return "BASIC"
	case AuthTypeBearer:
		return "BEARER"
	}
	return "UNKNOWN"
}

// JoinTenantUser returns the username in the "{tenant}/{username}" form which
// the platform expects for basic authentication. It returns the user unchanged
// when the tenant is empty.
func JoinTenantUser(tenant string, user string) string {
	if tenant != "" {
		return fmt.Sprintf("%s/%s", tenant, user)
	}
	return user
}

// SplitTenantUser splits a Cumulocity username in the "{tenant}/{username}"
// format into its tenant and username parts. When the value contains no tenant
// prefix the tenant is returned empty.
func SplitTenantUser(value string) (tenant string, user string) {
	if before, after, found := strings.Cut(value, "/"); found {
		return before, after
	}
	return "", value
}
