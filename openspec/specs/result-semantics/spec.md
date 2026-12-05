# result-semantics Specification

## Purpose
What a result says: a dry run is pure (nothing sent, `Skipped`, `DryRun`), generated getters and update fields use the typed enums, the device list never sends an empty `q`, a null fragment is sent, `Retryable` is the one retry answer, iterators keep their errors (`Seq` stops at the first, `Collect`), and a list result is documented as a page. Applied by the archived change honest-results.
## Requirements
### Requirement: Dry run is pure
A request made with `api.WithDryRun(ctx, true)` SHALL NOT be sent and SHALL return a result with `Status == op.StatusSkipped`, the zero value as `Data`, the request in `Request`, `DryRun == true` and a nil `Err`, unless the context also has `api.WithMockResponses(ctx, true)`, in which case `Data` holds the mock response and `DryRun` is still true.

#### Scenario: Dry-run create
- **WHEN** a caller uses `client.ManagedObjects.Create(api.WithDryRun(ctx, true), managedobjects.CreateOptions{Name: "dev01"})`
- **THEN** the fake server records no request, `result.Status` is `op.StatusSkipped`, `result.Data.ID()` is `""`, `result.DryRun` is true and `result.Request.Method` is `POST`

#### Scenario: Dry run with mocks
- **WHEN** the same call uses `api.WithMockResponses(api.WithDryRun(ctx, true), true)`
- **THEN** `result.Data.ID()` is the mock id and `result.DryRun` is true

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

