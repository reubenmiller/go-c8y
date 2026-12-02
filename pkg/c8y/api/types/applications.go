package types

// ApplicationType is the type of an application.
type ApplicationType string

const (
	ApplicationTypeMicroservice ApplicationType = "MICROSERVICE"
	ApplicationTypeHosted       ApplicationType = "HOSTED"
	ApplicationTypeExternal     ApplicationType = "EXTERNAL"
)
