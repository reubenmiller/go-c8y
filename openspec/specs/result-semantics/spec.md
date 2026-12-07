# result-semantics Specification

## Purpose
What a result says: a dry run is pure (nothing sent, `Skipped`, `DryRun`), generated getters and update fields use the typed enums, the device list never sends an empty `q`, a null fragment is sent, `Retryable` is the one retry answer, iterators keep their errors (`Seq` stops at the first, `Collect`), and a list result is documented as a page. Applied by the archived change honest-results.
## Requirements
### Requirement: Dry run is pure
A request made with `api.WithDryRun(ctx, true)` SHALL NOT be sent and SHALL return a result with `Status == op.StatusSkipped`, the zero value as `Data`, the request in `Request`, `DryRun == true` and a nil `Err`, unless the context also has `api.WithMockResponses(ctx, true)`, in which case `Data` holds the mock response and `DryRun` is still true. A method which uploads a file and then writes an item (`configuration.Update` with a `File`, `configuration.Create` and `firmwareitems.Create` with a `Body` and a `File`, `managedobjects.CreateWithBinary`) SHALL, in a dry run, report the upload as `POST /inventory/binaries` to the dry-run handler without sending it, SHALL write the placeholder url `{host}/inventory/binaries/{id}` into the body of the item, SHALL report the write, and SHALL NOT attempt to link the binary. Outside a dry run these methods SHALL upload once, without the request approver for the upload, and write the url of the uploaded binary.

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

### Requirement: Getters return the typed enum
A generated `jsonmodels` getter for a property with an OAS enum that has a counterpart in package `types` SHALL return that type.

#### Scenario: Compare an operation status
- **WHEN** user code writes `if op.Status() == types.OperationStatusFailed { ... }` with `op` a `jsonmodels.Operation`
- **THEN** it compiles, and `alarm.Severity()` has type `types.AlarmSeverity`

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
`op.Result` SHALL NOT have an `IsRetryable` method; `Result.Retryable` SHALL be the only answer to whether a failed request may succeed when sent again.

#### Scenario: Connection refused
- **WHEN** a request fails because the connection is refused
- **THEN** `result.Retryable` is true and `api.IsTemporary(result.Err)` is true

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

