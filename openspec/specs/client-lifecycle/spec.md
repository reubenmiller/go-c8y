# client-lifecycle Specification

## Purpose
What the client constructor may do, the lazy tenant lookup, `Client.Close` and goroutine ownership, the retry rule by method, the opt-in circuit breaker, the User-Agent and the documented environment variables.
## Requirements
### Requirement: The constructor sends no request
`api.NewClient` and `api.NewClientFromEnvironment` SHALL NOT send any request and SHALL NOT start a goroutine. `ClientOptions` SHALL NOT have the fields `SkipTenantLookup` or `EagerLogin`.

#### Scenario: Client without a tenant
- **WHEN** a caller creates a client with `api.NewClient(api.ClientOptions{BaseURL: srv.URL, Auth: authentication.AuthOptions{Username: "u", Password: "p"}})` against a fake server that records requests
- **THEN** the fake server has recorded no request and `NewClient` returned no error

#### Scenario: No goroutine at construction
- **WHEN** a test creates 100 clients and closes none of them
- **THEN** no goroutine of this module is running

### Requirement: The tenant is looked up on first need
When a request's path needs `{tenantId}` and no tenant is set by the options, by `api.WithTenant` or by the client, the client SHALL look up the tenant with `GET /tenant/currentTenant` using the context of that request, once for all concurrent requests, and SHALL store it for later requests. A failed lookup SHALL be the error of that request and SHALL NOT be cached.

#### Scenario: First request needs the tenant
- **WHEN** a client without a tenant lists the applications of the current tenant with `client.Applications.ListByTenant(ctx, applications.ListByTenantOptions{})` and the fake server's tenant is `t100`
- **THEN** the fake server receives `GET /tenant/currentTenant` followed by `GET /application/applicationsByTenant/t100`, and a second call sends no lookup

#### Scenario: Concurrent first requests
- **WHEN** 20 goroutines make their first `{tenantId}` request at the same time
- **THEN** the fake server receives exactly one `GET /tenant/currentTenant`

#### Scenario: Lookup fails, then succeeds
- **WHEN** the first lookup gets 500 and the second gets 200
- **THEN** the first request returns an error that wraps the 500, and the second request succeeds after one more lookup

#### Scenario: Request without a tenant path
- **WHEN** a client without a tenant gets an alarm with `client.Alarms.Get(ctx, "1", alarms.GetOptions{})`
- **THEN** no `GET /tenant/currentTenant` is sent

### Requirement: Client.Close stops what the client started
`api.Client` SHALL have `Close() error`. Close SHALL stop every goroutine the client started, including the realtime client's, SHALL be safe to call more than once and from several goroutines, and every call after the first SHALL return nil. The realtime client SHALL be created on the first use of `Client.Realtime()` or of a `SubscribeStream` method.

#### Scenario: Many clients, closed
- **WHEN** a test creates 100 clients, uses realtime on 10 of them against the fake server, and closes all of them
- **THEN** the goroutines of this module return to the baseline taken before the first client

#### Scenario: Close twice
- **WHEN** two goroutines call `client.Close()` at the same time and a third call follows
- **THEN** all three return nil and the race detector reports nothing

### Requirement: Retry rule by method
The client SHALL retry GET, HEAD, OPTIONS, PUT and DELETE requests on network errors other than TLS certificate errors, too many redirects and an invalid URL scheme or header, on 429, and on 5xx other than 501. It SHALL retry POST and PATCH requests only on 429 and on 503 with a `Retry-After` header, unless `RetryOptions.RetryNonIdempotent` is true, in which case POST and PATCH follow the rule of GET. A request with several items (a measurement collection, an inventory bulk create or update, a trusted certificate bulk create) SHALL follow the rule of a POST, except that a response whose body holds a `bulkRequest` object SHALL NOT be resent. An upload (a multipart request or a request with a reader or file body) SHALL follow the rule of its method and send its content in full again, unless its content cannot be read again (a reader without Seek, a pipe or a device), in which case it SHALL be sent once. A bulk device registration SHALL be sent once. The number of retries SHALL be at most `RetryOptions.Count`. With the default count (`RetryOptions.Count` 0), a network error of a connection that was refused or of a host name that does not resolve SHALL NOT be retried; with an explicit count above 0 it SHALL be retried as any other network error.

#### Scenario: POST after a gateway error
- **WHEN** `client.Alarms.Create(ctx, alarms.CreateOptions{...})` gets 503 without `Retry-After` and `Retry.Count` is 2
- **THEN** the fake server receives exactly one `POST /alarm/alarms` and the result has `Attempts == 1`

#### Scenario: POST after Retry-After
- **WHEN** the same create gets 503 with `Retry-After: 0` and then 201
- **THEN** the fake server receives two `POST /alarm/alarms` and the result is `Created`

#### Scenario: GET after a server error
- **WHEN** `client.Alarms.Get` gets 502 twice and then 200 with `Retry.Count` 2
- **THEN** the result is OK with `Attempts == 3`

#### Scenario: Not implemented is final
- **WHEN** a GET gets 501
- **THEN** it is sent once

#### Scenario: Opt in to retry POST
- **WHEN** `RetryOptions{Count: 1, RetryNonIdempotent: true}` is set and a POST gets 502 and then 201
- **THEN** the fake server receives two POSTs

#### Scenario: Bulk create is never resent after a bulkRequest error
- **WHEN** `RetryNonIdempotent` is true and a bulk create gets 500 with a `bulkRequest.fragmentType`
- **THEN** the fake server receives exactly one `POST /inventory/managedObjects`

#### Scenario: Measurement collection after a 429
- **WHEN** `client.Measurements.CreateMany` with the default retry options gets 429 and then 201
- **THEN** the fake server receives two `POST /measurement/measurements` and the result is `Created`

