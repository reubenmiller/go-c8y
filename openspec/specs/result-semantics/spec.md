# result-semantics Specification

## Purpose
What a result says: a dry run is pure (nothing sent, `Skipped`, `DryRun`), generated getters and update fields use the typed enums, the device list never sends an empty `q`, a null fragment is sent, `Retryable` is the one retry answer, iterators keep their errors (`Seq` stops at the first, `Collect`), and a list result is documented as a page. Applied by the archived change honest-results.
## Requirements
### Requirement: Dry run is pure
A request made with `api.WithDryRun(ctx, true)` SHALL NOT be sent and SHALL return a result with `Status == op.StatusSkipped`, the zero value as `Data`, the request in `Request`, `DryRun == true` and a nil `Err`, unless the context also has `api.WithMockResponses(ctx, true)`, in which case `Data` holds the mock response and `DryRun` is still true. A method which uploads a file and then writes an item (`configuration.Update` with a `File`, `configuration.Create` and `firmwareitems.Create` with a `Body` and a `File`, `managedobjects.CreateWithBinary`) SHALL, in a dry run, report the upload as `POST /inventory/binaries` to the dry-run handler without sending it, SHALL write the placeholder url `{host}/inventory/binaries/{id}` into the body of the item, SHALL report the write, and SHALL NOT attempt to link the binary. Outside a dry run these methods SHALL upload once, without the request approver for the upload, and write the url of the uploaded binary. A dry run SHALL NOT send a request that changes data. The GET requests that resolve a reference (`name:`, `ext:`, `query:` and the scoped resolvers) and the lookup and read of a get-or-create SHALL be sent in a dry run, so that the dry run reports the write a real run would make; the docs of `api.WithDryRun` SHALL say so.

#### Scenario: Dry-run create
- **WHEN** a caller uses `client.ManagedObjects.Create(api.WithDryRun(ctx, true), managedobjects.CreateOptions{Name: "dev01"})`
- **THEN** the fake server records no request, `result.Status` is `op.StatusSkipped`, `result.Data.ID()` is `""`, `result.DryRun` is true and `result.Request.Method` is `POST`

#### Scenario: Dry run with mocks
- **WHEN** the same call uses `api.WithMockResponses(api.WithDryRun(ctx, true), true)`
- **THEN** `result.Data.ID()` is the mock id and `result.DryRun` is true

#### Scenario: Dry-run update with a file
- **WHEN** a caller uses `client.Repository.Configuration.Update(ctx, "1", configuration.UpdateOptions{Body: body, File: file})` with a dry-run context that has a dry-run handler
- **THEN** the fake server records no request, the handler gets `POST /inventory/binaries` and then `PUT /inventory/managedObjects/1` whose body has the url `{host}/inventory/binaries/{id}`, no child-addition request is reported, and `result.DryRun` is true

#### Scenario: Real update with a file
- **WHEN** the same call runs without a dry run and with a request approver
- **THEN** the fake server records one `POST /inventory/binaries`, the approver is not called for it, and the body of the update has the url of the uploaded binary

#### Scenario: Dry-run get-or-create of an existing device
- **WHEN** the fake server has a device with the external id `c8y_Serial`/`SN-1` and a caller uses `client.Devices.GetOrCreate(api.WithDryRun(ctx, true), "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "d1"})`
- **THEN** the fake server records the identity GET and the GET of the device and no POST, and the result has the device with `Meta["found"] == true`

#### Scenario: Dry-run get-or-create of a missing device
- **WHEN** the same call names `ext:c8y_Serial:SN-2`, which does not exist
- **THEN** the fake server records the identity GET only, the result is `op.StatusSkipped` with `DryRun == true`, and its `Request` is `POST /inventory/managedObjects` with `c8y_IsDevice`

### Requirement: Getters return the typed enum
A `jsonmodels` getter for a property with an OAS enum that has a counterpart in package `types` SHALL return that type, whether the getter is generated or written by hand. This includes `Application.Type()` (`types.ApplicationType`), `BulkOperation.Status()` (`types.BulkOperationStatus`) and `BulkOperation.GeneralStatus()` (`types.BulkOperationGeneralStatus`). An option field that filters or sets such a property SHALL have the same type: the `Type` and `Availability` filters of `applications.ListOptions` and `plugins.ListOptions`, the `Availability` of the hosted application and microservice deploy options, `registration.RegisterOptions.AuthType` and `measurements.ListSeriesOptions.AggregationFunction`. A free-form platform type (for example `ManagedObject.Type()`) SHALL stay `string` and be listed in the exception table of `TestAPISurfaceRules` with a reason.

#### Scenario: Compare an operation status
- **WHEN** user code writes `if op.Status() == types.OperationStatusFailed { ... }` with `op` a `jsonmodels.Operation`
- **THEN** it compiles, and `alarm.Severity()` has type `types.AlarmSeverity`

