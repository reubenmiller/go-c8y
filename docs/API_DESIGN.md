# Cumulocity Go SDK v2 - API Design

## Design Philosophy

The v2 API is designed with the following core principles:

1. **Type Safety with Flexibility** - Use Go generics for type-safe operations while supporting flexible JSON handling
2. **Explicit Success & Failure** - Rich result types that distinguish between different outcomes (success, created, skipped, duplicate, error)
3. **Context-Driven Behavior** - Control execution behavior (dry run, deferred execution, logging) through context
4. **Developer Experience** - Intuitive APIs with sensible defaults, chainable options, and clear error messages
5. **Extensibility** - Allow customization of requests, responses, and behaviors without breaking core patterns
6. **AI-Friendly** - Clear patterns and conventions that AI assistants can understand and apply correctly

## Architecture Overview

### Core Components

```
Client
├── Services (Operations, Measurements, Alarms, etc.)
│   ├── Core Service (HTTP client, common utilities)
│   ├── Service-Specific Methods (List, Get, Create, Update, Delete)
│   └── Resolvers (Device name → ID, External ID lookup, Query-based)
├── Result<T> (Typed results with metadata)
├── JSONModels (Flexible JSON document wrappers)
└── Context Options (Dry run, deferred execution, etc.)
```

### Client Structure

The `Client` is the entry point to the SDK, providing access to all service operations:

```go
client, err := api.NewClient(api.ClientOptions{
    BaseURL: "https://example.cumulocity.com",
    Auth: authentication.AuthOptions{
        Tenant: "t12345", Username: "user", Password: "password",
        AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
    },
})
if err != nil {
    return err // an empty or invalid BaseURL (api.ErrInvalidBaseURL)
}
// or read C8Y_HOST, C8Y_TENANT, C8Y_USER and C8Y_PASSWORD from the environment:
// client, err := api.NewClientFromEnvironment(api.ClientOptions{})

// Service access
result := client.Operations.List(ctx, operations.ListOptions{
    DeviceID: "12345",
    Status:   "PENDING",
})

result := client.ManagedObjects.Get(ctx, "device-id", managedobjects.GetOptions{})
result := client.Measurements.Create(ctx, measurements.CreateOptions{...})
```

**Key services:**
- `Operations` - Device operations (commands)
- `ManagedObjects` - Inventory/device management
- `Measurements` - Time-series measurement data
- `Events` - Event records
- `Alarms` - Alarm management
- `Applications`, `Binaries`, `Users`, `Tenants`, etc.

**Service tree.** A service that owns a sub-resource exposes it as a field, and the sub-resource is the same instance wherever it is reachable. The current-entity sub-resource is always called `Current`:

| Path | Service |
|---|---|
| `Applications.Versions` | application versions |
| `Tenants.DeviceStatistics` | device statistics |
| `Tenants.LoginTokens` | login tokens |
| `Tenants.UsageStatisticsFiles` | usage statistics files |
| `Users.DevicePermissions` | device permissions |
| `UserRoles.Inventory` | inventory roles |
| `Users.Current` | current user |
| `Microservices.Current` | current microservice |

`Tenants.Current` and `Applications.Current` already followed this. `Client.UIPlugins` and `Client.UIApplicationPlugins` stay flat: UI plugins are their own resource. Configuration files are only in `Client.Repository.Configuration`.

Services that depend on another service share the client's instance instead of copying it: `Devices` uses `Client.ManagedObjects` and `Microservices` uses `Client.Applications`, so a resolver registered with `Client.ManagedObjects.RegisterResolver` applies to them too. The constructors are not exported (they take the client's internal HTTP service), so `api.NewClient` is the only way to build a service.

## Result Type

The `Result<T>` type is central to v2's design, providing rich metadata about every operation:

```go
type Result[T any] struct {
    Data       T                  // The actual result data
    Status     Status             // Operation outcome (OK, Created, Failed, etc.)
    HTTPStatus int                // HTTP status code
    Err        error              // Error if operation failed
    
    // Operation characteristics
    Retryable  bool               // Whether operation can be retried
    Idempotent bool               // Whether operation is idempotent
    Meta       op.Meta            // Additional metadata (pagination, resolver ids, etc.)
    
    // Tracking
    Attempts   int                // Number of retry attempts
    Duration   time.Duration      // Total operation duration
    RequestID  string             // Correlation ID for debugging
    Timestamp  time.Time          // When operation completed
    
    // Request inspection (see: REQUEST_INSPECTION.md)
    Request    *http.Request      // HTTP request that was (or would be) sent
    DryRun     bool               // The request was prepared in dry-run mode and not sent
    Response   []byte             // Raw response body (full un-plucked envelope for collections; empty otherwise)
    
    // Deferred execution (see: DEFERRED_EXECUTION.md)
    executor   func(context.Context) Result[T]
}
```

### Result Status Values

The `Status` field provides semantic information about the operation outcome:

- **`StatusOK`** - Successfully retrieved existing resource
- **`StatusCreated`** - Successfully created new resource (HTTP 201)
- **`StatusUpdated`** - Successfully updated existing resource
- **`StatusNoContent`** - Successful operation with no response body (HTTP 204)
- **`StatusSkipped`** - Operation skipped (no-op update, a dry run, or a 404 the caller chose to ignore with `IgnoreNotFound()`)
- **`StatusDuplicate`** - Resource already exists (HTTP 409 conflict the caller chose to ignore with `IgnoreConflict()`)
- **`StatusNoMatch`** - A lookup helper found nothing (for example `microservices.FindFirst`). It is not an error. `Get` of a missing resource is an error (a 404), never `StatusNoMatch`.
- **`StatusFailed`** - Operation failed with error

`op.IsSuccess(result)` is true for `StatusOK`, `StatusCreated`, `StatusUpdated`, `StatusNoContent` and `StatusSkipped` when `Err` is nil, so a successful delete (HTTP 204) is a success. It is false for a result with an error and for a deferred result which has not been executed yet. Check `result.Err == nil` to decide whether a call worked, and use `Status` to tell apart the statuses above.

`Retryable` is the one answer to whether sending the same request again is safe and may succeed: a temporary error (`api.IsTemporary`) of an idempotent request, or of any request the server did not process (a 429, a 503 with `Retry-After`, an open circuit, a refused connection or an unknown host). A POST or PATCH which failed with a 5xx or a timeout is not `Retryable`, because Cumulocity may have processed it and has no idempotency key. `api.IsTemporary(Err)` gives the plain classification ("might work if I wait"). There is no `IsRetryable()` method. One internal function, `retryrule.Resendable(err, idempotent)`, decides for the typed results, `Client.Request` and the `op` helpers. A failure before the request is sent has `Retryable == api.IsTemporary(Err)` (nothing was sent, so the request counts as idempotent): a body which does not marshal, a fragment which does not merge, a validation error and a lookup which finds nothing are not retryable; a lookup which failed on the network or with a 5xx response is. Service code builds such a failure with `op.Failed(err, false)` after a marshal or merge and with the internal `httpcore.FailedBefore(err)` after a lookup or an upload; `TestAPISurfaceRules` rejects a literal `true` in `op.Failed`.

The `op` helpers (`GetOrCreate`, `TryGetOrCreate`, the upserts) classify by the type of the error, never by its text: a lookup error is retried when `api.IsTemporary` is true, a conflict is `errors.Is(err, api.ErrConflict)`. The result of a failed create or update step is `Retryable` only when the server did not process the request, so `TryGetOrCreate` does not send a create again after a 500.

### Result Usage Patterns

```go
// Basic success/error handling
result := client.Operations.Get(ctx, "12345", operations.GetOptions{})
if result.Err != nil {
    return result.Err
}
operation := result.Data

// Status-based handling
switch {
case result.Err == nil:
    fmt.Println("Found:", result.Data.ID())
case api.IsNotFound(result.Err):
    fmt.Println("Device not found")
default:
    return result.Err
}

// Unwrap pattern (Go standard)
data, err := result.Unwrap()
if err != nil {
    return err
}

// Functional composition (generic methods, Go 1.27+)
ids := result.Map(func(o jsonmodels.Operation) string {
    return o.ID()
})

// Decode into your own types
type MyDevice struct {
    ID   string `json:"id"`
    Name string `json:"name"`
}
device, err := client.ManagedObjects.Get(ctx, id, managedobjects.GetOptions{}).Decode[MyDevice]()
for d, err := range client.ManagedObjects.ListAll(ctx, opts).As[MyDevice]() { /* ... */ }
level, err := mo.GetAs[int]("c8y_Battery.level")
pos, err := mo.Fragment[model.Position]()
```

Generic methods exist only on value types (`op.Result`, `pagination.Iterator`,
`jsondoc.JSONDoc` and every `jsonmodels` type). Service methods stay
non-generic so services can be wrapped in your own interfaces for mocking.

### Compile cost of generic methods

Go compiles every method of every reachable instantiation of a generic type again in each package that uses it. `api.Client` reaches over a hundred `op.Result[T]` instantiations, so a package that only names `*api.Client` used to compile 3,940 functions and 1.0 MB of code. A method of `op.Result`, `pagination.Iterator` or `stream.Stream` is therefore a one-line call into a `//go:noinline` function (not generic where possible), and a function which returns a closure is always `//go:noinline`, so the closure is compiled once per shape (12 for `Result`) and not once per instantiation (106). Measured with Go 1.27.0: 2,870 functions and 411 KB (arm64; 517 KB on amd64) after that, and 2,081 functions and 315 KB (arm64) after six methods of `Result` became package functions or were removed. `Result` keeps nine methods (`Unwrap`, `Items`, `First`, `Collect`, `Execute`, `IgnoreNotFound`, `IgnoreConflict`, `Documents`, `RawBody`) plus the generic ones; the rest are `op.IsSuccess(r)`, `op.IsDeferred(r)`, `op.IgnoreStatusCodes(r, codes...)` and `op.Seq(r)`, and the error is the field (`r.Err != nil`, `api.IsNotFound(r.Err)`). `TestAPISurfaceRules` checks the method set. The price is one more allocation per `Items()` or `Documents()` call, not per item. `TestCompiledFunctionBudget` in `pkg/c8y/internal/compilecost` keeps the function count (2,150), the text size (330 KB on arm64, 420 KB on amd64) and the number of closure copies per method within budget and names the method which broke it; see the package documentation of `pkg/c8y/op`.