#### Scenario: The CLI retries createBulk again
- **WHEN** go-c8y-cli runs `c8y measurements createBulk --retries 1` and the server answers 500 and then 201
- **THEN** the server receives two POSTs, as v2.59.0 sent; without `--retries` it receives one

#### Scenario: Refused connection with the default options
- **WHEN** a client with default retry options gets a device from `http://127.0.0.1:1`
- **THEN** the call fails after one attempt, in less than 500 ms, the error wraps the refused dial error (`syscall.ECONNREFUSED`, or `WSAECONNREFUSED` on Windows) and `Result.Retryable` is true

#### Scenario: Unknown host with the default options
- **WHEN** a client with default retry options gets a device from `http://does-not-exist.invalid`
- **THEN** the call fails after one attempt, in less than 500 ms when the resolver answers at once, with a `*net.DNSError`, and `Result.Retryable` is true

#### Scenario: Refused connection with an explicit count
- **WHEN** a client with `RetryOptions{Count: 2, WaitMin: 10 * time.Millisecond, WaitMax: 20 * time.Millisecond}` gets a device from `http://127.0.0.1:1`
- **THEN** it makes three attempts and fails with the refused connection

#### Scenario: Reset connection with the default options
- **WHEN** a test server closes the first connection without an answer and answers the second with 200
- **THEN** a GET with default retry options succeeds with `Attempts == 2`

### Requirement: Circuit breaker is opt-in and has an SDK error
The circuit breaker SHALL be off unless `CircuitBreakerOptions.Enabled` is true. When it rejects a request, the error SHALL satisfy `errors.Is(err, api.ErrCircuitOpen)` and `api.IsTemporary(err)` SHALL be true.

#### Scenario: Default client
- **WHEN** a client with default options sends 20 requests that each get 502
- **THEN** the fake server receives all of them (with their retries)

#### Scenario: Breaker enabled
- **WHEN** `CircuitBreakerOptions{Enabled: true, FailureThreshold: 3}` is set and 3 requests fail with 502
- **THEN** the next request is not sent and its error satisfies `errors.Is(err, api.ErrCircuitOpen)`

### Requirement: User-Agent names the SDK and its version
Requests and websocket upgrades SHALL send `User-Agent: go-c8y/<module version> (<Go version>; <GOOS>/<GOARCH>)` unless `ClientOptions.UserAgent` is set, in which case they SHALL send exactly that value. `X-Application` SHALL stay `go-client`.

#### Scenario: Default
- **WHEN** a client with default options sends a request
- **THEN** its `User-Agent` matches `^go-c8y/\S+ \(go\S+; \w+/\w+\)$`

#### Scenario: Override
- **WHEN** `ClientOptions{UserAgent: "go-client"}` is set
- **THEN** HTTP requests and the realtime websocket upgrade send `User-Agent: go-client`

### Requirement: Environment variables are documented and fixed
Package `authentication` SHALL NOT export mutable variables. README.md SHALL list every environment variable the SDK reads, with its aliases in order of precedence and the constructor that reads it.

#### Scenario: Table and code agree
- **WHEN** the test that parses the README Configuration table runs
- **THEN** the variables and their order match the lists `NewClientFromEnvironment` uses, and the test fails when one is added to only one side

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

### Requirement: No plain-HTTP credentials message for loopback hosts
The client SHALL NOT log the HTTP layer's message about credentials over plain HTTP for a request whose host is `localhost` or a loopback IP address (127.0.0.0/8, ::1). For any other `http://` host it SHALL log the message once per client at INFO level, as today. Other messages of the HTTP layer SHALL be unchanged.

#### Scenario: Test server on 127.0.0.1
- **WHEN** a client with Basic credentials sends a request to an `httptest.NewServer` URL and its `Logger` records every record
- **THEN** no record holds `Using sensitive credentials in HTTP mode`

#### Scenario: Remote plain HTTP host
- **WHEN** a client with Basic credentials sends two requests to `http://example.test` through a test `RoundTripper`
- **THEN** one INFO record holds the message

### Requirement: Log records are structured
Every log record of the realtime client, the Notification 2.0 client, pkg/microservice and pkg/remoteaccess SHALL have a constant message, with the values in attributes. An attribute of an SDK log record that holds a duration SHALL be written as duration text (`time.Duration.String`), so a JSON handler writes `"retryIn":"1s"`.

#### Scenario: JSON handler
- **WHEN** `microservice.SubscribeNotifications` backs off for one second after a failed subscription, with a `slog.NewJSONHandler` logger
- **THEN** the record has `"retryIn":"1s"`

#### Scenario: Retry message
- **WHEN** the realtime client loses its connection and waits one second before it connects again
- **THEN** the record has the message `Retrying` and the attribute `retryIn` with `1s`

### Requirement: A normal close is quiet
Closing a realtime stream, the realtime client, a Notification 2.0 stream or a Notification 2.0 client, or canceling the context of a stream, SHALL log nothing above Debug. A lost connection SHALL still be logged at Info or above.

#### Scenario: Close a realtime client
- **WHEN** a caller with an Info logger subscribes with `client.Operations.SubscribeStream`, reads one message and calls `Close` on the stream and then `client.Close`
- **THEN** the log has no record at Info or above after the `Close` calls

#### Scenario: Close a Notification 2.0 stream
- **WHEN** the same is done with `client.Notification2.SubscribeStream`
- **THEN** the log has no record at Info or above after the `Close` calls

#### Scenario: Lost connection
- **WHEN** the fake server drops the realtime websocket
- **THEN** the log has an Info record for the lost connection