#### Scenario: Compare an application type
- **WHEN** user code writes `if app.Type() == types.ApplicationTypeMicroservice { ... }` with `app` a `jsonmodels.Application`
- **THEN** it compiles, and `bulk.GeneralStatus()` has type `types.BulkOperationGeneralStatus`

#### Scenario: Typed filter, same request
- **WHEN** a caller uses `client.Applications.List(ctx, applications.ListOptions{Type: []types.ApplicationType{types.ApplicationTypeExternal, types.ApplicationTypeHosted}, Availability: types.ApplicationAvailabilityMarket})` in dry-run mode
- **THEN** the query is `availability=MARKET&type=EXTERNAL%2CHOSTED` (with the paging parameters), the same bytes the string fields sent for `Type: "EXTERNAL,HOSTED"`

#### Scenario: A new string getter for an enum
- **WHEN** a contributor adds `func (o Foo) Status() string` to a `jsonmodels` type
- **THEN** `TestAPISurfaceRules` fails and asks for a named type of package `types` or an exception entry with a reason

### Requirement: Typed update fields for operations and alarms
`operations.UpdateOptions` SHALL have `Status types.OperationStatus`, `FailureReason string` and `Fragments []model.Fragment`, and `alarms.UpdateOptions` SHALL have `Status types.AlarmStatus`, `Severity types.AlarmSeverity`, `Text string` and `Fragments []model.Fragment`. Set fields SHALL be written over `Body`; with only `Body` set the request body SHALL be identical to the JSON encoding of `Body`.

#### Scenario: Fail an operation
- **WHEN** a caller uses `client.Operations.Update(ctx, "5", operations.UpdateOptions{Status: types.OperationStatusFailed, FailureReason: "timeout"})` in dry-run mode
- **THEN** the request body is `{"failureReason":"timeout","status":"FAILED"}`

#### Scenario: Body only
- **WHEN** a caller uses `operations.UpdateOptions{Body: map[string]any{"status": "EXECUTING"}}` in dry-run mode
- **THEN** the request body is `{"status":"EXECUTING"}`, as before the change

### Requirement: The device list never sends an empty query
`Devices.List` and `Devices.ListAll` SHALL send `ListOptions.Query` as `q` when it is set, and SHALL send `q=$filter=(has(c8y_IsDevice))` when it is empty.

#### Scenario: Zero options
- **WHEN** a caller uses `client.Devices.List(ctx, devices.ListOptions{})` in dry-run mode
- **THEN** the query has `q=$filter=(has(c8y_IsDevice))` and no empty `q`

#### Scenario: Caller query unchanged
- **WHEN** a caller uses `devices.ListOptions{Query: "$filter=(type eq 'x') $orderby=name"}` in dry-run mode
- **THEN** `q` is exactly `$filter=(type eq 'x') $orderby=name`

### Requirement: A null fragment is sent
`model.MergeFragments` SHALL keep a `null` value, at the top level and nested, instead of deleting the key. `model.RemoveFragment(key)` SHALL return a fragment that sends `"<key>": null`.

#### Scenario: Remove a fragment
- **WHEN** a caller updates a managed object with `managedobjects.UpdateOptions{Fragments: []model.Fragment{model.RemoveFragment("c8y_X")}}` in dry-run mode
- **THEN** the request body is `{"c8y_X":null}`

### Requirement: One retry answer
`op.Result` SHALL NOT have an `IsRetryable` method; `Result.Retryable` SHALL be the only answer to whether a failed request may be sent again. `Retryable` SHALL be true only when a resend is safe and may succeed: the error is temporary (`core.IsTemporary`), it is not a batch error, and either the request is idempotent (GET, HEAD, OPTIONS, PUT, DELETE), or the server did not process it (429, 503 with a `Retry-After` header, an open circuit breaker, a refused connection, or a failure before the request was sent). A POST or PATCH that failed with a 5xx response other than a 503 with `Retry-After`, or with a timeout, SHALL have `Retryable == false`. `api.IsTemporary(err)` SHALL keep the plain classification for any method.

#### Scenario: Connection refused
- **WHEN** a request fails because the connection is refused
- **THEN** `result.Retryable` is true and `api.IsTemporary(result.Err)` is true

#### Scenario: Create answered with a server error
- **WHEN** `client.Operations.Create(ctx, operations.CreateOptions{...})` gets 500 from an httptest server and `Retry.Count` is 2
- **THEN** the server receives one POST, `result.Retryable` is false, `result.Idempotent` is false and `api.IsTemporary(result.Err)` is true

#### Scenario: Create answered with Retry-After
- **WHEN** the same create gets 503 with `Retry-After: 0` on every attempt and the retries are used up
- **THEN** `result.Retryable` is true