## JSON Models

The SDK provides flexible JSON handling through the `jsondoc` package, allowing both structured and unstructured access:

### JSONDoc Facade Pattern

```go
type Operation struct {
    jsondoc.Facade  // Embed for flexible JSON access
}

func NewOperation(b []byte) Operation {
    return Operation{Facade: jsondoc.NewFacade(b)}
}

// Strongly-typed accessors
func (o Operation) ID() string {
    return o.GetString("id")
}

func (o Operation) DeviceID() string {
    return o.GetString("deviceId")
}

func (o Operation) Status() string {
    return o.GetString("status")
}

// Raw JSON access
func (o Operation) Bytes() []byte {
    return o.Facade.Bytes()
}

// Custom field access
func (o Operation) GetCustomFragment(path string) any {
    return o.Get(path)
}
```

### Usage Examples

```go
// Structured access
result := client.Operations.Get(ctx, "12345", operations.GetOptions{})
op := result.Data
fmt.Println("ID:", op.ID())
fmt.Println("Status:", op.Status())

// Unmarshal to custom struct
type CustomOperation struct {
    ID          string `json:"id"`
    Description string `json:"description"`
    MyFragment  struct {
        Value int `json:"value"`
    } `json:"my_Fragment"`
}

var custom CustomOperation
err := json.Unmarshal(op.Bytes(), &custom)

// Direct custom struct creation (bypassing JSONDoc)
result := client.Operations.Create(ctx, operations.CreateOptions{Body: CustomOperation{
    Description: "My operation",
    MyFragment: struct{Value int}{Value: 42},
}})
```

## Context-Based Execution Control

The v2 API uses Go's `context.Context` to control execution behavior without polluting method signatures:

### Dry Run Mode

A dry run is pure: the request is built and reported, but not sent, and nothing is made up. Useful for testing and debugging:

```go
// Enable dry run
ctx := api.WithDryRun(context.Background(), true)

// Operation is prepared but not executed
result := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "dev01"})

// result.Err == nil, result.Status == op.StatusSkipped, result.DryRun == true
// result.Data is the zero value: result.Data.ID() == ""

// Inspect what would be sent
if result.DryRun {
    fmt.Println("Method:", result.Request.Method)
    fmt.Println("URL:", result.Request.URL)
    fmt.Println("Headers:", result.Request.Header)
}
```

Two switches, which are independent:

| Context | Request sent | Result |
|---|---|---|
| `api.WithDryRun(ctx, true)` | no | `Skipped`, zero `Data`, `DryRun == true`, `Request` set |
| `api.WithMockResponses(api.WithDryRun(ctx, true), true)` | no | canned `Data` (`Created`, 201 for a create), `DryRun == true`, `Request` set |
| `api.WithMockResponses(ctx, true)` | no | canned `Data`, `DryRun == false` |

Mock data is for tests which need a response without a server. A name or external id is still looked up with a real request in a dry run (the lookup is a read, so the reported request has the resolved id), unless mock responses are on. The same holds for a `GetOrCreate`: its lookup and the read of the found object are real GET requests, and only the create is a dry-run request. A dry run sends no request that changes data.

A method which uploads a file and then writes an item (`Configuration.Update` with a `File`, `Configuration.Create` and `Firmware.Items.Create` with a `Body` and a `File`, `ManagedObjects.CreateWithBinary`) reports the upload as `POST /inventory/binaries` in a dry run and does not send it. There is no binary then, so the reported write has the url of the platform with the placeholder id `{binaryId}`, e.g. `https://example.cumulocity.com/inventory/binaries/{binaryId}`. The request which links the binary is reported too, with the id `{id}` for an item which would be created. `Microservices.Deploy` and `Applications.DeployHosted` report their later requests with the same placeholders. Outside a dry run the upload is sent once, without the request approver, so a confirmation is asked once, for the write.

**Security:** Sensitive headers are automatically redacted in dry run logs. See [REQUEST_INSPECTION.md](./REQUEST_INSPECTION.md) for details.

#### Dry run and websockets

Realtime, notification 2.0 and remote access connect over a websocket. Under dry run nothing is connected. The websocket upgrade request is reported through the same path as an HTTP request: the handler set with `api.WithDryRunHandler`, or a `DRY RUN` log record at Debug with `Authorization` redacted (and the `token` query parameter of notification 2.0).

```go
ctx := api.WithDryRun(context.Background(), true)
ctx = api.WithDryRunHandler(ctx, func(req *http.Request) {
    fmt.Println(req.Method, req.URL, req.Header.Get("Upgrade"))
})

result := client.Alarms.SubscribeStream(ctx, "12345", alarms.SubscribeStreamOptions{})
// result.Err == nil, result.Status == op.StatusSkipped
// result.Request       the upgrade request: GET https://tenant/cep/realtime, Upgrade: websocket
// result.Meta["channels"]  []string{"/alarms/12345"}
// result.Data          a stream which ends immediately, without an error
```

The same applies to the other `SubscribeStream` and `Subscribe` methods, `realtime.Client.SubscribeStream` and `Notification2.SubscribeStream` (`Meta["consumer"]` and `Meta["url"]`, token redacted). Lower level code gets an error for which `errors.Is(err, wsdial.ErrDryRun)` is true from `Connect`/`ConnectContext`/`DialWebsocket`; `wsdial.DryRunRequest(err)` is the request. For remote access, `remoteaccess.Client.DialContext` returns that error, `ListenServeContext` and `ServeContext` return `nil`, and `remoteaccess.Client.DryRunRequest()` returns the request.

As for HTTP, the request returned to the caller still has the real `Authorization` header: redact it before you print it.

#### Websocket connection settings

`Client.WebsocketDialer()`, `Client.WebsocketHeader(ctx)` and `Client.DialWebsocket(ctx, url, header)` give a websocket the settings of an HTTP call: TLS (`InsecureSkipVerify`, root CAs, client certificates), proxy, the current authorization (token sources and refresh, certificate tokens, `api.WithAuth`), `api.WithTenant` (selects the tenant of Basic credentials), `api.WithExtraHeaders` and the request middleware. The upgrade request is passed through the client's request middleware and the headers it ends with are sent. Limits: only request-side changes apply (headers, host); the response side sees a synthetic empty `101` response; a transport which is not an `*http.Transport` falls back to the proxy from the environment. Realtime reads the authorization again on every (re)connect, so a token refreshed since is used.

### Deferred Execution

Prepare operations (including parameter resolution) without sending, then execute after user confirmation:

```go
// Prepare operation with full parameter resolution
ctx := api.WithDeferredExecution(context.Background(), true)
prepared := client.ManagedObjects.Delete(ctx, "name:my-device", managedobjects.DeleteOptions{})

// Inspect the prepared request (device name already resolved to ID)
fmt.Printf("About to delete: %s\n", prepared.Request.URL.Path)

// Get user confirmation
if confirmPrompt("Delete this device?") {
    // Execute the prepared operation
    result := prepared.Execute(context.Background())
    if result.Err != nil {
        return result.Err
    }
}
```

See [DEFERRED_EXECUTION.md](./DEFERRED_EXECUTION.md) for detailed patterns and examples.

### Header Redaction Control

Control whether sensitive headers are visible in logs (for debugging):

```go
// Disable header redaction for debugging (⚠️ use carefully)
ctx := api.WithRedactHeaders(context.Background(), false)

// Now Authorization headers will be visible in logs
result := client.ManagedObjects.Get(ctx, "12345", managedobjects.GetOptions{})
```

See [REQUEST_INSPECTION.md](./REQUEST_INSPECTION.md) for security considerations.

## Resource Resolution

The SDK provides consistent patterns for resolving resource references across services:

### Resolver String Formats

Most services support flexible resource reference formats:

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

### Service Integration

Services that reference devices (Operations, Measurements, Events, Alarms) integrate the DeviceResolver:

```go
// Operations service with device resolution
result := client.Operations.List(ctx, operations.ListOptions{
    DeviceID: "name:my-device",  // Automatically resolved to ID
    Status:   "PENDING",
})

// Measurements with external ID lookup
result := client.Measurements.List(ctx, measurements.ListOptions{
    Source: "ext:c8y_Serial:ABC123",  // Resolved to device ID
})

// Events with query-based lookup
result := client.Events.List(ctx, events.ListOptions{
    Source: "query:name eq 'sensor01'",  // Query resolves to device ID
})
```

See [DEVICE_RESOLVER_PATTERN.md](./DEVICE_RESOLVER_PATTERN.md) for implementation details.

## Pagination

The v2 API provides flexible pagination approaches:

### Collection Results

List operations return collection results with pagination metadata. A list returns the same `op.Result[T]` as a `Get`, but its `Data` is the page as a JSON array, not one item: `result.Data.ID()` compiles and returns `""`. Read the page with `Items()` or `Collect()`, and use `ListAll` to read every page.

