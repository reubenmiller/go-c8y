package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// TrustedCertificate is the response view of a trusted certificate. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type TrustedCertificate struct {
	jsondoc.Facade
}

// NewTrustedCertificate wraps the JSON document b as a TrustedCertificate.
func NewTrustedCertificate(b []byte) TrustedCertificate {
	return TrustedCertificate{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Fingerprint returns the "fingerprint" property.
func (t TrustedCertificate) Fingerprint() string {
	return t.Get("fingerprint").String()
}

// Name returns the "name" property.
func (t TrustedCertificate) Name() string {
	return t.Get("name").String()
}

// Issuer is the distinguished name of the certificate's issuer.
func (t TrustedCertificate) Issuer() string {
	return t.Get("issuer").String()
}

// Status returns the "status" property.
func (t TrustedCertificate) Status() types.TrustedCertificateStatus {
	return types.TrustedCertificateStatus(t.Get("status").String())
}

// NotAfter returns the "notAfter" property.
func (t TrustedCertificate) NotAfter() time.Time {
	return t.Get("notAfter").Time()
}

// NotBefore returns the "notBefore" property.
func (t TrustedCertificate) NotBefore() time.Time {
	return t.Get("notBefore").Time()
}

// Self returns the "self" property.
func (t TrustedCertificate) Self() string {
	return t.Get("self").String()
}

// ProofOfPossessionUnsignedVerificationCode returns the "proofOfPossessionUnsignedVerificationCode" property.
func (t TrustedCertificate) ProofOfPossessionUnsignedVerificationCode() string {
	return t.Get("proofOfPossessionUnsignedVerificationCode").String()
}

// ProofOfPossessionVerificationCodeUsableUntil returns the "proofOfPossessionVerificationCodeUsableUntil" property.
func (t TrustedCertificate) ProofOfPossessionVerificationCodeUsableUntil() time.Time {
	return t.Get("proofOfPossessionVerificationCodeUsableUntil").Time()
}

// ProofOfPossessionValid returns the "proofOfPossessionValid" property.
func (t TrustedCertificate) ProofOfPossessionValid() bool {
	return t.Get("proofOfPossessionValid").Bool()
}

// TenantCertificateAuthority returns the "tenantCertificateAuthority" property.
func (t TrustedCertificate) TenantCertificateAuthority() bool {
	return t.Get("tenantCertificateAuthority").Bool()
}
