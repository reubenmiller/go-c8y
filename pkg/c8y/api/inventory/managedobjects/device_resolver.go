package managedobjects

import (
	"context"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/refpart"
)

// ByID returns a direct-ID reference. No resolution is performed; the
// provided id is used as-is in the API call.
//
// A reference is a plain string: an id, or a resolver form ("name:",
// "ext:<type>:<id>", "query:" or a prefix added with RegisterResolver). The
// By* functions build the forms, for example:
//
//	byName := managedobjects.ByName("myDevice")
//	byExternalID := managedobjects.ByExternalID("c8y_Serial", "ABC123")
//	byID := device.ID()
func ByID(id string) string { return id }

// ByName returns a reference resolved by managed-object name.
// Supports wildcard patterns using "*".
//
// Names are not unique in the inventory. By default (api.NameLookupStrict) a
// name which matches more than one managed object fails with an error for
// which api.IsAmbiguous is true, and the error lists the ids of the first two
// matches. Set ClientOptions.NameLookup or api.WithNameLookup to
// api.NameLookupFirstMatch to take the first match (the oldest object).
func ByName(name string) string { return "name:" + name }

// ByExternalID returns a reference resolved by external ID.
// externalType is e.g. "c8y_Serial"; externalID is the value.
func ByExternalID(externalType, externalID string) string {
	return "ext:" + refpart.Escape(externalType) + ":" + externalID
}

// ByQuery returns a reference resolved by an inventory query.
// The query has to match one object: a query which matches more than one fails
// with an error for which api.IsAmbiguous is true, in both modes of
// ClientOptions.NameLookup.
func ByQuery(query string) string { return "query:" + query }

// SchemeDeviceName is the scheme of a reference to a device by its name.
const SchemeDeviceName = "devicename"

// ByDeviceName returns a reference resolved by the name of a device: unlike
// ByName, only managed objects with the c8y_IsDevice fragment match, so that a
// group, a software item or a building with the same name is never taken.
// Supports wildcard patterns using "*".
func ByDeviceName(name string) string { return SchemeDeviceName + ":" + name }

// SchemeDeviceExternalID is the scheme of a reference to a device by an external id.
const SchemeDeviceExternalID = "deviceext"

// ByDeviceExternalID returns a reference resolved by an external id: unlike
// ByExternalID, the managed object has to have the c8y_IsDevice fragment. An
// external id of another object fails with a [core.WrongKindError]. The check
// reads the object, which is one more request.
func ByDeviceExternalID(externalType, externalID string) string {
	return SchemeDeviceExternalID + ":" + refpart.Escape(externalType) + ":" + externalID
}

// SchemeDeviceQuery is the scheme of a reference to a device by an inventory query.
const SchemeDeviceQuery = "devicequery"

// ByDeviceQuery returns a reference resolved by an inventory query which only
// matches devices. The query has to match one device (see ByQuery).
func ByDeviceQuery(query string) string { return SchemeDeviceQuery + ":" + query }

// DeviceResolver provides device/managed object resolution capabilities for other services.
// This allows measurements, operations, events, and alarms to resolve device references
// using the same patterns as the managed objects service.
//
// Usage:
//
//	resolver := managedobjects.NewDeviceResolver(moService)
//	id, err := resolver.ResolveID(ctx, "name:myDevice", nil)
type DeviceResolver struct {
	moService *Service
}

// NewDeviceResolver creates a new device resolver that uses the managed objects service
// for resolution. This allows other services (measurements, operations, events, alarms)
// to resolve device references using managed object patterns.
func NewDeviceResolver(moService *Service) *DeviceResolver {
	return &DeviceResolver{
		moService: moService,
	}
}

// ResolveID resolves a reference that may contain a resolver scheme.
// Supports all managed object resolver patterns:
//   - "12345" -> "12345" (direct ID)
//   - "name:deviceName" -> "<id>" (lookup by name)
//   - "ext:c8y_Serial:ABC123" -> "<id>" (lookup by external ID)
//   - "query:type eq 'c8y_Device'" -> "<id>" (lookup by inventory query)
//
// If meta is not nil, it will be populated with metadata about the resolution.
func (r *DeviceResolver) ResolveID(ctx context.Context, ref string, meta map[string]any) (string, error) {
	if r.moService == nil {
		return "", fmt.Errorf("managed objects service not configured")
	}
	return r.moService.ResolveID(ctx, ref, meta)
}

// ByID returns a direct ID reference (no lookup needed).
func (r *DeviceResolver) ByID(id string) string {
	if r.moService == nil {
		return id
	}
	return r.moService.ByID(id)
}

// ByName creates a name-based lookup reference.
// Supports wildcard patterns using "*".
func (r *DeviceResolver) ByName(name string) string {
	if r.moService == nil {
		return fmt.Sprintf("name:%s", name)
	}
	return r.moService.ByName(name)
}

// ByExternalID creates an external ID-based lookup reference.
func (r *DeviceResolver) ByExternalID(externalType, externalID string) string {
	if r.moService == nil {
		return fmt.Sprintf("ext:%s:%s", externalType, externalID)
	}
	return r.moService.ByExternalID(externalType, externalID)
}

// ByQuery creates a query-based lookup reference.
// The query should return exactly one result.
func (r *DeviceResolver) ByQuery(query string) string {
	if r.moService == nil {
		return fmt.Sprintf("query:%s", query)
	}
	return r.moService.ByQuery(query)
}

// RegisterResolver allows registering custom ID resolvers
// Example: RegisterResolver("custom", myResolver)
// Then use: ResolveID(ctx, "custom:value")
func (r *DeviceResolver) RegisterResolver(scheme string, resolver source.Resolver) {
	if r.moService != nil {
		r.moService.RegisterResolver(scheme, resolver)
	}
}