#### Scenario: Get answered with a server error
- **WHEN** `client.Operations.Get(ctx, "1", operations.GetOptions{})` gets 500 on every attempt
- **THEN** `result.Retryable` is true and `result.Idempotent` is true

### Requirement: Iterators do not lose errors
`pagination.Iterator.Seq` SHALL stop at the first error and SHALL make it available from `Err()`, for iterators from `ListAll` and from `NewIterator`. `Iterator.Collect()` SHALL return the items read before the first error and that error.

#### Scenario: Third page fails
- **WHEN** a caller ranges over `client.Alarms.ListAll(ctx, opts).Seq()` with page size 2 and the fake server fails the third page
- **THEN** the loop yields 4 alarms, ends, and `Err()` returns the error of the third page

#### Scenario: Collect
- **WHEN** a caller calls `Collect()` on the same iterator
- **THEN** it returns the 4 alarms and the error of the third page

### Requirement: A list result is documented as a page
The godoc of every `List` method and docs/API_DESIGN.md SHALL state that the `Data` of a list result is the page as a JSON array, and SHALL name `Items()`, `Collect()` and `ListAll` as the ways to read it.

#### Scenario: Read a page
- **WHEN** a caller ranges over `client.Alarms.List(ctx, opts).Items()` for a page of 3 alarms
- **THEN** it yields the 3 alarms, while `result.Data.ID()` is `""`

### Requirement: Retryable of a failure before the request
A result that failed before a request was sent SHALL have `Retryable == core.IsTemporary(Err)`. A marshal, fragment-merge, validation or not-found error SHALL have `Retryable == false`; a resolver lookup that failed on the network or with a 5xx response SHALL have `Retryable == true`. Non-test code outside package `op` SHALL NOT pass a literal `true` as the `retryable` argument of `op.Failed`.

#### Scenario: Fragment that cannot be marshalled
- **WHEN** a caller uses `client.Operations.Create` with the fragment `model.Frag("c8y_X", math.Inf(1))`
- **THEN** `result.Err` is not nil, `result.Status` is `op.StatusFailed`, `result.Retryable` is false and no request is sent

#### Scenario: Resolver lookup fails on the server
- **WHEN** a caller uses `client.Operations.Create` with a device given as `name:dev1` and the fake server answers the lookup with 503
- **THEN** `result.Retryable` is true

#### Scenario: Class test
- **WHEN** the probes of `TestNoSwallowedStatus` collect every failed result without an HTTP status
- **THEN** each has `Retryable == core.IsTemporary(result.Err)`

### Requirement: Status and error agree
Every result with a non-nil `Err` SHALL have `Status` `op.StatusFailed`, or `op.StatusPartial` for a batch outcome. Every result with `Status == op.StatusFailed` SHALL have a non-nil `Err`. Package `op` SHALL provide `FailedWithStatus[T any](err error, httpStatus int, retryable bool) Result[T]`. `IgnoreStatusCodes` SHALL, when it clears an error, set `Status` to `op.StatusDuplicate` for 409 and `op.StatusSkipped` for any other code, and set `Idempotent`. Non-test code outside package `op` SHALL NOT build an `op.Result` composite literal with an `Err` field.

#### Scenario: Certificate authority missing
- **WHEN** a caller uses `client.TrustedCertificates.CertificateAuthority.Get(ctx, certificateauthority.GetOptions{})` and the tenant has no certificate authority
- **THEN** `api.IsNotFound(result.Err)` is true, `result.HTTPStatus` is 404 and `result.Status` is `op.StatusFailed`

#### Scenario: Ignore another status code
- **WHEN** a caller ignores a 422 with `IgnoreStatusCodes(422)` on a result that failed with 422
- **THEN** `result.Err` is nil, `result.Status` is `op.StatusSkipped`, `result.Idempotent` is true and `result.HTTPStatus` is 422

#### Scenario: Class test
- **WHEN** the probes of `TestNoSwallowedStatus` run every service method against servers that answer 404, 409 and 500
- **THEN** every result with an error has `Status` `op.StatusFailed` or `op.StatusPartial`, and every `op.StatusFailed` result has an error

#### Scenario: Hand-built failure
- **WHEN** a contributor writes `return op.Result[T]{Err: err}` in a service package
- **THEN** `TestAPISurfaceRules` fails and names the file and line

### Requirement: Totals tell a missing value from zero
`op.Meta.TotalElements()` and `op.Meta.TotalPages()` SHALL return `(int64, bool)`, with `false` when the server did not send the value. `pagination.Iterator[T].TotalCount()` and `TotalPages()` SHALL return `(int64, bool)`, with `false` until `Preview` or a page with the total was read; they SHALL NOT return a sentinel value.

