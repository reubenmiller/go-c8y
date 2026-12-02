package types

// TrustedCertificateStatus is the status of a trusted certificate.
type TrustedCertificateStatus string

// The statuses of a trusted certificate.
const (
	TrustedCertificateStatusEnabled  TrustedCertificateStatus = "ENABLED"
	TrustedCertificateStatusDisabled TrustedCertificateStatus = "DISABLED"
)