```go
result := client.Operations.List(ctx, operations.ListOptions{
    DeviceID:          "12345",
    PaginationOptions: pagination.PaginationOptions{
        PageSize: 100,
    },
})

// Access items
for operation, err := range result.Items() {
    if err != nil {
        return err
    }
    fmt.Println(operation.ID(), operation.Status())
}

// or read the page into a slice
operations, err := result.Collect()

// Pagination metadata available in Meta
fmt.Println("Current page:", result.Meta.CurrentPage())
if total, ok := result.Meta.TotalPages(); ok {
    fmt.Println("Total pages:", total)
}
```

The server sends a total only when the request asks for it: `WithTotalElements: true` for `TotalElements()` and `WithTotalPages: true` for `TotalPages()`. Both return `(int64, bool)`, and `ok` is false when the page has no such total, so a missing total is not read as an empty collection. `Meta.CurrentPage()` and `PageSize()` return one value, because every collection response has them. `Iterator.TotalCount()` and `TotalPages()` follow the same rule: `ok` is false until `Preview` (or the first page) has read a total, and an iterator from `pagination.NewIterator` never has one.

### Iterator Pattern

For retrieving all items across pages:

```go
// ListAll returns an iterator that automatically handles pagination
iterator := client.Operations.ListAll(ctx, operations.ListOptions{
    DeviceID: "12345",
    Status:   "PENDING",
})

// Iterate over all operations. Items yields the error of a failed page request
// as the second value, and the iteration stops after it.
for operation, err := range iterator.Items() {
    if err != nil {
        return err
    }
    fmt.Printf("%s: %s\n", operation.ID(), operation.Status())
}

// Or read them all. Collect returns the items read before the first error
// together with that error.
operations, err := iterator.Collect()
```

`Seq()` yields only the items, for code which needs an `iter.Seq[T]`. It stops at the first error and records it, so check `iterator.Err()` after the loop: without the check a failed page looks like a short list. An iterator from `pagination.NewIterator` records the first error of its source the same way.

`PaginationOptions` (embedded in every `ListOptions`) sets `PageSize`, `MaxItems` (stop after that many items), `Strategy` (offset, or time or id keyset) and `Concurrency` (parallel page fetches for the offset strategy). Every `ListAll` returns `*pagination.Iterator[T]`; no package declares an alias of it. The iterator methods (`Items`, `Seq`, `Collect`, `Pages`, `Err`, `TotalCount`, `TotalPages`, `Preview`, `Map`, `As`) are listed once in the `pagination` package documentation.

A runnable version is `ExampleIterator` in package `pagination`.

### Custom Unmarshaling with Iterators

Transform items during iteration:

```go
type CustomMeasurement struct {
    ID          string  `json:"id"`
    Temperature float64 `json:"c8y_Temperature.T.value"`
}

// Get collection result
result := client.Measurements.List(ctx, measurements.ListOptions{
    Source: "12345",
})

// Transform items during iteration
for m := range result.IterAs[CustomMeasurement]() {
    fmt.Printf("Temp: %.2f\n", m.Temperature)
}
```

## Tenant-scoped endpoints

Some endpoints have a `{tenantId}` path parameter, for example `/tenant/tenants/{tenantId}/options` or `/user/{tenantId}/users`. Their options structs have a `Tenant` field, and the SDK picks the value in this order:

1. `api.WithTenant(ctx, "t123")` on the request context. It wins over the options field and does not change which credentials are used.
2. The `Tenant` field in the options, when it is not empty.
3. The client's tenant (`ClientOptions.Auth.Tenant`, or the tenant found by `Client.ResolveTenant`).

So in most code you leave `Tenant` empty:

```go
// Lists users of the client's own tenant
own := client.Users.List(ctx, users.ListOptions{})

// Lists users of a subtenant with the same credentials
sub := client.Users.List(api.WithTenant(ctx, "t456"), users.ListOptions{})
```

## Listing applications

`client.Applications.List` calls `GET /application/applications` and filters on the server with the query parameters in `applications.ListOptions` (`Name`, `Owner`, `Subscriber`, `ProvidedFor`, `Tenant`, `User`, `Type`, and more). The filters can be combined.

The `ListBy*` methods call separate endpoints that each take one value in the path:

| Method | Endpoint | Returns |
|---|---|---|
| `ListByName` | `/application/applicationsByName/{name}` | Applications with that name |
| `ListByTenant` | `/application/applicationsByTenant/{tenantId}` | Applications the tenant owns or is subscribed to |
| `ListByOwner` | `/application/applicationsByOwner/{tenantId}` | Applications the tenant owns |
| `ListByUser` | `/application/applicationsByUser/{username}` | Applications the user can access |

Use `List` when you need to combine filters or need a filter that has no `ListBy*` method (`Type`, `ProvidedFor`, `Availability`). Use a `ListBy*` method to match the endpoint other Cumulocity clients use for the same lookup.

## Service Architecture

### Service Structure Pattern

All services follow a consistent structure:

```go
type Service struct {
    svc            httpcore.Service                 // HTTP client (internal, not exported)
    deviceResolver *managedobjects.DeviceResolver  // For device reference resolution (where applicable, not exported)
}

// The constructor is not exported: it takes internal types, and api.NewClient
// builds every service.
func newService(common *httpcore.Service, moService *managedobjects.Service) *Service {
    return &Service{
        svc:            *common,
        deviceResolver: managedobjects.NewDeviceResolver(moService),
    }
}
```

### The shape rule

The rules R1 to R10 below are the shape of every service. They were applied in place before v2.0.0 (change `one-crud-shape`, archived in `openspec/changes/archive`), so a signature in the godoc and in this file is the same everywhere. Two tests keep it so: `TestServiceShape` (reflection over every service reachable from `Client`) and `TestAPISurfaceRules` (go/ast) in `pkg/c8y/api`. What may differ is listed in their exception tables (`service_shape_exceptions_test.go`, `api_surface_exceptions_test.go`). Every entry is permanent and has a reason; an entry which matches nothing fails the test. A new method which breaks a rule fails the tests unless it adds an entry, which a reviewer sees. The doc rule has no table at all: `TestAPISurfaceRules_Docs` fails for a public package with no package comment and for any exported type, function, method, variable or constant of a public package with no doc comment (a comment on a `var` or `const` group counts for its members). The migration from the shapes before v2.0.0 is in the "Service shape" section of the CHANGELOG.

Every method which sends a request has one signature:

```go
func (s *Service) Verb(ctx context.Context, <identity string>..., opt VerbOptions) op.Result[T]
```

**R1 Shape of Get, Create, Update, Delete.**

```go
Get(ctx context.Context, <identity string>..., opt GetOptions) op.Result[T]
Create(ctx context.Context, <parent string>..., opt CreateOptions) op.Result[T]
Update(ctx context.Context, <identity string>..., opt UpdateOptions) op.Result[T]
Delete(ctx context.Context, <identity string>..., opt DeleteOptions) op.Result[core.NoContent]
List(ctx context.Context, <parent string>..., opt ListOptions) op.Result[T]
ListAll(ctx context.Context, <parent string>..., opt ListOptions) *pagination.Iterator[T]
```

* Identity is positional. The parameters between `ctx` and `opt` name the resource in the request path, outermost first (`tenantoptions.Get(ctx, category, key, opt)`). They are never a field of the options struct. Singletons (`Users.Current`, `Tenants.Current`) have no identity. The tenant is scope, not identity: it stays `opt.Tenant` and defaults to the client tenant or `api.WithTenant`.
* There is exactly one options struct, always last, named `<Method>Options` (`restrictedroles.ListOptions`, not `Options`), declared in the service's package (an alias is fine), passed by value, not variadic, and the parameter is named `opt` in every exported service method, `ListAll` and the helpers that return more than one value (`identity.Search`, `Detect`, `PollEnroll`) included (`TestAPISurfaceRules` checks the name; the variadic functional options of `GeneratePassword` are not an options struct). The zero value means defaults. An empty struct is fine: a later v2.x can add a field without breaking callers.
* The body is `opt.Body any` (any JSON value, `json.RawMessage`, a jsonmodels value, a map). Typed fields of the same struct (`Name`, `Type`, `Fragments`, `Source`, ...) are applied over `Body`. With only `Body` set the request body is the JSON encoding of `Body`. There are no `...Raw` methods.
* The same general shape applies to every other method which sends a request (`Assign`, `Enable`, `Deploy`, `GetByTag`, `UpdateBulk`, `DeleteMany`, ...): `(ctx, <identity string>..., opt <Method>Options)`. `ResolveID` and `Subscribe*` are not request methods in this sense. Path identity is positional, body fields go in `opt`.

**R2 References are strings.** A reference is a `string`: an id, or a resolver form (`name:`, `ext:<type>:<id>`, `query:`, or a prefix registered with `RegisterResolver`). Package functions build them and return `string` (`managedobjects.ByName`, `ByExternalID`, `ByQuery`, `ByID`, `ByDeviceName`, `firmwareversions.ByVersion`, `dtm.ByName`). There are no exported types whose name ends in `Ref` and no `NewRef`.

**R3 One resolver signature and one ambiguity error.** `ResolveID(ctx context.Context, <parent string>..., ref string, meta map[string]any) (string, error)`; `meta` may be nil, the results are unnamed, the tenant (user groups, trusted certificates) comes from the context (`api.WithTenant`) or the client. The repository `Resolver` types are unexported. A reference which matches more than one resource returns `*core.AmbiguousError` (`errors.Is(err, core.ErrAmbiguous)`). Users, user roles, tenants and binaries resolve by name: a user or role name without a wildcard is its id and is returned without a request, a `*` wildcard (case-insensitive) is looked up and must match exactly one resource. Tenants are found by id, domain or company name, binaries by id or name; a not found error is a 404 `core.Error` (`core.IsNotFound`).