#### Scenario: Page without totals
- **WHEN** a caller uses `client.Events.List(ctx, events.ListOptions{})` and the server answers `{"events":[],"statistics":{"pageSize":5,"currentPage":1}}`
- **THEN** `result.Meta.TotalElements()` returns `0, false` and `result.Meta.TotalPages()` returns `0, false`

#### Scenario: Page with a total of zero
- **WHEN** the server answers `{"events":[],"statistics":{"pageSize":5,"currentPage":1,"totalPages":0}}`
- **THEN** `result.Meta.TotalPages()` returns `0, true`

#### Scenario: Iterator before the first page
- **WHEN** a caller calls `TotalCount()` on a new `client.Events.ListAll(ctx, opt)` iterator
- **THEN** it returns `0, false`, and after `Preview` against a server that sends `totalElements` 7 it returns `7, true`

### Requirement: Helpers classify errors by type
Package `op` SHALL NOT decide whether an error is temporary or a conflict from the text of the error. The get-or-create and upsert helpers SHALL retry a lookup only when `core.IsTemporary(err)` is true, SHALL treat an error as a conflict only when it is a `core.Error` with status 409, and SHALL set `Retryable` of a failed create or update with the rule of "One retry answer" for a non-idempotent request.

#### Scenario: A not found whose text contains 500
- **WHEN** `op.UpsertWithConflictResolution` gets a lookup error `core.Error{Code: 404}` whose message names managed object `15003`
- **THEN** the lookup is not retried and the result has `Retryable == false`

#### Scenario: TryGetOrCreate after a server error
- **WHEN** `op.TryGetOrCreate` with `MaxAttempts` 3 gets `op.ErrNotFound` from the getter and `core.Error{Code: 500}` from the creator
- **THEN** the creator is called once and the result has `Retryable == false`

### Requirement: Ignore helpers match the error
`IgnoreConflict` and `IgnoreStatusCodes` SHALL clear a result whose `HTTPStatus` is one of the codes or whose `Err` carries one of the codes as its HTTP status (`core.ErrHasStatus`), as `IgnoreNotFound` does for 404. The status after `IgnoreConflict` SHALL be `op.StatusDuplicate`.

#### Scenario: A faked conflict
- **WHEN** a test fake returns `op.Failed[jsonmodels.ManagedObject](api.ErrConflict, false)` and the code under test calls `.IgnoreConflict()`
- **THEN** the result has a nil `Err` and `Status == op.StatusDuplicate`

#### Scenario: A faked status code
- **WHEN** a test fake returns `op.Failed[jsonmodels.Alarm](&core.Error{Code: 422}, false)` and the code calls `op.IgnoreStatusCodes(r, 422)`
- **THEN** the result has a nil `Err` and `Status == op.StatusSkipped`

### Requirement: A deadline during a retry keeps the cause
When the context ends while the client waits before a retry, the error SHALL match `errors.Is(err, ctx.Err())` and SHALL also wrap the error of the last attempt, and its text SHALL name both.

#### Scenario: Timeout against a closed port
- **WHEN** a client with the default retry options gets `client.DeviceGroups.Get(ctx, "name:x", devicegroups.GetOptions{})` with a 700 ms timeout and a base URL on a closed local port
- **THEN** `errors.Is(err, context.DeadlineExceeded)` is true, `errors.Is(err, syscall.ECONNREFUSED)` is true, and the error text contains `connection refused`

#### Scenario: The CLI timeout code is kept
- **WHEN** go-c8y-cli runs `c8y devices list --timeout 300ms` against a slow server (tests/offline/common/request_parity.yaml)
- **THEN** it still prints `command timed out` with exit code 106

### Requirement: A composite call reports the attempts of its last request
A get-or-create (`managedobjects`, `devices`, `agents`, `devicegroups`, `deviceprofiles`, `smartgroups` and the repository services) SHALL return the `Attempts` of the last request it sent: the create when it created, the read of the found object when it found one. A dry-run create SHALL keep `Attempts` 0. The README and the godoc of `Result.Attempts` SHALL say what a composite call reports.

#### Scenario: Created by external id
- **WHEN** a caller uses `client.Devices.GetOrCreate(ctx, "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "SN-1"})` against a fake server without that external id
- **THEN** the result has `Status` `op.StatusCreated` and `Attempts` 1

#### Scenario: Found by external id after a retry
- **WHEN** the external id exists and the first GET of the found managed object gets 503 (the fake server has no fault for a REST GET, so a test transport in front of it answers once with 503 and then passes the request on)
- **THEN** the result has `Status` `op.StatusOK` and `Attempts` 2

#### Scenario: Dry-run create
- **WHEN** the same call runs under `api.WithDryRun` without that external id
- **THEN** the result has `Status` `op.StatusSkipped`, `DryRun` true and `Attempts` 0

