## Context

- Checked on origin/v2 at 1118ad76 (one-crud-shape archived). go-c8y-cli counts are from origin/v3 at 546df1ac. The released CLI is v2.59.0 (tag `v2.59.0`, branch origin/v2 of go-c8y-cli), which used go-c8y v1 (`github.com/reubenmiller/go-c8y v0.38.0`).
- The probes below ran offline against `httptest` servers on loopback, with the `C8Y_*` environment unset.
- Constructor today (client.go:726-806): builds the resty client, the middleware chain and the realtime client (client.go:794, which starts two goroutines in realtime.NewClient, realtime_client.go:379-380), then `bootstrapAuth(opts.Auth, opts.EagerLogin)` and, without a tenant, `ResolveTenant(context.Background())`.
- `{tenantId}` paths: services set `core.PathParamTenantID` from `opt.Tenant`, `api.WithTenant` or the client tenant; `middlewareRemoveEmptyTenantID` drops an empty one. The lookup itself is `GET /tenant/currentTenant`, which has no `{tenantId}`, so a lazy lookup cannot recurse.

## Goals / Non-Goals

**Goals:**
- A constructor a test or a short program can call without a server.
- A client that can be thrown away: no goroutine outlives `Close`, and no goroutine starts until something needs it.
- No resty type in the frozen API, so tagging v2.0.0 on resty `v3.0.0-rc.4` is safe.
- One retry rule written down in the SDK, not inherited from a dependency.
- go-c8y-cli v3 keeps the behaviour of v2.59.0.

**Non-Goals:**
- Replacing resty with net/http (once `Resty()` is gone it is an internal dependency; see docs/ROADMAP_AFTER_V2.md, "Dropped").
- Breakers per endpoint, retry budgets, a default request timeout.
- Auth helper constructors (`authentication.Basic`, ...): additive, after v2.0.0.

## Decisions

### D1 The constructor sends nothing; the tenant is looked up on first need

`NewClient` keeps its signature and does no I/O. The block at client.go:797-804 and the eager login go away, with `SkipTenantLookup` and `EagerLogin`.

A request middleware (next to `middlewareRemoveEmptyTenantID`) runs when the request's path template has `{tenantId}` and no tenant is set by the options, `api.WithTenant` or the client. It calls `ResolveTenant` with the request's context through a `singleflight.Group` (golang.org/x/sync is already required), so concurrent first requests share one lookup. On success the tenant is stored like today; on failure the error is that request's error (wrapped, `errors.Is` still matches the cause), nothing is cached, and the next request tries again. The lookup request is marked internal (no `{tenantId}`, no recursion) and goes through the normal retry rule.

Alternatives considered:
- *`NewClientContext(ctx, opts)` that keeps the eager lookup.* Rejected: two constructors, and the common case still pays for a request it may not need.
- *Keep the lookup but with a 5 s timeout and no retries.* Rejected: still I/O in a constructor, still a swallowed error.
- *`sync.Once`.* Rejected: a failed lookup would be cached for the life of the client.

Microservices: `pkg/microservice` builds its clients with the tenant of the bootstrap or service user, so the lazy lookup does not run there. A test covers a multi-tenant client whose context tenant differs from the client tenant (the context wins, no lookup).

### D2 Lazy realtime client and `Client.Close`

