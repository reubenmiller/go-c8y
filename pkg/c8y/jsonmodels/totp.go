package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// TOTPSecret represents the response from the TOTP secret generation endpoint.
type TOTPSecret struct {
	jsondoc.JSONDoc
}

// NewTOTPSecret wraps the JSON document b as a TOTPSecret.
func NewTOTPSecret(b []byte) TOTPSecret {
	return TOTPSecret{jsondoc.New(b)}
}

// SecretQRURL returns the URL of the QR code image for scanning with an authenticator app.
func (t TOTPSecret) SecretQRURL() string {
	return t.Get("secretQrUrl").String()
}

// RawSecret returns the raw TOTP secret string for manual entry into an authenticator app.
func (t TOTPSecret) RawSecret() string {
	return t.Get("rawSecret").String()
}

// IsActive reports whether TOTP two-factor authentication is active (from
// GET /user/currentUser/totpSecret/activity).
func (t TOTPSecret) IsActive() bool {
	return t.Get("isActive").Bool()
}
