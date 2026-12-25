# Go REST SDK Implementation Patterns

> **Related Documentation:**  
> - **[API_DESIGN.md](../API_DESIGN.md)** - User-facing API design and usage guide
> - **[DEFERRED_EXECUTION.md](../DEFERRED_EXECUTION.md)** - Deferred execution pattern
> - **[DEVICE_RESOLVER_PATTERN.md](../DEVICE_RESOLVER_PATTERN.md)** - Device resolution patterns

## Purpose

This document describes the **internal implementation patterns** used in the go-c8y v2 SDK. These patterns support:
- ✅ Composite multi-step flows (pipelines)
- ✅ Upsert and get-or-create semantics
- ✅ Retry logic with backoff
- ✅ Flexible JSON handling (typed models + free-form access)
- ✅ Rich result metadata

For user-facing API documentation, see [API_DESIGN.md](../API_DESIGN.md).

---

## Implementation Status

This document covers **implemented patterns**. Features planned but not yet implemented are listed in the [Future Plans](#future-plans) section.

---

## 1. Result Type with Status Tracking ✅

**Status:** Fully implemented in `op/result.go`

The `Result[T]` type wraps operation results with comprehensive metadata:

```go
type Status string

const (
    StatusOK        Status = "OK"        // Existing resource retrieved
    StatusCreated   Status = "Created"   // New resource created
    StatusUpdated   Status = "Updated"   // Existing resource modified
    StatusNoContent Status = "NoContent" // No response body
    StatusSkipped   Status = "Skipped"   // Operation skipped (e.g., no-op update)
    StatusDuplicate Status = "Duplicate" // Resource already exists (conflict)
    StatusNoMatch   Status = "NoMatch"   // No matches found
    StatusFailed    Status = "Failed"    // Operation failed
)

type Result[T any] struct {
    Data       T                  // The actual result data
    Status     Status             // Operation outcome
    HTTPStatus int                // HTTP status code
    Err        error              // Error if operation failed
    
    // Operation characteristics
    Retryable  bool               // Whether operation can be retried
    Idempotent bool               // Whether operation is idempotent
    Meta       map[string]any     // Additional metadata
    
    // Tracking
    Attempts   int                // Number of retry attempts
    Duration   time.Duration      // Total operation duration
    RequestID  string             // Correlation ID for debugging
    Timestamp  time.Time          // When operation completed
    
    // Request inspection (see: REQUEST_INSPECTION.md)
    Request    *http.Request      // HTTP request that was (or would be) sent
    
    // Deferred execution (see: DEFERRED_EXECUTION.md)
    executor   func(context.Context) Result[T]
}
```

**Usage:**
```go
result := op.OK(alarm, map[string]any{"fromCache": true})
if result.Status == op.StatusCreated {
    log.Info("Created new alarm", "id", result.Data.ID())
}
```

---

## 2. Pipeline Composition ✅

**Status:** Fully implemented in `op/pipeline.go`

Build complex flows using composable `Step[T]` functions:

```go
// Step represents a composable operation
type Step[T any] func(context.Context, T) (T, error)

// Sequential composition
func Pipe[T any](steps ...Step[T]) Step[T]

// Parallel execution with fan-in
func Parallel[T any](steps ...Step[T]) Step[T]

// Parallel execution collecting all results
func ParallelCollect[T any](steps ...Step[T]) func(context.Context, T) ([]T, []error)

// Conditional branching
func If[T any](predicate func(T) bool, thenStep, elseStep Step[T]) Step[T]

// Retry with exponential backoff
func Retry[T any](step Step[T], config RetryConfig) Step[T]

// Map/transform step output
func Map[T, U any](step Step[T], transform func(T) U) func(context.Context, T) (U, error)
```

**Example - Complex Device Onboarding:**
```go
onboardDevice := op.Pipe(
    validateDeviceData,
    op.Retry(createDevice, retryConfig),
    op.Parallel(
        assignToGroup,
        configureMonitoring,
        setupAlerts,
    ),
    registerWithExternalSystem,
)

result, err := onboardDevice(ctx, deviceData)
```

---

## 3. Get-or-Create Pattern ✅

**Status:** Fully implemented in `op/get_or_create.go` and service methods

Client-side implementation with idempotent create semantics:

```go
// GetOrCreateR executes get-or-create pattern with Result
// finder must return (Result[T], bool) — true if the resource was found
func GetOrCreateR[T any](
    ctx context.Context,
    finder func(context.Context) (Result[T], bool),
    creator func(context.Context) Result[T],
) Result[T]

// GetOrCreateWithFind uses a find operation for non-unique criteria
func GetOrCreateWithFind[T any](
    finder FindFunc[T],
    creator CreateFunc[T],
    matcher func(T) bool,
) func(context.Context, T) (Result[T], error)
```

**Service implementations:**
```go
// Managed Objects: ref is managedobjects.ByName, ByExternalID, ByQuery or an id
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject]

// Software: ref is softwareitems.ByName(name, softwareType), ByQuery or an id
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.Software]
func (s *Service) Upsert(ctx context.Context, ref string, opt CreateOptions) op.Result[jsonmodels.Software]
```

**Example:**
```go
// Get or create device - idempotent operation
result := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByName("sensor-01"), managedobjects.CreateOptions{
    Name: "sensor-01",
    Type: "c8y_Device",
    Body: map[string]any{
        "c8y_IsDevice": struct{}{},
        "c8y_SupportedMeasurements": []string{"c8y_Temperature"},
    },
})

switch result.Status {
case op.StatusOK:
    fmt.Println("Already exists:", result.Data.ID())
case op.StatusCreated:
    fmt.Println("Created new:", result.Data.ID())
case op.StatusFailed:
    return result.Err
}
```

---

## 4. Upsert Pattern ✅

**Status:** Fully implemented in `op/upsert.go`

Get → Update or Create with various conflict resolution strategies:

```go
// Basic upsert
func Upsert[T any](
    getter GetFunc[T],
    updater UpdateFunc[T],
    creator CreateFunc[T],
    keyFunc KeyFunc[T],
) func(context.Context, T) (Result[T], error)

// Upsert with delta calculation (only updates changed fields)
func UpsertWithMerge[T any](
    getter GetFunc[T],
    updater UpdateFunc[T],
    creator CreateFunc[T],
    keyFunc KeyFunc[T],
    mergeFunc MergeFunc[T],
) func(context.Context, T) (Result[T], error)

// Handles 409 Conflict responses with retries
func UpsertWithConflictResolution[T any](
    getter GetFunc[T],
    updater UpdateFunc[T],
    creator CreateFunc[T],
    keyFunc KeyFunc[T],
    maxConflictRetries int,
) func(context.Context, T) (Result[T], error)

// Optimistic locking with version/etag
func UpsertWithOptimisticLocking[T any](
    getter GetFunc[T],
    updater UpdateFunc[T],
    creator CreateFunc[T],
    keyFunc KeyFunc[T],
    versionFunc func(T) string,
    maxRetries int,
) func(context.Context, T) (Result[T], error)

// Batch upsert
func UpsertBatch[T any](
    getter GetFunc[T],
    updater UpdateFunc[T],
    creator CreateFunc[T],
    keyFunc KeyFunc[T],
) func(context.Context, []T) ([]Result[T], error)
```

**Example:**
```go
// Event binary upsert - try create, fallback to update on 409
func (s *Service) Upsert(ctx context.Context, eventID string, opt UploadFileOptions) op.Result[jsonmodels.EventBinary] {
    result := httpcore.Execute(ctx, s.createB(eventID, opt), jsonmodels.NewEventBinary)
    if result.Err == nil {
        return result
    }

    // 409 Conflict - binary already exists, replace it
    if !core.ErrHasStatus(result.Err, 409) {
        return result
    }
    return httpcore.Execute(ctx, s.updateB(eventID, opt), jsonmodels.NewEventBinary)
}
```

**Delta merge example:**
```go
device := model.ManagedObject{
    ID:   "12345",
    Name: "Updated Name",
}

upsertFn := op.UpsertWithMerge(
    getter,
    updater,
    creator,
    func(d model.ManagedObject) string { return d.ID },
    op.DeltaMerge[model.ManagedObject], // Generic merge function
)

result, err := upsertFn(ctx, device)

switch result.Status {
case op.StatusCreated:
    // Device didn't exist, was created
case op.StatusUpdated:
    // Device existed, was updated
case op.StatusSkipped:
    // Device existed but no changes needed
}
```

### Idempotent upserts: desired state vs annotations

The repository upserts (software, firmware, configuration and their versions)
separate the body into two classes of data:

- **Desired state** (the body / `Fragments`): compared against the existing
  object. When an update would change nothing, it is skipped and
  `StatusSkipped` is returned, so re-applying the same desired state performs
  no writes. The items (software, firmware, configuration) compare each
  fragment as a whole, as `ManagedObjects.Upsert` does; the versions and patches
  use `op.DesiredStateMatches` (a *subset* match).
- **Annotations** (`CreateOptions.Annotations`):
  bookkeeping fragments (sync timestamps, provenance metadata) written
  together with the body on create and on every *real* update, but excluded
  from the comparison — they never trigger an update by themselves.

```go
// The c8y_TenantSync fragment may contain a timestamp without breaking
// idempotency: it is only written when name/description/etc. actually change.
result := client.Repository.Software.Items.Upsert(ctx,
    softwareitems.ByName("tedge", "apt"),
    softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{
        Body: map[string]any{
            "name":         "tedge",
            "type":         "c8y_Software",
            "softwareType": "apt",
            "description":  "thin-edge.io",
        },
        Annotations: []model.Fragment{
            model.Frag("c8y_TenantSync", map[string]any{
                "tool":     "tenant-sync",
                "syncedAt": time.Now().Format(time.RFC3339),
            }),
        },
    }},
)
// result.Status: Created | Updated | Skipped (no changes detected)
```

Version upserts (`Upsert` of the version services) skip the binary replacement when no file
is supplied and the version/url already match. Caveats: arrays are compared
wholesale (a reordered list counts as a change), and a supplied `File` always
counts as a change since binary content cannot be compared by value.

---

## 5. Retry and Backoff ✅

**Status:** Implemented in `op/pipeline.go`

Configurable retry strategies with exponential backoff:

```go
type RetryConfig struct {
    MaxAttempts     int
    InitialInterval time.Duration
    MaxInterval     time.Duration
    Multiplier      float64
    Jitter          bool
    RetryableCheck  func(error) bool
}

// Wrap any step with retry logic
func Retry[T any](step Step[T], config RetryConfig) Step[T]
```

**Example:**
```go
// Retry device creation with custom config
createWithRetry := op.Retry(createDevice, op.RetryConfig{
    MaxAttempts:     5,
    InitialInterval: 200 * time.Millisecond,
    MaxInterval:     10 * time.Second,
    Multiplier:      2.5,
    Jitter:          true,
})

result, err := createWithRetry(ctx, device)
```

---

## 6. Free-form JSON with gjson ✅

**Status:** Implemented via `jsondoc.Facade` pattern

Support both typed and untyped responses:

```go
// JSONDoc facade
type Operation struct {
    jsondoc.Facade  // Flexible JSON access
}

func NewOperation(b []byte) Operation {
    return Operation{Facade: jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Strongly-typed accessors — Get() returns gjson.Result, call .String()/.Int() etc.
func (o Operation) ID() string {
    return o.Get("id").String()
}

func (o Operation) Status() string {
    return o.Get("status").String()
}

// Raw JSON access
func (o Operation) Bytes() []byte {
    return o.Facade.Bytes()
}
```

**Usage:**
```go
// Typed access
operation := result.Data
fmt.Println(operation.ID())

// Custom field access — Get() returns gjson.Result
customValue := operation.Get("c8y_CustomFragment.value").String()

// Unmarshal to custom struct
type CustomOp struct {
    ID string `json:"id"`
    MyField int `json:"myField"`
}
var custom CustomOp
json.Unmarshal(operation.Bytes(), &custom)
```

---

## 7. Error Handling ✅

**Status:** Implemented in `core` and `op` packages

Categorized errors with rich context:

```go
// core.Error carries the HTTP status code and message from the Cumulocity API.
// Use ErrHasStatus to check for specific HTTP status codes:
func ErrHasStatus(err error, code ...int) bool

// IsNotFound is a convenience helper for 404:
func IsNotFound(err error) bool
```

**Result error information:**
```go
result := client.Operations.Create(ctx, operations.CreateOptions{Body: op})
if result.Err != nil {
    fmt.Printf("Error: %v\n", result.Err)
    fmt.Printf("HTTP Status: %d\n", result.HTTPStatus)
    fmt.Printf("Retryable: %v\n", result.Retryable)
    fmt.Printf("Attempts: %d\n", result.Attempts)
    fmt.Printf("Duration: %v\n", result.Duration)
}
```

---

## 8. Request Builder (`B`-suffix) Convention

Every public service method builds its HTTP request by delegating to a private counterpart whose name carries a `B` suffix:

```
List      →  listB
Get       →  getB
Create    →  createB
Update    →  updateB
Delete    →  deleteB
DeleteMany → deleteManyB
… and so on for domain-specific variants
```

> **Where the request machinery lives.** `httpcore` (`pkg/c8y/internal/httpcore`) holds `Service`, `TryRequest`, and the `Execute*` functions. It is internal so resty types never reach the public API. Services keep it in an unexported field (`svc httpcore.Service`), not by embedding, because embedding would promote its `Client` field into every service's public API. Public types that users see (`core.Error`, `core.NoContent`, `core.BinaryResponse`, `core.UploadFileOptions`) stay in `pkg/c8y/api/core`.

The `B` method constructs and returns a `*httpcore.TryRequest` — it does **no I/O**.  The public method then passes that request to the appropriate executor:

```go
// Public method — context, resolution, execution
func (s *Service) Get(ctx context.Context, id string) op.Result[jsonmodels.Alarm] {
    return httpcore.Execute(ctx, s.getB(id), jsonmodels.NewAlarm)
}

// B method — pure request construction, no I/O
func (s *Service) getB(id string) *httpcore.TryRequest {
    req := s.svc.Client.R().
        SetMethod(resty.MethodGet).
        SetPathParam(paramID, id).
        SetURL(apiAlarm)
    return httpcore.NewTryRequest(s.svc.Client, req)
}
```

This split makes deferred execution, dry-run inspection, and testing straightforward: `httpcore.Execute` can decide whether to actually send the request (live mode), record it (deferred mode), or return a mock response (test mode) without the request-building logic needing to know.

---

## 9. Service Integration

Services provide high-level methods that use these patterns:

```go
type Service struct {
    svc httpcore.Service
    deviceResolver *managedobjects.DeviceResolver
}

// Standard CRUD operations return Result[T]
func (s *Service) Get(ctx context.Context, id string) op.Result[T]
func (s *Service) List(ctx context.Context, opt ListOptions) op.Result[T]
func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[T]
func (s *Service) Update(ctx context.Context, id string, opt UpdateOptions) op.Result[T]
func (s *Service) Delete(ctx context.Context, id string, opt DeleteOptions) op.Result[core.NoContent]

// GetOrCreate and Upsert: ref is the lookup, opt is what Create sends
func (s *Service) GetOrCreate(ctx context.Context, ref string, opt CreateOptions) op.Result[T]
```

---

## 10. API Discovery with go-c8y-cli ✅

**Status:** Available tool for development

When implementing new services, use `go-c8y-cli` (accessible via the `c8y` command) to discover API endpoints, request/response formats, and required fields.

### Using --dry Flag

The `--dry` flag shows the HTTP request that would be sent without actually executing it:

```bash
# Discover configuration repository API
c8y inventory create \
    --type c8y_ConfigurationDump \
    --name config1 \
    --data "configurationType=agentConfig" \
    --dry

# Output shows the request details:
# POST /inventory/managedObjects
# {
#   "type": "c8y_ConfigurationDump",
#   "name": "config1",
#   "configurationType": "agentConfig"
# }
```

### Using --help Flag

Get detailed information about available commands and parameters:

```bash
# List all inventory commands
c8y inventory --help

# Get details about creating managed objects
c8y inventory create --help

# Discover filtering options for listing
c8y inventory list --help
```

### Discovery Workflow

**Step 1: Find the command**
```bash
c8y --help  # Browse top-level categories
c8y inventory --help  # List inventory operations
```

**Step 2: Test with --dry**
```bash
# Try creating a resource with --dry to see the API call
c8y inventory create --type c8y_MyType --name test --dry
```

**Step 3: Examine the output**
- Note the HTTP method (GET, POST, PUT, DELETE)
- Note the endpoint path
- Note the request body structure
- Note required vs optional fields

**Step 4: Implement in Go**
```go
// Based on the dry-run output:
// POST /inventory/managedObjects
// {"type": "c8y_ConfigurationDump", "name": "config1"}

func (s *Service) Create(ctx context.Context, opt CreateOptions) op.Result[T] {
    body := map[string]any{
        "type": "c8y_ConfigurationDump",
        "name": opt.Name,
    }
    return httpcore.Execute(ctx, s.createB(body), NewModel)
}
```

### Common Discovery Patterns

**Find query parameters:**
```bash
c8y inventory list --help  # See available filters
c8y inventory list --type c8y_Device --dry  # See query construction
```

**Find update patterns:**
```bash
c8y inventory update --id 12345 --data "description=Updated" --dry
```

**Find binary upload patterns:**
```bash
c8y binaries create --file config.toml --dry
```

**Find child additions:**
```bash
c8y inventory childAdditions create --id 12345 --childId 67890 --dry
```

### Benefits

- **Fast API discovery** - No need to search documentation
- **Accurate request formats** - See exactly what Cumulocity expects
- **Field validation** - Discover required vs optional fields
- **Query syntax** - Learn inventory query patterns
- **Authentication** - CLI handles auth, focus on API structure

### Tips

1. Use `--dry` liberally during development
2. Combine with `--help` to understand all available options
3. Save dry-run outputs as reference for implementation
4. Test edge cases (empty values, special characters) with `--dry`
5. Use `c8y` with session management to avoid repeated login

---

## 11. Best Practices

When implementing or using these patterns:

1. **Always use context** - Pass context for cancellation and timeout
2. **Check Result.Status** - Don't just check errors, inspect status for business logic
3. **Use GetOrCreate for idempotent setup** - Safer than manual existence checks
4. **Apply retry at the right level** - Per-step or per-pipeline as needed
5. **Track idempotency** - Use Result.Idempotent and idempotency keys
6. **Log Result.RequestID** - Essential for distributed tracing
7. **Prefer typed models** - Fall back to gjson only when necessary
8. **Test with Result assertions** - Verify status, not just errors
9. **Use deferred execution for confirmations** - See DEFERRED_EXECUTION.md
10. **Leverage device resolvers** - See DEVICE_RESOLVER_PATTERN.md
11. **Discover APIs with go-c8y-cli** - Use `c8y` with `--dry` and `--help` for implementation guidance

---

## 12. Future Plans

The following features are planned but not yet implemented:

### Repository Pattern with Interfaces

Generic repository interfaces for CRUD operations:

```go
type Getter[T any] interface {
    GetR(ctx context.Context, key string, opts ...RequestOption) (Result[T], error)
}

type Repository[T any] interface {
    Getter[T]
    Finder[T]
    Creator[T]
    Updater[T]
    Deleter
}
```

**Status:** Not implemented. Services currently provide methods directly without interface abstraction.

**Considerations:**
- Would enable more abstract patterns but adds complexity
- Current service-based approach is working well
- Could be added if strong use case emerges

### Request Configuration Options

Context-based options for request customization:

```go
type RequestOption func(*RequestConfig)

func WithHeaders(headers map[string]string) RequestOption
func WithTimeout(timeout time.Duration) RequestOption
func WithRetry(config RetryConfig) RequestOption

// Usage (a proposal; today a service method takes one options struct and the
// request switches are context helpers, see "Context-Based Execution Control"
// in API_DESIGN.md)
result := client.Operations.Get(ctx, id, operations.GetOptions{})
```

**Status:** Partially implemented. Some services support options, but not standardized across all services.

**Considerations:**
- Would provide more flexible request customization
- Need to design consistent pattern across all services
- May conflict with context-based patterns already in use

### Code Generation

Automated generation of services and repositories from templates:

```bash
go generate ./pkg/c8y/api/...
```

**Status:** Not implemented. All services manually implemented.

**Considerations:**
- Could improve consistency and reduce boilerplate
- Would need to maintain templates as patterns evolve
- Manual implementation currently provides good flexibility

### Composable Services

Service composition for more specific types:

```go
// ManagedObjects => Devices
type DeviceService struct {
    *managedobjects.Service
    // Device-specific methods
}

// Applications => Microservices
type MicroserviceService struct {
    *applications.Service
    // Microservice-specific methods
}
```

**Status:** Not implemented. Some specialization exists (e.g., software/firmwareversions) but not a general pattern.

**Considerations:**
- Could provide better type safety for specific resource types
- Need to determine which resources benefit from specialization
- Current approach with device types works reasonably well

### Advanced Upsert Features

- **Conditional upsert** - Only upsert if conditions met
- **Bulk upsert with transaction semantics** - All-or-nothing batch operations
- **Upsert with cascade** - Update related resources automatically

**Status:** Basic upsert and batch upsert implemented. Advanced features not yet needed.

### Enhanced Pipeline Features

- **Pipeline visualization** - Generate diagrams of pipeline flows
- **Pipeline metrics** - Automatic timing and performance tracking per step
- **Pipeline debugging** - Step-by-step execution mode
- **Pipeline composition DSL** - Builder pattern for complex pipelines

**Status:** Basic pipeline composition works well. Advanced features could improve debugging.

---

## Related Documentation

- **[API_DESIGN.md](../API_DESIGN.md)** - Complete user-facing API documentation
- **[V2.md](../V2.md)** - API overview and implementation status  
- **[DEFERRED_EXECUTION.md](../DEFERRED_EXECUTION.md)** - Deferred execution for user confirmations
- **[DEVICE_RESOLVER_PATTERN.md](../DEVICE_RESOLVER_PATTERN.md)** - Device resolution architecture
- **[REQUEST_INSPECTION.md](../REQUEST_INSPECTION.md)** - Request debugging and security

## Bulk requests and partial failures

Requests that carry several items (bulk create and update of managed objects,
`Measurements.CreateMany`) report which item failed. The SDK returns a
`*core.BatchError` for them, whatever the endpoint:

```go
items := []any{
    managedobjects.WithExternalIDs(map[string]any{"name": "dev1"},
        managedobjects.ExternalID{Type: "c8y_Serial", ExternalID: "SN1"}),
    map[string]any{"name": "dev2"},
}
result := client.ManagedObjects.CreateBulk(ctx, managedobjects.CreateBulkOptions{Items: items})

var be *core.BatchError
switch {
case result.Err == nil:
    // all created, in request order
case errors.As(result.Err, &be) && be.Applied == core.BatchAppliedPartial:
    // Part of the request was written (result.Status == op.StatusPartial).
    // Never resend the same request: recover it instead.
    created, err := client.ManagedObjects.RecoverCreateBulk(ctx, items, be)
    _ = created
    _ = err
case errors.As(result.Err, &be):
    // Nothing (BatchAppliedNone) or an unknown part (BatchAppliedUnknown)
    // was written; be.Index names the failing item.
}
```

`CreateBulkStream` with `CreateBulkStreamOptions{Items: seq, RecoverPartial: true}` does the
recovery automatically. Errors yielded by the streams carry `Offset`, so
`be.Offset + be.Index` is the position of the failing item in the whole input.