`c.common.RealtimeClient` becomes a lazily created value (`sync.Once` guarded by the client's state lock), built on the first `Client.Realtime()`, the first service `SubscribeStream`, or the first `Connector` use. `Client.Close()`:

```go
// Close stops the goroutines of the client (the realtime client, if one was
// created) and closes its idle connections. It is safe to call more than once
// and from several goroutines; calls after the first return nil. Requests made
// after Close still work, but a new realtime subscription fails with ErrClientClosed.
func (c *Client) Close() error
```

It closes the realtime client (idempotent after realtime-streams PR 2a; until then guarded by the api client's own `sync.Once`) and calls `CloseIdleConnections` on the base transport when it is an `*http.Transport` the SDK created. It does not close a user's `ClientOptions.Transport`.

The realtime package changes (start the hub and the write handler on first connect, stop them on Close) belong to realtime-streams PR 2a. After PR 1a alone, a client that never uses realtime starts no goroutine, which is what the leak test checks.

Alternatives considered:
- *No `Close`, only lazy creation.* Rejected: a client that used realtime still leaks.
- *`Close(ctx)`.* Rejected: nothing in it waits on the network for long; the realtime disconnect has its own timeout.

### D3 Remove `Client.Resty()`

- `Client.Resty()` is deleted. `tools/scripts/check-api-surface.sh` drops its `Resty()` exception, so any exported `resty.` in `go doc -all ./pkg/...` fails CI. A second check (go/ast, in `TestAPISurfaceRules`) fails when an exported error variable is a resty value (`ErrCircuitOpen` is an SDK sentinel that wraps it, see D5).
- Raw streaming, the documented reason for the escape hatch (docs/API_DESIGN.md:641-644): `RequestOptions.Output io.Writer`. When set, a 2xx response body is copied to `Output` as it is read and `Result.Response` stays empty; an error response is buffered as today so `core.Error` keeps its message. Additive.
- pkg/microservice/validation.go:302-307 reads the transport through `Resty().Client().Transport`. `Microservice` keeps the `http.RoundTripper` it passed in (`Options.HTTPClient.Transport` or the default it built) and uses it, so validation keeps the client's TLS settings and still sends no credentials.
- Seven test files call `Resty()` to shorten retry waits (`client_request_test.go`, `client_middleware_test.go`, `certificate_login_test.go`, `crud_shape_rest_test.go`, `crud_shape_timeseries_test.go`, `websocket_test.go`, `websocket_options_test.go`). They use `ClientOptions.Retry` (`WaitMin`, `WaitMax`, `Count`) or `Client.Request` instead.
- `Client.DialWebsocket*` and `WebsocketDialer` keep their gorilla/websocket types: that module is stable at v1, and changing it is not in scope.

Alternative: *`Client.HTTPClient() *http.Client`.* Rejected: the auth, tenant and retry logic live in resty middleware, so a plain `http.Client` from the transport would send unauthenticated requests and look like a working escape hatch.

Tagging on the rc: once nothing exported names resty, a later resty release is an internal change in a patch or minor release. The CHANGELOG notes that v2.0.0 depends on `resty.dev/v3 v3.0.0-rc.4` internally. The tag itself stays the maintainer's decision (prepare-v2-release task 4.4).

### D4 Retry rule and CLI parity

The rule, in one SDK function that replaces the status part of `tokenRenewalRetry` (the 401 token renewal stays as it is):

| Request | Retried on |
|---|---|
| GET, HEAD, OPTIONS, PUT, DELETE | a network error, except TLS certificate errors, too many redirects and an invalid URL scheme or header; 429; 5xx except 501 |
| POST, PATCH | 429; 503 with a `Retry-After` header |
| POST, PATCH with `RetryOptions.RetryNonIdempotent` | the same as GET |
| bulk create and update (`managedobjects.CreateBulk*`, `UpdateBulk*`, and every request that may return a `bulkRequest` error) | never (requirement "Batch requests are never retried automatically" of batch-outcomes) |

The client sets `SetRetryAllowNonIdempotent(true)` on resty so the SDK function decides, and the bulk requests set `SetRetryCount(0)`. `Retry-After` is honoured as today. `Result.Attempts` reports the attempts. The token request of logintokens keeps its own explicit rule (one retry on 400).

What go-c8y-cli v2.59.0 did (checked on tag `v2.59.0`):
- go-c8y v1 (v0.38.0) did not retry HTTP requests at all.
- The CLI wrapped the HTTP client in `hashicorp/go-retryablehttp` v0.7.8 only when `settings.defaults.retries` is greater than 0 (pkg/cmd/factory/c8yclient.go:89-110). The default is 0 (pkg/config/cliConfiguration.go:573), so by default every request was sent once.
- With retries on, retryablehttp's `DefaultRetryPolicy` applied to every method, POST included: network errors except TLS certificate errors, too many redirects, an invalid scheme or header; 429; status 0 and 5xx except 501. It waited `Retry-After` on 429 and 503, otherwise an exponential back-off between `retryWaitMin` and `retryWaitMax`.

So the CLI keeps parity by setting `RetryNonIdempotent: true` (CLI PR 1b, pkg/cmdutil/clientv2.go:132). With the default of 0 retries nothing changes; with retries on, POSTs are retried again as in v2.59.0. The current v3 CLI on the current SDK does not retry POSTs when retries are on, so this also closes a parity gap. The 501 and certificate-error exclusions of the SDK rule match v2.59.0. Bulk requests did not exist in v2.59.0's retry path, so the batch-outcomes rule wins without a parity cost.

Alternatives considered:
- *Keep relying on resty's idempotency list.* Rejected: it is invisible in the SDK, it excludes PATCH and POST even where a retry is safe, and it changes when resty changes.
- *Retry POST on every 5xx by default.* Rejected (user decision 2): Cumulocity has no idempotency key, so a POST that reached the server before a gateway error would create a second alarm, event or operation.

Open question: a POST that fails with 401 because the token expired is not re-sent after the token is renewed (the renewal path in `tokenRenewalRetry` never runs for POST, because resty stops first). The server rejected the request, so a resend would be safe. This change keeps the current behaviour and records it; the user can widen the rule later.

### D5 Circuit breaker opt-in, `ErrCircuitOpen`

`CircuitBreakerOptions.Disabled bool` becomes `Enabled bool` (zero value: off). The thresholds keep their defaults (10 failures, 5 successes, 15 s) when enabled. `api.ErrCircuitOpen` is an SDK sentinel; the error a caller gets satisfies `errors.Is(err, api.ErrCircuitOpen)` (and still the resty sentinel, which is not documented). `api.IsTemporary` reports true for it.

v2.59.0 had no breaker, and the CLI does not configure one, so turning it off by default is parity for the CLI.

Alternative: *breakers keyed by path segment.* Rejected for now (docs/ROADMAP_AFTER_V2.md, "Dropped").

### D6 User-Agent

`ClientOptions.Agent` becomes `ClientOptions.UserAgent`: a full override, sent as it is on HTTP and websocket requests. Empty means the default `go-c8y/<module version> (<runtime.Version()>; <GOOS>/<GOARCH>)`, where the version is the `github.com/reubenmiller/go-c8y/v2` entry of `debug.ReadBuildInfo()` (`(devel)` inside the module's own tests). `Client.UserAgent()` returns what is sent. `X-Application` stays `go-client`.

The CLI sets `UserAgent: "go-client"` in the four places that set `Agent` today, so its headers stay those of v2.59.0.

Alternative: *append `ClientOptions.Agent` as a prefix (`<app> go-c8y/...`).* Rejected: the CLI needs the exact v2.59.0 header, and one field with one meaning is easier to document.

### D7 Environment variables

The seven `authentication.Environment*` slices become unexported. README.md gets a "Configuration" table: variable, aliases in order of precedence, which constructor reads it (`NewClientFromEnvironment`, `microservice.New`), and the logger variable. A unit test parses the table and compares it with the unexported lists, so they cannot drift. `examples/certificate-login` uses `NewClientFromEnvironment`.

## Risks / Trade-offs

- [The lazy lookup runs inside a user's request and adds latency to the first one] -> It runs once per client, only for `{tenantId}` paths, and only when no tenant is known; `ResolveTenant(ctx)` stays for callers who want it at start-up.
- [Concurrent first requests or a failing lookup] -> singleflight plus no caching of failures; tests with 20 concurrent first requests (one lookup) and a 503 then 200 lookup (second request succeeds), under `-race`.
- [A program relied on the constructor's side effect (`Client.Auth().Tenant` set after `NewClient`)] -> documented in the CHANGELOG with the replacement `ResolveTenant(ctx)`.
- [Removing `Resty()` takes away a lever someone used] -> 0 uses in the CLI and in examples/; `Middleware`, `RequestOptions` hooks and `RequestOptions.Output` cover the documented uses.
- [The retry change alters what a long-running program sees] -> POST behaviour only widens to the safe cases (429, 503 with `Retry-After`); the idempotent rule narrows by 501 and certificate errors, which never succeed on retry.
- [Close while a request is in flight] -> Close does not cancel requests; it stops realtime and idle connections. Documented.

## Test strategy

- Constructor: a fake server that records every request; `NewClient` and `NewClientFromEnvironment` with and without a tenant record zero requests. First `{tenantId}` request: exactly one `GET /tenant/currentTenant` before it; 20 concurrent first requests: one lookup (`-race`); a lookup that fails then succeeds; a cancelled context cancels the lookup.
- Goroutines: a leak check helper in internal (stdlib only: `runtime.Stack` snapshot, filtered to this module's packages, polled until it matches the baseline or a timeout). 100 `NewClient` plus `Close` return to the baseline; a client that used realtime returns to the baseline after `Close`; `Close` twice and concurrent `Close` return nil (`-race`). No new dependency (goleak would do the same; the stdlib helper is enough).
- Resty surface: `task check-api-surface` with no exception, plus the go/ast rule; a test that a microservice validation request uses the client's TLS settings and sends no `Authorization` header.
- Retry: a table test over method x outcome (503 with and without `Retry-After`, 429, 500, 501, connection refused, an x509 error from an `httptest.NewTLSServer` with an untrusted certificate) counting the requests per method; the same table with `RetryNonIdempotent`; a bulk create with `RetryNonIdempotent` on a 500 with `fragmentType` receives exactly one request.
- Breaker: off by default (20 failing requests are all sent); enabled: `errors.Is(err, api.ErrCircuitOpen)` and `api.IsTemporary(err)`.
- User-Agent: default matches `^go-c8y/\S+ \(go\S+; \w+/\w+\)$` on HTTP and websocket requests; `UserAgent: "go-client"` is sent exactly.
- All of it offline; `go test -race ./pkg/...` and `TEST_MODE=offline go test ./test/c8y_api_test/...`.
- CLI: `go build ./...`, `GOOS=windows go vet ./...` and the offline suites (`test-go-offline`, `test-cli-offline`, `-realtime`, `-manual`, `-extensions`) with no expectation changes. PR 1b adds a Go test in pkg/cmdutil against an `httptest` server: with `settings.defaults.retries` 1, a POST that gets 503 is sent twice and a GET that gets 501 once; with the default of 0 retries, each is sent once.

## Implementation notes

PR 1a (SDK), where the code showed a task needed a different approach:

- **The tenant is set on the request, not on the resty client (D1).** `resty.Client.PathParams()` returns the live map and resty reads it without a lock while building every request, so `ResolveTenant` and `SetAuth` calling `SetPathParam` raced with requests in flight (the race detector reported it as soon as the lookup ran inside a request). The client no longer sets `{tenantId}` on the resty client at all: a request middleware (`middlewareClientTenant`, registered after the context-credentials middleware) sets the request's own `{tenantId}` from `Client.Auth().Tenant` (read under the state lock) and runs the lookup when that is empty. Side effect: `SetAuth` with credentials that have no tenant no longer keeps the previous tenant for `{tenantId}` paths; the next such request looks the tenant of the new credentials up.
- **When the lazy lookup does not run.** It is skipped in a dry run and for mock responses (nothing is sent, and the lookup would otherwise be printed or answered as a dry run), and when the request carries its own credentials (`WithAuth`, `WithServiceUser`): their tenant is used and the lookup would store the tenant of a context user as the tenant of the client. The `{tenantId}` stays empty in those cases when nothing else sets it, as it did for a client without a tenant.
- **The lookup takes the cancellation of the request's context, not its values.** The lookup is the client's own request (design: "marked internal"), so it runs with a context which ends when the request's context ends but returns no values (`lookupContext`). With the request's context itself, the options of the request which needed the tenant applied to the lookup: `WithExtraQueryParams` and `WithExtraHeaders` were sent with `GET /tenant/currentTenant`, request hooks and approvers saw it, `WithDeferredExecution` deferred it and `WithNoAuth` sent it without credentials. Found in the review of PR 1a (go-c8y-cli sent `GET /tenant/currentTenant?pageSize=20` for `users list` with a session without a tenant and wrong credentials).
- **Followers of a cancelled leader look up again.** The lookup runs with the context of the first request (singleflight `DoChan`); a request which waits for it also returns when its own context ends, and looks up again with its own context when the shared lookup ended only because the first context did.
- **Lazy realtime and `Close` (D2).** `core.Service.RealtimeClient` became `core.Service.Realtime func() *realtime.Client` and the five `SubscribeStream` methods call `s.svc.Realtime()`. "First `Connector` use" needs no code: the client is its own connector and creates nothing. After `Close`, `Realtime()` still returns a client (created if none existed) but its connector, the API client, fails with `ErrClientClosed`. The hub and write-handler goroutines of a realtime client which was created are only stopped by realtime-streams PR 2a; until then `Close` calls the realtime client's `Close` (idempotent through the client's `sync.Once`) and the leak check covers clients which never used realtime.
- **Microservice transport (D3).** `microservice.New` and `NewMicroservice` fill `ClientOptions.Transport` when it is nil with a copy of the default transport and the TLS settings of the options (what the SDK builds itself), and keep it for the validation requests. A `Microservice` assembled by hand (`Client` set, no transport) validates with `http.DefaultClient`.
- `IsTemporary`, `ErrCircuitOpen`, and the rest of 1b are not touched here.
- Pre-existing flakes under `-race`, unchanged by this PR: `TestRealtimeUsesDefaultLoggerSetAfterCreation` (pkg/c8y/api) and `Test_UnsubscribeThenClose_SendsMessageWithoutWarning` (pkg/c8y/notification2) read a log buffer while the realtime write handler logs; they fail on origin/v2 as well.
- **CLI PR 1a (go-c8y-cli #870).** `Factory.ClientV2` called `Realtime().SetConnector/SetLogger` for every client, which with the lazy realtime client would have created it (two goroutines) for every command, so the claim of the proposal that "no goroutines start until realtime is used" did not hold for the CLI. That setup moved to `Factory.ConfigureRealtime`, called by the realtime commands (`c8ystream` `subscribeStream`). `mcp serve` runs `c8y` as a subprocess per request and every command builds one client per process, so no `Close` call is needed in the CLI. No offline expectation listed the hidden `GET /tenant/currentTenant`.

PR 1b (SDK):

- **Only temporary network errors were retried before.** `tokenRenewalRetry` was only called with a response (resty returns a `*Response` with no `RawResponse` on a transport error) and returned false for status 0; only resty's default condition retried a network error, and only a temporary one (`url.Error.Temporary()`, for example a timeout), so the table row "a network error, except ..." widens the rule for GET, HEAD, OPTIONS, PUT and DELETE (a refused connection is now retried). The client turns resty's default condition off (`SetRetryDefaultConditions(false)`): with `SetRetryAllowNonIdempotent(true)` it would otherwise have resent a POST or PATCH after a timeout, when the server may have processed it (found in the review of PR 1b; the table test has a client-timeout row). The rule is implemented in one function (`shouldRetry`, pkg/c8y/api/client_retry.go) which classifies the error itself (certificate errors through `errors.As`, the redirect, scheme and header cases by message, as go-retryablehttp did) and never retries when the request context is done.
- **A 401 is not renewed for POST and PATCH.** `SetRetryAllowNonIdempotent(true)` makes resty run the retry conditions for POST and PATCH too, which would have started the 401 token renewal (and a resend) for them. D4 says the renewal path is unchanged and records the resend as an open question, so `tokenRenewalRetry` returns false for a 401 on a method outside GET, HEAD, OPTIONS, PUT and DELETE, also with `RetryNonIdempotent`. Widening it later is one line.
- **"Never retried" for bulk requests has two parts.** The known bulk builders (`managedobjects` create and update bulk, `registration` bulk create, `trustedcertificates` bulk create, `measurements.CreateList`) call `SetRetryCount(0)`, which also covers network errors with `RetryNonIdempotent`; and `shouldRetry` returns false for any response whose error body carries `bulkRequest`, which covers the requests the list does not name.
- **`ErrCircuitOpen` is defined in `core` and re-exported by `api`.** `core.Error` is built from the error of the transport in `core.NewError`, and `Client.Request` sees it raw, so both need the wrapping (`core.WrapCircuitOpen`); `api` cannot be imported by `core`. The error type is unexported, `Unwrap` returns the resty sentinel, and `TestAPISurfaceRules` stays satisfied because no resty identifier appears in an exported declaration.
- The default User-Agent function (`defaultUserAgent`) is unexported; no new exported API besides `RetryOptions.RetryNonIdempotent`, `CircuitBreakerOptions.Enabled`, `ClientOptions.UserAgent` and `api.ErrCircuitOpen`.
- The README Configuration table also lists the microservice variables (not compared by the test: they are exported constants in `microservices`) and `C8Y_LOGGER_HIDE_SENSITIVE`; the table test covers the seven lists `NewClientFromEnvironment` reads.

