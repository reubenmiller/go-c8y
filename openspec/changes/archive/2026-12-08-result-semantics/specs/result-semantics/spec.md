## MODIFIED Requirements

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

## ADDED Requirements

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
