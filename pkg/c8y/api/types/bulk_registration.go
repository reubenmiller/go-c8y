package types

// BulkRegistrationAuthType is the authorization type of a record of a bulk
// device registration.
type BulkRegistrationAuthType string

const (
	// BulkRegistrationAuthTypeBasic is Basic Authorization.
	BulkRegistrationAuthTypeBasic BulkRegistrationAuthType = "BASIC"

	// BulkRegistrationAuthTypeCertificates is Certificate Authorization.
	BulkRegistrationAuthTypeCertificates BulkRegistrationAuthType = "CERTIFICATES"
)
