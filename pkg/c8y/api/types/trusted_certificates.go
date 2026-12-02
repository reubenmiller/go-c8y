package types

// TrustedCertificateStatus is the status of a trusted certificate.
type TrustedCertificateStatus string

const (
	TrustedCertificateStatusEnabled  TrustedCertificateStatus = "ENABLED"
	TrustedCertificateStatusDisabled TrustedCertificateStatus = "DISABLED"
)
