package types

// APIVersion is the version of the document format of a microservice manifest
// (the apiVersion key of cumulocity.json).
type APIVersion string

// The versions of the manifest format.
const (
	APIVersion1 APIVersion = "v1"
	APIVersion2 APIVersion = "v2"
)

// BillingMode is the billing mode of a microservice (the billingMode key of
// its manifest).
type BillingMode string

// The billing modes of a microservice.
const (
	BillingModeResources    BillingMode = "RESOURCES"
	BillingModeSubscription BillingMode = "SUBSCRIPTION"
)

// Isolation is the isolation of a microservice (the isolation key of its
// manifest).
type Isolation string

// The isolations of a microservice.
const (
	IsolationMultiTenant Isolation = "MULTI_TENANT"
	IsolationPerTenant   Isolation = "PER_TENANT"
)

// Scale is the scaling policy of a microservice (the scale key of its
// manifest).
type Scale string

// The scaling policies of a microservice.
const (
	ScaleAuto Scale = "AUTO"
	ScaleNone Scale = "NONE"
)
