package types

// ApplicationType is the type of an application.
type ApplicationType string

// The types of an application.
const (
	ApplicationTypeMicroservice ApplicationType = "MICROSERVICE"
	ApplicationTypeHosted       ApplicationType = "HOSTED"
	ApplicationTypeExternal     ApplicationType = "EXTERNAL"
)
