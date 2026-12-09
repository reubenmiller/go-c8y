# Device Resolver Pattern

> **Part of:** [API_DESIGN.md](./API_DESIGN.md) - Cumulocity Go SDK v2  
> **Context:** This document describes the device resolver architecture that enables flexible device reference resolution across services.

## Summary

The device resolver pattern provides a consistent, reusable way for services to resolve device/managed object references. This pattern is used by measurements, operations, events, and alarms services.

**Use this when:** Implementing or using services that need to reference devices/managed objects through various identifiers (name, external ID, query, etc.).

## Architecture

### Core Components

1. **`managedobjects.deviceResolver`** - Reusable resolver that wraps managed objects service
2. **Service Integration** - Services hold an unexported `deviceResolver` field for consistent device resolution
3. **String-Based Resolution** - All services use the same resolver string formats

### Resolution Formats

All services support these resolver formats for device references:

```go
// Direct ID (no lookup)
"12345"

// Name-based lookup (with wildcard support)
"name:deviceName"
"name:device*"

// External ID lookup
"ext:c8y_Serial:ABC123"
"ext:c8y_IMEI:123456789"

// Query-based lookup (inventory query)
"query:type eq 'c8y_Device'"
"query:name eq 'device01' and type eq 'c8y_Device'"
```

## Implementation Pattern

### For Measurements (Already Implemented)

```go
// not Go
// Service struct
type Service struct {
    svc httpcore.Service
    deviceResolver *managedobjects.deviceResolver
}

// newService with device resolver (the constructor is not exported)
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
    return &Service{
        svc:        *common,
        deviceResolver: managedobjects.NewDeviceResolver(moService),
    }
}

// ListOptions with Source field
type ListOptions struct {
    Source string `url:"source,omitempty"` // Supports resolver strings
    // ... other fields
}

// List method with resolution
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[T] {
    if opt.Source != "" && s.deviceResolver != nil {
        resolutionCtx := ctx
        if ctxhelpers.IsDeferredExecution(ctx) {
            resolutionCtx = context.Background()
        }

        resolvedID, err := s.deviceResolver.ResolveID(resolutionCtx, opt.Source, nil)
        if err != nil {
            return op.Failed[T](err, true)
        }
        opt.Source = resolvedID
    }
    // ... continue with request
}
```

### For Operations (To Be Implemented)

```go
// not Go
// Service struct - add deviceResolver
type Service struct {
    svc httpcore.Service
    deviceResolver *managedobjects.deviceResolver
}

// Update newService
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
    return &Service{
        svc:        *common,
        deviceResolver: managedobjects.NewDeviceResolver(moService),
    }
}

// ListOptions - add resolver support to Device field
type ListOptions struct {
    Device string `url:"device,omitempty"` // Supports resolver strings
    // ... other fields
}

// Update List method to resolve Device field
// Same pattern as measurements
```

### For Events (To Be Implemented)

```go
// not Go
// Service struct - add deviceResolver
type Service struct {
    svc httpcore.Service
    deviceResolver *managedobjects.deviceResolver
}

// Update newService
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
    return &Service{
        svc:        *common,
        deviceResolver: managedobjects.NewDeviceResolver(moService),
    }
}

// ListOptions - add resolver support to Source field
type ListOptions struct {
    Source string `url:"source,omitempty"` // Supports resolver strings
    // ... other fields
}

// Update List method to resolve Source field
// Same pattern as measurements
```

### For Alarms (To Be Implemented)

```go
// not Go
// Service struct - add deviceResolver  
type Service struct {
    svc httpcore.Service
    deviceResolver *managedobjects.deviceResolver
}

// Update newService
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
    return &Service{
        svc:        *common,
        deviceResolver: managedobjects.NewDeviceResolver(moService),
    }
}

// ListOptions - add resolver support to Source field
type ListOptions struct {
    Source string `url:"source,omitempty"` // Supports resolver strings
    // ... other fields
}

// Update List method to resolve Source field
// Same pattern as measurements
```

## Usage Examples

