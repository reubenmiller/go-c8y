## ADDED Requirements

### Requirement: Retry options have one zero-value rule
Every field of `api.RetryOptions` and `api.CircuitBreakerOptions` SHALL treat its zero value as the default: `Count` 0 SHALL mean 3 retries, `WaitMin` 0 SHALL mean 2 s, `WaitMax` 0 SHALL mean 30 s and `RetryAfterMax` 0 SHALL mean 2 minutes. Package `api` SHALL provide the constant `RetryNone = -1`; a negative `Count` SHALL mean that no request is retried. (This is answer (b) of Q2 in proposal.md. With answer (a), `Count` 0 keeps meaning no retries and `api.NoRetry()` is added instead; with answer (c), `Count` is a `*int` and nil means the default.)

#### Scenario: Only a short wait is set
- **WHEN** a client has `Retry: &api.RetryOptions{WaitMin: time.Millisecond, WaitMax: time.Millisecond}` and a GET gets 503 every time
- **THEN** the server receives 4 requests and `result.Attempts` is 4

#### Scenario: Retries turned off
- **WHEN** a client has `Retry: &api.RetryOptions{Count: api.RetryNone}` and a GET gets 503
- **THEN** the server receives 1 request

### Requirement: A long Retry-After is not waited for
The client SHALL NOT wait longer than `RetryOptions.RetryAfterMax` for a `Retry-After` header. A 429 or 503 response whose `Retry-After` is longer than `RetryAfterMax` SHALL NOT be retried, and the result SHALL carry the response, with `core.Error.RetryAfter()` returning the header's wait. A negative `RetryAfterMax` SHALL mean no cap.

#### Scenario: Retry-After of an hour
- **WHEN** a GET gets 429 with `Retry-After: 3600` and the client has the default `RetryAfterMax`
- **THEN** the call returns within a second with `result.HTTPStatus` 429, the server received 1 request, and `RetryAfter()` of the error returns one hour

#### Scenario: No cap
- **WHEN** the same GET is sent by a client with `RetryAfterMax: -1` and a context deadline of 200 ms
- **THEN** the call ends with `context.DeadlineExceeded` after the deadline, without a second request

### Requirement: The debug log goes to the Logger
With `ClientOptions.Debug` set, the client SHALL log each request and response through `Client.Logger()` at `slog.LevelDebug`, with the attributes `method`, `path`, `status`, `duration`, `attempt` and `request_id`, and with sensitive headers redacted unless `ShowSensitive` is set. It SHALL log one debug record for each retry, with the wait. The SDK SHALL NOT write the debug output to `os.Stderr` directly; a client with `Debug` and no `Logger` SHALL use a text handler on standard error at debug level.

#### Scenario: Debug captured by a test
- **WHEN** a client has `Debug: true` and a Logger whose handler records at debug level, and it sends one GET
- **THEN** the handler gets a request record and a response record with `method` GET and `status` 200, the `Authorization` header is redacted, and nothing is written to `os.Stderr`

#### Scenario: Retry logged
- **WHEN** the same client gets 502 and then 200
- **THEN** the handler gets one `retry` record with `attempt` 1 and a `wait` attribute