**R4 One iterator type.** Every `ListAll` and `ListAll<Noun>` returns `*pagination.Iterator[T]`, and no other method returns one except a method whose name ends in `Stream` (`ManagedObjects.CreateBulkStream` and `UpdateBulkStream` take their items in `opt.Items`, a sequence, and stream the created or updated objects batch by batch). A method whose name ends in `Stream` returns `*pagination.Iterator[T]`; the realtime `SubscribeStream` methods are the other streams and return a typed stream. No package declares an alias of the iterator.

**R5 Same concept, same option field.** The tenant is `Tenant string`. Device filters keep the REST parameter names (`Source`, `DeviceID`, `AgentID`) and are strings; the device of the remote access configurations (`RemoteAccess.Configurations.List(ctx, device, opt)`, `Get`, `Create`, ...) and the managed object of `Users.DevicePermissions.GetDevicePermissions` and `UpdateDevicePermissions` are positional and resolved like them (`name:`, `ext:`, `query:`). A cascade flag is named after its query parameter and `ForceCascade` is `*bool`, where nil keeps the package default. A status filter uses the typed enum of package `types`, and so does every other option field whose query parameter has an enum there: `applications.ListOptions.Type` is `[]types.ApplicationType` (sent as one comma-separated value) and `Availability` is `types.ApplicationAvailability`, `measurements.ListSeriesOptions.AggregationFunction` is `[]types.MeasurementAggregationFunction`, `registration.RegisterOptions.AuthType` is `types.BulkRegistrationAuthType`. `TestAPISurfaceRules` pins these fields. A duration is a `time.Duration` (`notification2.CreateTokenOptions.ExpiresIn`, which the SDK sends as whole minutes, rounded up) and a calendar date is a `time.Time` (`devicestatistics.ListMonthlyOptions.Date`, sent as its own calendar day `2006-01-02`; a zero date fails before the request with `ErrEmptyID`). The device of `RemoteAccess.Configurations.Detect(ctx, device, opt)` is positional.