### Programmatic Usage

```go
// Using the package functions
opts := measurements.ListOptions{
    Source: managedobjects.ByName("device01"),
}

// Using ByExternalID
opts := measurements.ListOptions{
    Source: managedobjects.ByExternalID("c8y_Serial", "ABC123"),
}

// Using ByQuery
opts := measurements.ListOptions{
    Source: managedobjects.ByQuery("type eq 'c8y_Device'"),
}
```

### String-Based Usage (e.g., from CLI)

```go
// User passes resolver string directly
opts := measurements.ListOptions{
    Source: "name:device01",
}

opts := measurements.ListOptions{
    Source: "ext:c8y_Serial:ABC123",
}

opts := measurements.ListOptions{
    Source: "query:type eq 'c8y_Device'",
}
```

## Benefits

1. **Consistency** - All services use the same resolution patterns
2. **Reusability** - DeviceResolver is created once, used by multiple services
3. **Flexibility** - Supports multiple resolution strategies
4. **String-Based** - Easy to pass resolver strings from CLI or config
5. **Deferred Execution Support** - Properly handles deferred contexts
6. **Wildcard Support** - Name lookups support wildcard patterns
7. **Metadata** - Resolution provides rich metadata about matched devices

## Client Initialization

Services must be initialized in the correct order:

```go
// In client.go initialization (each package registers its unexported
// constructor with internal/servicefactory in an init function)
c.ManagedObjects = servicefactory.New[*managedobjects.Service](&c.common)

// Services that use device resolver must be initialized AFTER ManagedObjects
c.Measurements = servicefactory.New1[*measurements.Service](&c.common, c.ManagedObjects)
c.Operations = servicefactory.New1[*operations.Service](&c.common, c.ManagedObjects)
c.Events = servicefactory.New1[*events.Service](&c.common, c.ManagedObjects)
c.Alarms = servicefactory.New1[*alarms.Service](&c.common, c.ManagedObjects)
```

## Testing

Tests verify all resolution patterns work correctly:

```go
// not Go
func Test_Service_DeviceResolver_ByName(t *testing.T) {
    // Test using device name resolver
    opts := ServiceOptions{
        Source: managedobjects.ByName("device01"),
    }
    // ... test code
}

func Test_Service_DeviceResolver_StringBased(t *testing.T) {
    // Test string-based resolver (as from CLI)
    opts := ServiceOptions{
        Source: "name:device01",
    }
    // ... test code
}
```

### Best Practices for Resolver Testing

**Always use the `By*` functions of the package to construct resolver references in tests:**

✅ **Correct:**
```go
// Use the By* functions (they return a plain string)
identifier := configuration.ByName(name)
result := client.Repository.Configuration.Get(ctx, identifier, opts)

softwareRef := softwareitems.ByQuery("name eq 'package1'")
softwareResult := client.Repository.Software.Items.Get(ctx, softwareRef, opts)
```

❌ **Incorrect:**
```go
// Don't manually construct resolver strings
identifier := "name:" + name  // Brittle, breaks if format changes
result := client.Repository.Configuration.Get(ctx, identifier, opts)

softwareRef := "query:name eq 'package1'"  // Hardcoded format
softwareResult := client.Repository.Software.Items.Get(ctx, softwareRef, opts)
```

**Rationale:**
- Enables refactoring resolver string syntax without breaking tests
- Centralizes format logic in one place (`Ref` struct)
- Provides type safety and consistency
- Makes tests resistant to API changes
- Easier to discover available resolver methods via IDE autocomplete

**This pattern applies to all services with resolvers:**
- Device resolvers: `managedobjects.deviceResolver`
- Repository references: the `By*` functions of `repository/configuration`, `softwareitems`, `softwareversions`, `firmwareitems`, `firmwareversions` and `firmwarepatches`

## Future Enhancements

- Consider adding resolver helpers directly to ListOptions for more ergonomic API
- Add resolver caching for repeated lookups
- Support batch resolution for multiple device references
- Add resolver middleware for custom resolution strategies
