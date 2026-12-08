# operation-wait Specification

## Purpose
Waiting for an operation: `Operations.Wait` reads an operation until it has the wanted status, with a growing interval and the caller's context as the only deadline, and a FAILED operation is an error with its reason. Applied by the archived change operations-and-streams.
## Requirements
### Requirement: Wait for an operation
`operations.Service` SHALL have `Wait(ctx, id string, opt WaitOptions) op.Result[jsonmodels.Operation]`, which reads the operation until its status is one of `opt.Status` (SUCCESSFUL when empty) and returns the last read. The wait between two reads SHALL start at `opt.Interval` (1 second when 0) and double up to `opt.MaxInterval` (10 seconds when 0). The caller's context SHALL be the only deadline.

#### Scenario: Operation succeeds
- **WHEN** a caller uses `client.Operations.Wait(ctx, "55", operations.WaitOptions{Interval: 10 * time.Millisecond})` and the fake server answers PENDING, EXECUTING, then SUCCESSFUL
- **THEN** the result has no error, `Data.Status()` is `types.OperationStatusSuccessful`, and the fake server saw three `GET /devicecontrol/operations/55`

#### Scenario: Context ends first
- **WHEN** the operation stays EXECUTING and the caller's context times out
- **THEN** the result holds the last operation read in `Data` and an error for which `errors.Is(err, context.DeadlineExceeded)` is true

#### Scenario: Dry run
- **WHEN** a caller uses `Wait` with `api.WithDryRun(ctx, true)`
- **THEN** the SDK builds one `GET /devicecontrol/operations/55` and returns its dry-run result

### Requirement: An unwanted terminal status is a typed error
When the operation reaches a terminal status (SUCCESSFUL or FAILED) that is not in `opt.Status`, `Wait` SHALL return the operation in `Data` and a `*operations.WaitError` with the operation, its status and its failure reason. The error SHALL match `operations.ErrFailed` with `errors.Is` when the status is FAILED. `types.OperationStatus.IsTerminal()` SHALL be true for SUCCESSFUL and FAILED only.

#### Scenario: Operation fails
- **WHEN** the fake server answers EXECUTING, then FAILED with the failure reason `disk full`
- **THEN** `errors.Is(result.Err, operations.ErrFailed)` is true and `errors.As` gives a `*operations.WaitError` whose `FailureReason` is `disk full`

#### Scenario: Waiting for a status the operation passed
- **WHEN** a caller waits with `Status: []types.OperationStatus{types.OperationStatusExecuting}` for an operation that is already SUCCESSFUL
- **THEN** the result has a `*operations.WaitError` with status SUCCESSFUL, and `errors.Is(result.Err, operations.ErrFailed)` is false

### Requirement: Read errors during a wait
A read that fails with an error for which `core.IsTemporary` is true SHALL be repeated at the next interval. Any other read error SHALL end the wait with that error.

#### Scenario: A 503 during the wait
- **WHEN** the fake server answers EXECUTING, then 503, then SUCCESSFUL
- **THEN** the result has no error and the operation is SUCCESSFUL

#### Scenario: The operation is deleted
- **WHEN** the fake server answers EXECUTING, then 404
- **THEN** the result has an error for which `core.IsNotFound` is true, and no further request is sent