**R6 One home per concept.** Configuration dumps are managed by `Client.Repository.Configuration` only. Typed enums of the platform are declared once, in package `types`, and the getters of `jsonmodels` types return them: `Application.Type()` is a `types.ApplicationType` and `BulkOperation.Status()` a `types.BulkOperationStatus`. A getter named `Status`, `Severity`, `Type` or `GeneralStatus` which returns `string` is a free-form platform property and a permanent entry with a reason (`ManagedObject.Type()`). There are no `applications.TypeHosted`, `plugins.ApplicationTypeHosted` or `registration.AuthTypeBasic` constants beside `types` (`TestAPISurfaceRules` fails for a named string type with constants anywhere else; the SDK's own concepts, such as `pagination.StrategyKind` and `op.Status`, are permanent entries with a reason). Package `api/model` has no copy of a `jsonmodels` struct unless it is a request type a service uses.

**R7 Method names.** A method which returns raw bytes is `Download`, `Download<Noun>` or `Export`. A method which returns one item is `Get` or `GetBy<Noun>` (`Applications.Versions.GetByVersion`, `GetByTag`; `users.GetByUsername`), and a method named `List...` that is not `ListAll...` returns a page: `TestAPISurfaceRules` reads the body of every `List...` method for a collection read, and the one-document reads that keep the name (`restrictedroles.List`, `ListSeries`) are permanent entries with a reason. A write on many items in one request is `<Verb>Many` with `<Verb>ManyOptions` (`Alarms.DeleteMany` and `UpdateMany` by filter, `Measurements.CreateMany` and `TrustedCertificates.CreateMany` with a list body); `<Verb>Bulk` is only for an endpoint the platform calls bulk (`ManagedObjects.CreateBulk`). No exported service method ends in `List` other than `List` itself. `All` appears in the name of a list method only as the `ListAll` prefix. A method which is not a list (it is not named `List...` and does not return an iterator) may have `All` in its name when that is the name of the platform operation (`Users.LogoutAllUsers`, `logoutAllUsers` of the Cumulocity API, which ends every session of a tenant); the test checks that the method is not a list, the reviewer checks the operation name. Get-or-create and upsert are the two methods `GetOrCreate(ctx, <parent string>..., ref string, opt CreateOptions)` and `Upsert(ctx, <parent string>..., ref string, opt CreateOptions)`; `ref` is the lookup (a reference form) and `opt` is what `Create` would send. A service with a single resource (`TrustedCertificates.CertificateAuthority`) has no `ref`. Four methods (three reasons) have none because the SDK has nothing to look up by a reference, and are permanent entries of the shape test: `Alarms.Upsert(ctx, opt)` (the platform matches the alarm by source and type in the body), `GetOrCreate` and `Upsert` of the digital twin definitions (`DigitalTwin.Definitions.Properties`, `Assets`, ...) (the definition is found by the identifier and, for property definitions, the contexts in `opt.Body`), and `SmartRestTemplates.Upsert` (the collection is found by its external id, which is `opt.Name`). `RetentionRules.Upsert(ctx, opt)` has none either: a rule is found by the `dataType`, `fragmentType`, `type` and `source` in `opt.Body`. Realtime subscriptions are `SubscribeStream(ctx, <device string>, opt SubscribeStreamOptions)` (an alias of `stream.Options`: `Actions` and `MaxMessages`; `Notification2` takes a struct that embeds `ClientOptions` and `stream.Options`, `realtime.Client` takes the patterns as a slice) and return a `stream.Stream[T]` that is read with `Items` only; `TestServiceShape` checks the last parameter.

**R8 Context helpers.** A boolean switch is `WithX(ctx, enabled bool)` with a getter `IsX(ctx) bool`. A value a wrapper needs to read back has `XFromContext(ctx) (T, bool)`, like `TenantFromContext`.

**R9 Sub-services and constructors.** A nested service is an exported named field of pointer type. A service struct does not embed another service and does not export helpers such as resolvers. Constructors which take internal types (`NewService(*httpcore.Service, ...)`) are not exported; `api.NewClient` is the entry point.

**R10 A response which is not 2xx is an error, and an empty identity is an error, not a request.** A service method returns a result with `Err` set for every status outside 200-299 and for a reference which resolves to nothing. It never turns that into a success on its own: `Delete`, `Unassign` and `Unsubscribe` of something missing return the 404, `Create`, `Assign` and `Subscribe` of something that exists return the 409. The caller opts in with `Result.IgnoreNotFound()`, `Result.IgnoreConflict()` or `op.IgnoreStatusCodes(r, ...)`. `TestAPISurfaceRules` finds an exported method which returns the result of an `Ignore*` call, and `TestNoSwallowedStatus` calls every such method against a server which answers 404 (or 409) to everything. A method called with an empty or blank id (or a path with an unresolved `{name}` placeholder) fails before any request is built or reported to a dry-run handler, with `errors.Is(err, api.ErrEmptyID)`, `Status == op.StatusFailed` and `Retryable == false`; `{tenantId}` is exempt because the client fills it. `TestEmptyIDFailsBeforeRequest` calls every id-taking method with `""` and `" "`; its exception table holds only `permanent:` entries.

The inventory family (managed objects, devices, agents, device groups, device profiles, smart groups, the child services and the repository services) has R1, and `GetOrCreate` and `Upsert` as R7 says. `GetOrCreate` exists on managed objects, devices, agents, device groups, device profiles, smart groups and the repository services; `Upsert` exists on the repository services and on managed objects, devices, agents, device groups, device profiles and smart groups. The four scoped services look a name up with their own resolver, so `DeviceGroups.GetOrCreate(ctx, "name:Plant A", ...)` does not return a device with that name. The methods are: `Create(ctx, managedobjects.CreateOptions{Body: body})` is the raw form (typed `Name`, `Type` and `Fragments` go over the `Body`), and `GetOrCreate(ctx, ref, opt)` and `Upsert(ctx, ref, opt)` take the lookup as `ref` (`managedobjects.ByName`, `ByExternalID`, `ByQuery`, `softwareitems.ByName`, `firmwareversions.ByVersion`, ...) and what `Create` would send as `opt`.

An inventory list that is sent with a query folds the filters the platform ignores into it. The live matrix `TestLive_InventoryQueryMatrix` sends every filter of GET /inventory/managedObjects with `q` and with `query`, each with a control request without a query, and the platform ignores `type`, `fragmentType`, `owner`, `childDeviceId`, `childAdditionId`, `childAssetId` and `ids` next to a query, while `text` and `onlyRoots` are applied. A query-language condition on the child references (`childAdditions.references.managedObject.id eq '<id>'` and the same for assets and devices) matches nothing, so the child filters and `ids` cannot be folded.

| Method | `Type`, `FragmentType` | `Owner` | `IDs`, `ChildDeviceID`, `ChildAdditionID`, `ChildAssetID` | `Text`, `OnlyRoots` |
|---|---|---|---|---|
| `Devices.List`, `ListAll` (always send `q`) | folded | not a field | `IDs` fails | sent |
| `Devices.Find` with a `Query` | folded | not a field | `IDs` fails | not fields |
| `Agents.List`, `ListAll` with a `Query` | folded | not a field | not fields | not fields |
| `ManagedObjects.List`, `ListAll`, `Count` with `Query` or `DeviceQuery` | folded | folded | each fails | sent |
| `DeviceGroups`, `DeviceProfiles`, `SmartGroups` `List`, `ListAll` with a `Query` | folded | not a field | not fields | not fields |

A method that fails returns `op.Failed` with an error that names the field and the query field and sends no request. Without a query every filter is sent as it is. `TestAPISurfaceRules` fails when an options type with a query field and a filter field has no `inventoryfold` call in its package (the Digital Twin Manager options are permanent exceptions: another API with its own query).

The time series and file services (alarms, events, measurements, operations, binaries, event binaries, bulk operations and audit records) have R1 too: `Get`, `Delete` and `Download` take an empty `GetOptions`, `DeleteOptions` or `DownloadOptions`, `Update` takes `UpdateOptions{Body: body}`, and the `CreateOptions` of alarms, events, measurements and operations have a `Body` over which the typed fields (`Source`, `Type`, `Text`, ...) are applied (`alarms.Upsert(ctx, opt)` takes the same options and has no `ref`). The uploads of binaries and event binaries take `CreateOptions` and `UpdateOptions`, which have the fields of `core.UploadFileOptions`.

An upload without a source fails before anything is built: when the options set neither `FilePath` nor `Reader`, the method returns `op.Failed(core.ErrNoUploadSource, false)` and sends no request (`core.UploadFileOptions.Validate` is the check; `TestZeroUploadOptions` calls every upload method with zero options). The repository `Create`, `GetOrCreate` and `Upsert` and `managedobjects.CreateWithBinary` are the documented exceptions: an empty file means "no upload".

Only option fields with a `url` tag name reach the query string. A field which holds a path segment or a body value is tagged `url:"-"`, and a secret (a password, a token) is never in the query. `TestNoFieldNamesInQuery` and the go/ast rule of `TestAPISurfaceRules` enforce it.

The remaining core services have R1 too (users, user groups, user roles, trusted certificates, tenants and their options, identity, remote access configurations, applications, microservices, login options, UI plugins, Notification 2.0, features, retention rules, SMART REST templates, the data services and the digital twin manager). The identity moved out of the options into positional parameters: `Users.Get(ctx, "alice", users.GetOptions{})`, `UserGroups.Delete(ctx, usergroups.ByName("admins"), usergroups.DeleteOptions{})`, `TrustedCertificates.Get(ctx, fingerprint, opt)`, `Tenants.Options.Get(ctx, "c8y", "key1", opt)`, `Identity.Get(ctx, "c8y_Serial", "ABC-123", identity.GetOptions{})`, `RemoteAccess.Configurations.Get(ctx, device, configurationID, opt)`. The body is `opt.Body`: `Users.Create(ctx, users.CreateOptions{Body: body})`. The `CreateRaw`, `UpdateRaw`, `CreateTokenRaw` and `CreateCredentialsRaw` of device requests and Notification 2.0 are deleted: `Create(ctx, registration.CreateOptions{Body: body})` is the raw form, the typed fields which are set go over the `Body`, and a reference in the body (`groupId`, `source.id`) is still resolved. `Identity.Create` takes the fields of the request body (`ExternalID`, `Type`) as `identity.CreateOptions`, because they are the whole body. In `dtm`, `Assets.GetOrCreate` and `Assets.Upsert` take the external id as `externalID` and the annotations in `opt.Annotations` (`SubAssets.GetOrCreate` takes the parent and the external id). The definition services (`DigitalTwin.Definitions.Properties`, ...) keep their `GetDefinitionOptions`, `UpdateDefinitionOptions` and `DeleteDefinitionOptions`, because the assets (`AssetService`) of the same package declare `GetOptions`, `UpdateOptions` and `DeleteOptions` with other fields, and one type of one name cannot serve both; they are permanent entries of the exception table.

The membership services (`UserGroups.Users`, `UserRoles.Users`, `UserRoles.Groups`) take the outer resource and the member as positional references, outermost first, and build the reference body themselves:

```go
// add a user to a group; the SDK sends {"user":{"self":"<self link of the user>"}}
if err := client.UserGroups.Users.AssignUser(ctx, "name:admins", "peterpi@example.com", groupusers.AssignUserOptions{}).Err; err != nil {
    return err
}
// assign a role to a user: {"role":{"self":"<self link of the role>"}}
if err := client.UserRoles.Users.AssignRole(ctx, "peterpi@example.com", "ROLE_ALARM_READ", userrolesusers.AssignRoleOptions{}).Err; err != nil {
    return err
}
if err := client.UserGroups.Users.UnassignUser(ctx, "name:admins", "peterpi@example.com", groupusers.UnassignUserOptions{}).Err; err != nil {
    return err
}
```

A group is an id or `name:<name>` (one `groupByName` request), a user an id, a self link or a name with `*` wildcards, a role an id, a self link or a name with wildcards. A self link is sent unchanged and an id is turned into the self link in the tenant of the call without a request. An empty member sends `opt.Body` as it is, for a body with its own `user.self` or `role.self`. `Users.GetByUsername(ctx, username, opt)` and `UserGroups.GetByName(ctx, name, opt)` are single lookups (one request); `Get` with a `name:` reference resolves the name first and then gets the group by id.

Go names follow the initialisms: `ID`, `IDs`, `URL`, `URI`, `JSON`, `HTTP`, `API` and `Username` (`TenantID()`, `ExternalIDs`, `JWKSURI`, `GetEndpointURL`), package names are lower case without an underscore, and the parameter names of exported functions are lower case. `TestAPISurfaceRules` checks all three. Utility packages which only the SDK uses (the websocket proxy and adapters, the wildcard matcher, the zip helpers, the microservice builder) are under `internal/`; `tools/scripts/check-api-surface.sh` keeps them out of `pkg/`.

One fact about the other methods holds:

* The software and firmware `CreateVersion` / `CreatePatch` are not duplicates of `Create`: `Create(ctx, parentID, opt)` adds a version or patch to an item that exists, while `CreateVersion` / `CreatePatch` first look up or create the item and upload the file.

#### Options and filters in use

Operations take an options struct for their parameters, with the pagination fields next to the service-specific ones:

```go
result := client.Operations.List(ctx, operations.ListOptions{
    DeviceID: "12345",
    Status:   "PENDING",
    PaginationOptions: pagination.PaginationOptions{
        PageSize:    50,
        CurrentPage: 1,
    },
})
```

## MQTT

`pkg/c8y/mqtt` follows the rules above where they fit:

- `Subscribe` returns a `*stream.Stream[Message]`, never nil. A subscription which could not start reports it with `Err`, and `Items` yields it once (`stream.Config.Err`).
- Errors are `*mqtt.Error` with the operation, the endpoint, the client ID, the reason code and a hint. Test with `errors.Is` and the sentinels (`mqtt.ErrNotAuthorized`, `mqtt.ErrReplaced`, ...). The error of the library is not part of the API.
- The zero value of `Message.QoS` is the default, QoS 1. `mqtt.AtMostOnce` (-1) sends with QoS 0, and 2 sends with QoS 2 on Core MQTT.
- No type of an MQTT library is in the exported API, and `pkg/c8y/api` does not import the package.
- `api.WithDryRun` connects and sends nothing.

## Advanced Patterns

### Upsert of a resource which is not a managed object

`Users`, `UserGroups`, `Tenants.Options`, `RetentionRules`, `Applications` and `RemoteAccess.Configurations` have an `Upsert` whose `UpsertOptions` hold `Body`, `KeepExisting` and what the resource needs (`Tenant`, `Owner`, `CreateFragments`). The shared rules are in `pkg/c8y/internal/upsert` (`Keyed`):

| Resource | Found by | Not part of an update |
|---|---|---|
| `Users.Upsert(ctx, userName, opt)` | the user name | `userName`, `password`, `sendPasswordResetEmail`, `shouldResetPassword` |
| `UserGroups.Upsert(ctx, name, opt)` | the name | (the name is sent, as the platform needs it) |
| `Tenants.Options.Upsert(ctx, category, key, opt)` | category and key | `category`, `key` |
| `RetentionRules.Upsert(ctx, opt)` | `dataType`, `fragmentType`, `type` and `source` of the body | (sent as they are, from the current rule) |
| `Applications.Upsert(ctx, ref, opt)` | name, type and owner | `name`, `type`, `owner` |
| `RemoteAccess.Configurations.Upsert(ctx, device, name, opt)` | name and protocol of a device | (the whole current configuration is sent) |

The result is `op.StatusCreated`, `op.StatusUpdated` or `op.StatusSkipped` (nothing would change, or `KeepExisting`), and `Meta["found"]` says whether it existed. A lookup which fails, matches more than one resource or returns another one ends the call with nothing sent. A create which answers 409 looks the resource up once more. A value which the platform hides or encrypts (`resourcesPassword`, `password`, `privateKey`, an encrypted tenant option) is sent each time it is given. A remote access configuration with a password or private key is only updated when it is given again, as the platform does not accept the update without it. `CreateFragments` are merged over the body of a create, as for `ManagedObjects.Upsert`.

Some resources have limits of their own:

| Method | Key | An existing one with other values |
|---|---|---|
| `Identity.Upsert(ctx, id, opt)` | external id type and value | `api.ErrConflict` when it is bound to another managed object. It is never moved |
| `TrustedCertificates.CertificateAuthority.Upsert(ctx, opt)` | the tenant has at most one | updates the settings which are set |
| `TrustedCertificates.Upsert(ctx, opt)` | fingerprint of `certInPemFormat` (`trustedcertificates.Fingerprint`) | updates `name`, `status` and `autoRegistrationEnabled` |
| `Notification2.Upsert(ctx, opt)` | name, context and source | `notification2.ErrSubscriptionDiffers`, or with `Replace` delete and create (the old one is created again when the create fails) |
| `Tenants.Upsert(ctx, domain, opt)` | domain | updates what is given, never `domain`, `id`, `adminName`, `adminPass`, `sendPasswordResetEmail` or a read-only property |
| `UserGroups.Users.Upsert(ctx, group, user, opt)` | group and user | none: a member is `op.StatusSkipped` |

### GetOrCreate Pattern

Idempotent operations that create if not exists:

```go
// The ref is the lookup: managedobjects.ByName, ByExternalID (the identity is
// created together with the managed object), ByQuery or an id. The options are
// what Create would send.
result := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByName("my-device"),
    managedobjects.CreateOptions{
        Type: "c8y_Device",
        Fragments: []model.Fragment{model.Frag("c8y_IsDevice", map[string]any{})},
        // Body: additional properties...
    })

// Result.Status indicates what happened
switch result.Status {
case op.StatusOK:
    fmt.Println("Already existed:", result.Data.ID())
case op.StatusCreated:
    fmt.Println("Created new:", result.Data.ID())
case op.StatusFailed:
    return result.Err
}
```

### Custom Request Modification

Per-request headers and query parameters are set on the context:

```go
ctx = api.WithExtraHeaders(ctx, map[string]string{"X-Custom-Header": "value"})
ctx = api.WithExtraQueryParams(ctx, url.Values{"withChildren": []string{"true"}})
result := client.ManagedObjects.Get(ctx, "12345", managedobjects.GetOptions{})
```

`api.ExtraHeadersFromContext(ctx)` and `api.ExtraQueryParamsFromContext(ctx)` read them back; the second return value is false when none is set.

Every switch of the request context has the same two functions, `WithX(ctx, enabled bool)` and `IsX(ctx) bool`: `WithDryRun`, `WithDeferredExecution`, `WithMockResponses`, `WithRedactHeaders`, `WithNoAuth`, `WithNoAccept` and `WithApprovalScope`. A value is read back with `XFromContext(ctx) (T, bool)`: `TenantFromContext`, `ProcessingModeFromContext`, `ExtraHeadersFromContext`, `ExtraQueryParamsFromContext`. `WithProcessingModePersistent`, `WithProcessingModeTransient`, `WithProcessingModeQuiescent` and `WithProcessingModeCEP` are shortcuts of `WithProcessingMode`.

To change every request a client sends, use `api.Middleware`, a standard
`http.RoundTripper` wrapper:

```go
client, err := api.NewClient(api.ClientOptions{
    BaseURL:    "https://example.cumulocity.com",
    Middleware: []api.Middleware{api.CountRequests(&requests)},
})
```

### Request hook, transfer progress and raw requests

A request hook sees the final `*http.Request` of every call made with the context, typed or raw, once per attempt and also for dry runs. It can change headers or the URL, replace the body, or abort the request by returning an error. Progress callbacks are built on it:

```go
ctx = api.WithRequestHook(ctx, func(req *http.Request) error {
    req.Header.Set("X-Trace", "abc")
    return nil
})
ctx = api.WithUploadProgress(ctx, func(read, total int64) { /* request body bytes sent */ })
ctx = api.WithDownloadProgress(ctx, func(read, total int64) { /* response body bytes read */ })
```

For the file size of a typed upload (binaries, event binaries, applications, firmware, software) set `UploadFileOptions.Progress`. `total` is -1 when the size is not known.

`Client.Request(ctx, api.RequestOptions{...})` calls an endpoint which has no service method and returns an `op.Result[jsondoc.JSONDoc]`. It shares authentication, middleware, dry run and error handling with the typed services. The result keeps the raw body (`Response`), the response headers (`Header`), the status (`HTTPStatus`) and the request that was sent (`Request`, also in a dry run), so it is the only raw API: there is no separate raw result type. The response body is buffered, unless `RequestOptions.Output` (an `io.Writer`) is set: then a successful (below 400) body is copied to it as it is read, `Result.Response` stays empty and `OnResponse` sees an empty body, a failed write is the error of the result, and an error response is still buffered so the error keeps its message. See `ExampleWithRequestHook` and `ExampleClient_Request_uploadProgress`.

There is no escape hatch to the HTTP library: `Client.Resty()` was removed, so no exported signature, field or error value names a resty type (`task check-api-surface` has no exception). Use `Middleware`, the `RequestOptions` hooks and `RequestOptions.Output`.

### Client lifecycle

`api.NewClient` and `api.NewClientFromEnvironment` do no I/O and start no goroutine. The tenant is looked up on the first request whose path needs `{tenantId}` and for which no tenant is known (one `GET /tenant/currentTenant`, shared by concurrent requests, cancelled with the context of the request but without its options; a failure is the error of that request and is not cached). The realtime client is created on the first `Client.Realtime()` or `SubscribeStream`. `Client.Close()` stops what the client started; it is idempotent and safe from several goroutines. After `Close`, requests still work and a new websocket connection fails with `api.ErrClientClosed`.

### Retry and Idempotency

The Result type tracks retry behavior:

```go
result := client.Operations.Update(ctx, id, operations.UpdateOptions{Status: "SUCCESSFUL"})

// Retryable: sending the same request again is safe and may succeed. An update
// is a PUT, so a timeout or a 5xx qualifies.
if result.Err != nil && result.Retryable {
    result = client.Operations.Update(ctx, id, operations.UpdateOptions{Status: "SUCCESSFUL"})
}

// Check if operation is idempotent (GET, PUT, DELETE, ... but not POST)
if result.Idempotent {
    // Same request can be sent multiple times safely
}

// result.Attempts counts every time the request was sent, so it is 3 after two retries.
// result.RequestID is the X-Request-ID response header, empty if the server sent none.
```

The client retries failed requests itself (`ClientOptions.Retry`); `Retryable` tells whether a failed result is safe to send again after that.

For a `Create` (a POST) the answer is `false` after a 500, a 502 or a timeout, because the platform may have created the resource. Do not resend it blindly: look the resource up first, for example with `GetOrCreate` (inventory family), or search for the marker you put into it (a `type` and a time). A 429, a 503 with `Retry-After`, an open circuit and a refused connection mean nothing was processed, so `Retryable` is `true` for every method.

The rule is written down in the SDK (`api.RetryOptions`), not inherited from the HTTP library. Cumulocity has no idempotency key, so a POST which reached the server before a gateway error would otherwise create a second alarm, event or operation:

| Request | Retried on |
|---|---|
| GET, HEAD, OPTIONS, PUT, DELETE | a network error (not a TLS certificate error, too many redirects, an invalid URL scheme or header, or a canceled context; a refused connection and an unknown host only with an explicit `Count`), 429, 5xx except 501 |
| POST, PATCH | 429, and 503 with a `Retry-After` header (the server says it did not process the request) |
| POST, PATCH with `RetryOptions.RetryNonIdempotent` | the same as GET |
| bulk requests (managed object bulk create and update, trusted certificates in bulk, measurements created as a list) | the same as a POST, also the bulk update (a PUT): 429, 503 with `Retry-After`, and every retryable status with `RetryNonIdempotent` |
| uploads (binaries, event binaries, applications, microservices, certificate revocation lists, `Client.Request` with `FormData`) | the rule of the method (POST or PUT). The content is sent in full again: a `FilePath` is opened again and a reader which can seek is rewound. A reader without Seek, or a pipe or a device (such as `os.Stdin`), cannot be read again: the upload is sent once and its failure is not `Retryable` |
| bulk registration (`Devices.Registration.CreateBulk` and `Register`) | never: it is sent once. A 429 or a 503 with `Retry-After` gives a `Retryable` result |
| any request whose error response names a batch item (`core.BatchError`) | never, also with `RetryNonIdempotent`: some items may be written |

4xx responses other than 429 are never retried. A 401 renews an expired or revoked token and sends GET, HEAD, OPTIONS, PUT and DELETE requests again once; a POST or PATCH is not sent again after a 401 (the server rejected it, so a resend would be safe; this may be widened later). `Retry-After` of a 429 or 503 response is honoured instead of the back-off. A retried measurement collection on a plain 500 (with `RetryNonIdempotent`) may write duplicates. When the context of a call ends while the client waits for a retry, the error is `context deadline exceeded (last attempt: <error of the last attempt>)`; `errors.Is` matches both the context error and the cause.

Defaults of `ClientOptions.Retry == nil`: 3 retries, waiting 2 s to 30 s between them, no circuit breaker, no request timeout (there is no default: set `ClientOptions.Timeout` for each attempt, or a context deadline for the whole call, retries and waits included). Every field of `RetryOptions` keeps its default when it is 0, so `RetryOptions{}` retries like `nil`, and `RetryOptions{WaitMin: time.Millisecond}` only shortens the first wait. `RetryOptions{Count: api.RetryNone}` (or any negative `Count`) sends every request once. A `Retry-After` header of a 429 or 503 is waited for up to `RetryOptions.RetryAfterMax` (default 2 minutes; negative: no cap). A response which asks for a longer wait is not retried: the call returns it at once, and `Error.RetryAfter()` tells the wait. The circuit breaker is opt-in (`RetryOptions.CircuitBreaker = &api.CircuitBreakerOptions{Enabled: true}`); a request it rejects fails with `api.ErrCircuitOpen`, which `api.IsTemporary` reports as worth sending again later.

### User-Agent

Requests and websocket upgrades send `User-Agent: go-c8y/<module version> (<go version>; <os>/<arch>)`, for example `go-c8y/v2.0.0 (go1.27; linux/amd64)` (`(devel)` instead of the version for a build inside the module or with a local `replace`). `ClientOptions.UserAgent` replaces it completely and is sent as it is; `Client.UserAgent()` returns what is sent. `X-Application` is always `go-client`.

## Error Handling

### Error Values

Errors are `*api.Error` (an alias of `core.Error`) values carrying the HTTP status, the Cumulocity error type and message, and the raw body. The SDK provides sentinels for common statuses:

```go
var (
    ErrBadRequest          = Error{Code: 400}
    ErrUnauthorized        = Error{Code: 401}
    ErrForbidden           = Error{Code: 403}
    ErrNotFound            = Error{Code: 404}
    ErrConflict            = Error{Code: 409}
    ErrUnprocessableEntity = Error{Code: 422}
    ErrTooManyRequests     = Error{Code: 429}
    ErrServer500           = Error{Code: 500} // also 501, 502, 503
)
```

### Checking errors

Match an error by status with `errors.Is`, or use the helpers, which also see through `fmt.Errorf("...: %w", err)` wrapping:

```go
result := client.Alarms.Get(ctx, id, alarms.GetOptions{})
switch {
case errors.Is(result.Err, api.ErrNotFound): // same as api.IsNotFound(result.Err)
    // the alarm does not exist
case api.IsUnauthorized(result.Err), api.IsForbidden(result.Err):
    // bad credentials or missing permissions
case api.IsConflict(result.Err):
    // the resource already exists
case result.Err != nil:
    if code, ok := api.StatusCode(result.Err); ok {
        log.Printf("request failed with HTTP %d", code)
    }
}
```

Notes:

* The status is available for every HTTP error response, also when the body is not JSON (an HTML page from a proxy, plain text, or an empty body). The message then falls back to the status text.
* A lookup of the first item returns `(item, error)` with this error when nothing matches (`Result.First()`, `Microservices.FindFirst`, `DigitalTwin` definition `Find`). A `bool` is not used to report "not found".
* "Not found" is one concept. `errors.Is(err, api.ErrNotFound)` is true for a real 404, for "no result" from `Result.First()` on an empty collection (`op.ErrNotFound`), and for the not-found errors the SDK builds itself, such as when looking up an item by name (`core.ErrNotFound`).
* A name which matches nothing (`ManagedObjects.Get` with `ByName`, `ResolveID` of any service) returns an error for which `errors.Is(err, api.ErrNameNotFound)` is true. `api.NameNotFound(err)` returns the kind of resource and the name, or use `errors.As` with `*api.NameNotFoundError`. It is also a 404, so `api.IsNotFound` is true. The remote access `Configurations.ResolveID` returns `*remoteaccess_configurations.ConfigurationNotFoundError`, which matches `remoteaccess_configurations.ErrConfigurationNotFound` and `api.ErrNameNotFound` too.
* A reference which matches more than one resource (a user, tenant or binary name with a `*` wildcard, a `name:` or `query:` reference of an asset) returns a `*api.AmbiguousError` (`errors.As`) with the kind of resource, the reference and the ids of the matches. `errors.Is(err, api.ErrAmbiguous)` and `api.IsAmbiguous(err)` are true for it, also when it is wrapped in a `*api.LookupError`. Its message is `ambiguous <resource> "<reference>": <n> matches (<ids>)`, and for assets `asset reference matches more than one asset: <reference>`.
* A `query:` reference which matches nothing (agents, device groups, smart groups and device profiles) is a 404 as well (`api.IsNotFound`), but not a `NameNotFoundError`: there is no name to report. A reference which is empty or has an unknown scheme fails with `empty <resource> reference` or `unknown <resource> resolver scheme: "<scheme>"`, wrapped in a `*core.LookupError` like every error of a lookup. The metadata of a lookup has `source` "name" or "query". An `ext:` reference to an object of another kind is a `*core.WrongKindError` and not a 404, so a get-or-create does not create a second object.
* An error which happens while a reference is resolved (the request which looks the name up fails, or finds nothing) is a `*api.LookupError` (`errors.As`, or `api.IsLookupError`), with the kind of resource and the reference. This tells it apart from an error of the request the caller asked for, for example a connection error while resolving the device name of `Alarms.List`. The error of the lookup stays reachable with `errors.Is` and `errors.As`, and its message does not change.
* `api.StatusCode(err)` returns `ok == false` for errors without an HTTP status, such as a transport failure or a validation error. Their `Code` is 0 (there is no invented code); the cause is reachable with `errors.Unwrap`. Use `api.IsTimeout(err)` for timeouts, `api.IsRateLimited(err)` for 429, `api.IsServerError(err)` for 5xx and `api.IsTemporary(err)` for anything worth sending again (timeouts, 429, 5xx, connection failures; not a canceled context).
* `errors.As` finds the error as `*api.Error` or as `api.Error`. `Error.Method()`, `Error.Path()`, `Error.Header(key)` and `Error.RetryAfter()` describe the request which failed; `Error.Info` holds the link to the description which Cumulocity sends. The text of an error is `GET /path: [404] type: message`, with empty parts left out, and is not meant to be matched.
* Library code never exits or panics on a runtime failure. The realtime and notification2 clients return connection and handshake errors from `Connect`. See `Client.Err()` of the realtime client for failures which stop it later.

```go
// Check error status
if api.ErrHasStatus(result.Err, 404) {
    // Handle not found
}
```

### Deleting resources that do not exist

A response which is not 2xx is an error, for every method (rule R10). Deleting a resource that is already gone returns the 404: `Err` is not nil, `api.IsNotFound(result.Err)` is true and `Status == op.StatusFailed`. A reference which matches nothing (`name:gone`, an external id, a query) is a lookup error for which `api.IsNotFound` is true too, and no request is sent. Creating or assigning a resource that exists returns the 409 the same way.

Status and error agree: every result with an `Err` has `Status == op.StatusFailed` (or `op.StatusPartial` for a batch), and every `op.StatusFailed` result has an `Err`. Service code builds a failure with `op.Failed` or `op.FailedWithStatus` (a hand-built `op.Result{Err: ...}` outside package `op` fails `TestAPISurfaceRules`).

A caller who wants an idempotent call says so at the call site, with `IgnoreNotFound()`, `IgnoreConflict()` or `op.IgnoreStatusCodes(r, ...)`:

```go
result := client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{}).IgnoreNotFound()
if result.Err != nil {
    return result.Err // the delete failed for another reason
}
if result.Status == op.StatusSkipped {
    // the managed object did not exist; result.HTTPStatus is 404, or 0 for a lookup error
}

// an existing external id is not an error either
res := client.Identity.Create(ctx, id, identity.CreateOptions{ExternalID: "ext1"}).IgnoreConflict()
// res.Status == op.StatusDuplicate when it existed
```

`IgnoreNotFound` accepts a 404 response and a not-found lookup error and gives `op.StatusSkipped`; `IgnoreConflict` accepts a 409 and gives `op.StatusDuplicate`. `op.IgnoreStatusCodes(r, codes...)` does the same for the codes it is given: `op.StatusDuplicate` for 409 and `op.StatusSkipped` for any other code (a 422, a 403). All three set `Idempotent` and `Meta["ignoredStatus"]` and leave every other error alone. Methods which do several requests (`DeployHosted`, `GetOrCreate`, `Upsert`, `Deploy`) ignore a status in a step which is idempotent by design, and say so in their godoc.

### Error Information

Results provide comprehensive error context:

```go
result := client.Operations.Create(ctx, operations.CreateOptions{Body: op})
if result.Err != nil {
    fmt.Printf("Error: %v\n", result.Err)
    fmt.Printf("HTTP Status: %d\n", result.HTTPStatus)
    fmt.Printf("Retryable: %v\n", result.Retryable)
    fmt.Printf("Attempts: %d\n", result.Attempts)
    fmt.Printf("Duration: %v\n", result.Duration)
    
    // Access request that failed
    if result.Request != nil {
        fmt.Printf("Failed URL: %s\n", result.Request.URL)
    }
}
```

## Authentication

The v2 client supports multiple authentication methods via `ClientOptions`:

```go
// Username / password (OAI-Secure — exchanges credentials for a short-lived token)
client, err := api.NewClient(api.ClientOptions{
    BaseURL: "https://mytenant.cumulocity.com",
    Auth: authentication.AuthOptions{
        Username: "admin",
        Password: "secret",
    },
})

// Bearer token (skip login, use a pre-obtained token directly)
client, err := api.NewClient(api.ClientOptions{
    BaseURL: "https://mytenant.cumulocity.com",
    Auth: authentication.AuthOptions{
        Token: "eyJ...",
    },
})

// Client certificate
client, err := api.NewClient(api.ClientOptions{
    BaseURL: "https://mytenant.cumulocity.com",
    Auth: authentication.AuthOptions{
        Certificate:    "/path/to/cert.pem",
        CertificateKey: "/path/to/key.pem",
    },
})

// Populate from environment variables (C8Y_HOST, C8Y_TENANT, C8Y_USER, C8Y_PASSWORD, C8Y_TOKEN).
// What ClientOptions already sets (BaseURL, credentials) is kept.
client, err := api.NewClientFromEnvironment(api.ClientOptions{})
```

### LoginWithOptions

After creating a client, call `LoginWithOptions` to complete authentication and obtain a
session token. The `Method` and `Preference` fields control which flow is used:

```go
// Strict: exactly one method — fails if prerequisites are absent
_, err := client.LoginWithOptions(ctx, api.LoginOptions{
    Method: authentication.LoginMethodOAuth2Internal, // BASIC | OAUTH2_INTERNAL | CERTIFICATE | OAUTH2_DEVICE_FLOW | OAUTH2_BROWSER_FLOW
})

// Preference: ordered fallback list — unavailable methods are silently skipped
_, err := client.LoginWithOptions(ctx, api.LoginOptions{
    Preference: []authentication.LoginMethod{
        authentication.LoginMethodOAuth2Internal,
        authentication.LoginMethodOAuth2DeviceFlow,
    },
    OnSuccess: func(m authentication.LoginMethod) {
        fmt.Println("Logged in via:", m)
    },
})
```

### SSO — Browser Flow (Authorization Code)

```go
_, err := client.LoginWithOptions(ctx, api.LoginOptions{
    Method: authentication.LoginMethodOAuth2BrowserFlow,
    BrowserFlow: &api.BrowserFlowOptions{
        // Must match the redirect URI registered in the SSO provider.
        // Accepted forms: "127.0.0.1:5001", "127.0.0.1:5001/callback",
        // or "http://127.0.0.1:5001/callback" (explicit).
        CallbackURL: "http://127.0.0.1:5001/callback",
    },
})
```

### SSO — Device Flow (RFC 8628)

```go
_, err := client.LoginWithOptions(ctx, api.LoginOptions{
    Method: authentication.LoginMethodOAuth2DeviceFlow,
    DeviceFlow: &api.DeviceFlowOptions{
        // Zero-value causes OAuth2 endpoints to be auto-discovered.
        DisplayFunc: func(code *device.CodeResponse) error {
            fmt.Fprintf(os.Stderr, "Visit %s and enter code: %s\n",
                code.VerificationURI, code.UserCode)
            return nil
        },
    },
})
```

### TFA / MFA Callbacks (OAUTH2_INTERNAL)

```go
_, err := client.LoginWithOptions(ctx, api.LoginOptions{
    Method: authentication.LoginMethodOAuth2Internal,

    // Called once during first-time TOTP enrollment — display the QR code.
    QRCode: func(otpauthURL, secret string) {
        fmt.Println("Scan:", otpauthURL)
    },

    // Called interactively when a TOTP code is required.
    TOTPCode: func(ctx context.Context) (string, error) {
        fmt.Fprint(os.Stderr, "TOTP code: ")
        var code string
        fmt.Scan(&code)
        return code, nil
    },

    // Called when the server issues an SMS PIN challenge.
    SMSCode: func(ctx context.Context, ch api.SMSChallenge) (string, error) {
        fmt.Fprint(os.Stderr, "SMS PIN: ")
        var pin string
        fmt.Scan(&pin)
        return pin, nil
    },

    // Called when the server forces a password change at login time.
    PasswordChange: func(ctx context.Context, ch api.PasswordChangeChallenge) (string, string, error) {
        return "user@example.com", "newP@ssw0rd", nil
    },
})
```

See [examples/cli-login-preference/main.go](../examples/cli-login-preference/main.go) for a
complete, runnable demonstration of all login methods and callbacks.

### Certificate Login

`LoginMethodCertificate` exchanges a client certificate for an access token.
The transport depends on the private key, because the platform returns the
HTTPS token encrypted to the certificate's public key, which it can only do
securely for RSA keys:

| Key | Transport (default `CertificateTransportAuto`) |
|---|---|
| RSA | HTTPS: `POST /tenant/oauth/certificate` on the standard port; the JWE token (`RSA-OAEP-256` / `A256GCM`) is decrypted with the private key |
| EC, Ed25519 | mTLS: `POST /devicecontrol/deviceAccessToken` on `ClientOptions.MTLSPort` (default 8443) |

`Auto` never falls back from one transport to the other. Set
`AuthOptions.CertificateTransport` to `CertificateTransportHTTPS` or
`CertificateTransportMTLS` to force one; forcing HTTPS with a non-RSA key fails
before sending anything. If mTLS fails because port 8443 is blocked, the error
says so.

```go
client, err := api.NewClient(api.ClientOptions{
    BaseURL: "https://example.cumulocity.com",
    Auth: authentication.AuthOptions{
        Tenant:         "t12345",            // required for the HTTPS exchange
        Certificate:    "user.crt",          // file path or PEM (leaf or chain)
        CertificateKey: "user.key",
    },
})
_, err := client.LoginWithOptions(ctx, api.LoginOptions{
    Method:   authentication.LoginMethodCertificate,
    TOTPCode: promptForTOTP, // only needed when TFA is active for the user
})
```

The HTTPS exchange only works for accounts that opted in to certificate
authentication (`requiredAuthType` `CERTIFICATES`); device users need no
opt-in. `client.EnableCertificateAuth(ctx, api.EnableCertificateAuthOptions{})`
opts the current user (or, with `Target: api.CertificateAuthServiceUser`, a
microservice's service user) in. Because the platform cannot issue a
certificate token before the opt-in, it first checks the key and certificate
locally and verifies the chain against the tenant's trusted certificates. After
the switch, password logins stop working. To undo it: the "forgot password"
email flow for users, `Applications.ResetAuthType` by a tenant administrator for
service users.

For multi-tenant microservices whose service users use certificates, set
`ClientOptions.ContextCertificateSource` together with `ContextTokenExchange`:
per-tenant tokens then come from the certificate exchange instead of the
password.

## Migration from v1

### Key Differences

1. **Result type instead of direct returns**
   ```go
   // v1
   op, resp, err := client.Operation.Get(ctx, "12345")
   
   // v2
   result := client.Operations.Get(ctx, "12345", operations.GetOptions{})
   op := result.Data
   err := result.Err
   ```

2. **Service names (singular → plural)**
   ```go
   // v1: client.Operation, client.Measurement
   // v2: client.Operations, client.Measurements
   ```

3. **Options structs instead of variadic parameters**
   ```go
   // v1
   ops, resp, err := client.Operation.GetOperations(ctx, deviceID, WithStatus("PENDING"))
   
   // v2
   result := client.Operations.List(ctx, operations.ListOptions{
       DeviceID: deviceID,
       Status:   "PENDING",
   })
   ```

4. **JSONDoc models instead of structs**
   ```go
   // v1
   type Operation struct {
       ID     string `json:"id"`
       Status string `json:"status"`
   }
   
   // v2
   op := result.Data  // jsonmodels.Operation
   id := op.ID()      // Method access
   status := op.Status()
   ```

## Testing and Debugging

### Dry Run for Testing

```go
func TestOperationCreation(t *testing.T) {
    client := setupTestClient()
    ctx := api.WithDryRun(context.Background(), true)
    
    result := client.Operations.Create(ctx, operations.CreateOptions{
        DeviceID:    "test-device",
        Description: "Test operation",
    })
    
    // No HTTP request sent, but request is prepared
    assert.True(t, result.DryRun)
    assert.NotNil(t, result.Request)
    assert.Equal(t, "POST", result.Request.Method)
    assert.Contains(t, result.Request.URL.Path, "/devicecontrol/operations")
}
```

### Request Inspection

See [REQUEST_INSPECTION.md](./REQUEST_INSPECTION.md) for:
- Inspecting prepared requests
- Formatting as curl commands
- Logging request details
- Security considerations for header redaction

## Runnable examples

The package documentation of every service has a short usage snippet, and these `Example` functions run offline against the in-process fake server (they are tests, so they cannot go stale):

| Topic | Example |
|---|---|
| Managed objects: create, get, `ListAll`, `ResolveID` | `managedobjects.Example` |
| Alarms, events, measurements, operations | `alarms.Example`, `events.Example`, `measurements.Example`, `operations.Example` |
| Software item and version | `software.Example` |
| Applications | `applications.Example` |
| Users and `ResolveID` with a wildcard | `users.Example` |
| Pagination | `pagination.ExampleIterator` |
| Errors | `api.ExampleIsNotFound`, `api.Example_errorHandling` |
| Dry run | `api.ExampleWithDryRun`, `api.ExampleClient_Realtime` |
| Request hook and upload progress | `api.ExampleWithRequestHook`, `api.ExampleClient_Request_uploadProgress` |
| Authentication | `api.ExampleNewClient_withTokenSource` and the other `ExampleNewClient_*` |

## Related Documentation

- **[DEFERRED_EXECUTION.md](./DEFERRED_EXECUTION.md)** - Detailed guide on deferred execution pattern for user confirmation prompts
- **[DEVICE_RESOLVER_PATTERN.md](./DEVICE_RESOLVER_PATTERN.md)** - Device/managed object resolution architecture and implementation
- **[REQUEST_INSPECTION.md](./REQUEST_INSPECTION.md)** - Request inspection, dry run, and security considerations

## Implementation Status

Core features:
- [x] Generic Result type with rich metadata
- [x] JSONDoc models with flexible access
- [x] Context-based execution control (dry run, deferred execution)
- [x] Request inspection and debugging
- [x] Device resolver pattern
- [x] Pagination and iterators
- [x] Custom response unmarshaling
- [x] GetOrCreate patterns
- [x] Free-form request bodies
- [x] Custom request modification

Authentication:
- [x] Basic authentication
- [x] Bearer token authentication
- [x] OAuth2 / SSO — browser flow (Authorization Code)
- [x] OAuth2 / SSO — device flow (RFC 8628)
- [x] Client certificate authentication
- [x] TFA callbacks (TOTP, SMS PIN, QR enrollment, forced password change)
- [x] Ordered login-method preference list with automatic fallback
- [ ] Extensible token renewal

Services:
- [x] Operations (with device resolver)
- [x] ManagedObjects
- [x] Measurements (with device resolver)
- [x] Events (with device resolver)
- [x] Alarms (with device resolver)
- [x] Applications
- [x] Binaries
- [x] Users, Tenants, etc.
- [ ] Additional specialized services

Advanced features:
- [x] Composable services (Devices uses the client's ManagedObjects)
- [x] Upsert operations (`Upsert` on alarms and the repository services)
- [x] Middleware (`api.Middleware`)
- [ ] Response streaming for large datasets
