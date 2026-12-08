package types

// ApplicationAvailability is the access level of an application for other
// tenants.
type ApplicationAvailability string

// The availability values of an application. The OAS lists MARKET and PRIVATE;
// the platform also takes SHARED as a filter and as a value of an application
// plugin.
const (
	ApplicationAvailabilityMarket  ApplicationAvailability = "MARKET"
	ApplicationAvailabilityPrivate ApplicationAvailability = "PRIVATE"
	ApplicationAvailabilityShared  ApplicationAvailability = "SHARED"
)
