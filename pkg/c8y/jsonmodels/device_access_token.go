package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// DeviceAccessToken is the response view of a device access token. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type DeviceAccessToken struct {
	jsondoc.JSONDoc
}

// NewDeviceAccessToken wraps the JSON document b as a DeviceAccessToken.
func NewDeviceAccessToken(b []byte) DeviceAccessToken {
	return DeviceAccessToken{jsondoc.New(b)}
}

// AccessToken returns the device access token
func (t DeviceAccessToken) AccessToken() string {
	return t.Get("accessToken").String()
}

// RefreshToken returns the refresh token
func (t DeviceAccessToken) RefreshToken() string {
	return t.Get("refreshToken").String()
}

// GetXSRFToken returns the XSRF token claim of the access token, or an empty string when the token cannot be parsed.
func (t DeviceAccessToken) GetXSRFToken() (value string) {
	if claim, err := authentication.ParseToken(t.AccessToken()); err == nil {
		value = claim.XSRFToken
	}
	return
}

// GetUsername returns the user claim of the access token, or an empty string when the token cannot be parsed.
func (t DeviceAccessToken) GetUsername() (value string) {
	if claim, err := authentication.ParseToken(t.AccessToken()); err == nil {
		value = claim.User
	}
	return
}
