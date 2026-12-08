## Why

The client is the first thing a Go developer meets, and today it surprises them:

- `api.NewClient` sends requests. When no tenant is given it calls `ResolveTenant(context.Background())` (pkg/c8y/api/client.go:797-804), with the full retry policy and no way to cancel it, and only logs the error. Measured offline against a server answering 503 with `Retry.Count` 2: three `GET /tenant/currentTenant` and two `POST /tenant/oauth/token`, then `err == nil`. With the default policy (3 retries, 2 s to 30 s) the assessment measured 21.8 s inside the constructor.
- Every `api.NewClient` starts two goroutines that never stop: `go client.hub.Run()` and `go client.writeHandler()` (pkg/c8y/api/realtime/realtime_client.go:379-380), also when realtime is never used. There is no `Client.Close`. Measured: 3 goroutines before, 108 after 51 clients.
- `Client.Resty()` (pkg/c8y/api/client_middleware.go:104-112) returns a `*resty.Client` of `resty.dev/v3 v3.0.0-rc.4`, a release candidate, so the frozen v2 API would carry it. `tools/scripts/check-api-surface.sh` allows it as its one exception.
- The retry rule is implicit. resty v3 never retries POST or PATCH because they are not in its list of idempotent methods (resty request.go:1488 and 1534), so a POST is sent once even after a 429 or a 503 with `Retry-After`, where resending is safe. The SDK's own condition `tokenRenewalRetry` (client.go:2194-2269) returns true for every error without a response and for every 5xx, also 501; which network errors are then not retried is decided inside resty (retry.go:104-125).
- The circuit breaker is on by default for the whole client (client.go:507-517). One failing endpoint (for example a microservice behind `/service/...`) blocks every API for 15 s, and the only way to detect it is `errors.Is(err, resty.ErrCircuitBreakerOpen)`, which needs a resty import.
- The User-Agent is the constant `go-client-v2` (client.go:192) with no version. The override is `ClientOptions.Agent`, a name that collides with Cumulocity agents.
- The environment variables are documented in three partial lists, and `authentication.Environment*` (pkg/c8y/api/authentication/env.go:8-16) are exported mutable slices.

All of these are breaking changes or behaviour changes, so they land before v2.0.0. Source: the SDK assessment of 2026-12-04 (dimensions first-use, testability-ops, iteration-concurrency; see docs/maintainers/assessment.md) and docs/maintainers/V2_STABILIZATION_REVIEW.md §5 (resty must not leak into the frozen API).

Correction to the assessment: it reported that `Alarms.Create` sent 3 POSTs with `Retry.Count` 2. A re-check found that the two extra POSTs were the token requests of the hidden tenant lookup in `NewClient`; `Alarms.Create` sent one POST, and a POST on a network error was sent once. The SDK does not duplicate POSTs today. This change makes that rule explicit and owned by the SDK, and adds the safe retries.

## What Changes

- **BREAKING** `api.NewClient` and `api.NewClientFromEnvironment` send no request. `ClientOptions.SkipTenantLookup` and `ClientOptions.EagerLogin` are removed. The tenant is looked up once, on the first request whose path needs `{tenantId}`, with that request's context. Concurrent first requests share one lookup; a failed lookup is the error of that request and the next request tries again. `Client.ResolveTenant(ctx)` and `Client.Login(ctx)` stay for callers who want it early.
- **BREAKING** (behaviour) The realtime client is created on the first `Client.Realtime()` or `SubscribeStream` call. New `func (c *Client) Close() error` stops what the client started (the realtime client and its goroutines). It is idempotent and safe to call from several goroutines.
- **BREAKING** `Client.Resty()` is removed. `check-api-surface.sh` has no exception left: no exported signature, field or error names resty. New `RequestOptions.Output io.Writer` streams a raw response body for `Client.Request` (the use case the docs sent to `Resty()`). `pkg/microservice` keeps the transport it gave the client instead of reading it back through `Resty()`.
- **BREAKING** (behaviour) One retry rule, owned by the SDK. Idempotent methods (GET, HEAD, OPTIONS, PUT, DELETE) are retried on network errors (except TLS certificate errors, too many redirects and an invalid URL scheme or header), on 429 and on 5xx except 501. POST and PATCH are retried only on 429 and on 503 with a `Retry-After` header. New `RetryOptions.RetryNonIdempotent bool` gives POST and PATCH the rule of the idempotent methods. Bulk requests are never retried (batch-outcomes), also with `RetryNonIdempotent`.
- **BREAKING** (behaviour) The circuit breaker is opt-in: `CircuitBreakerOptions.Disabled` becomes `Enabled`. New `api.ErrCircuitOpen` wraps resty's sentinel; `api.IsTemporary` reports true for it.
- **BREAKING** `ClientOptions.Agent` is renamed `ClientOptions.UserAgent` (full override, same semantics). The default User-Agent becomes `go-c8y/<module version> (<go version>; <os>/<arch>)`. `X-Application` stays `go-client`.
- **BREAKING** The `authentication.Environment*` variables are unexported. The README gets a Configuration table with every `C8Y_*` variable, its aliases, its precedence and the constructor that reads it; a test keeps the table and the code in step.

## Breaking list

| Old | New |
|---|---|
| `ClientOptions.SkipTenantLookup` | removed (no lookup in the constructor) |
| `ClientOptions.EagerLogin` | removed (`Client.Login(ctx)`) |
| `Client.Resty()` | removed (`Middleware`, `RequestOptions` hooks, `RequestOptions.Output`) |
| `ClientOptions.Agent` | `ClientOptions.UserAgent` |
| `CircuitBreakerOptions.Disabled` | `CircuitBreakerOptions.Enabled` (default off) |
| `authentication.EnvironmentHost`, `...Tenant`, `...Token`, `...Password`, `...Username`, `...CertificateKeyFile`, `...CertificateFile` | unexported; README Configuration table |
| constructor sends `GET /tenant/currentTenant` | sent on the first request that needs `{tenantId}` |
| User-Agent `go-client-v2` | `go-c8y/<version> (<go version>; <os>/<arch>)` |

Additive: `Client.Close`, `RetryOptions.RetryNonIdempotent`, `api.ErrCircuitOpen`, `RequestOptions.Output`.

## Capabilities

### New Capabilities
- `client-lifecycle`: what the constructor may do, the lazy tenant lookup, `Client.Close` and goroutine ownership, the retry rule, the circuit breaker default, the User-Agent and the documented environment variables.

### Modified Capabilities
- `http-client-contract`: the public API names no resty type, with no exception (`Client.Resty()` is removed); raw bodies are streamed through `RequestOptions.Output`.

## Impact

- SDK: pkg/c8y/api/client.go, client_middleware.go, client_request.go, websocket.go, context_options.go (`IsTemporary`), authentication/env.go, pkg/microservice (microservice.go, validation.go), tools/scripts/check-api-surface.sh, 7 test files that call `Resty()` to shorten retry waits, README.md, docs/API_DESIGN.md (Retry and Idempotency, raw requests), CHANGELOG.md.
- go-c8y-cli v3 (origin/v3 at 546df1ac), about 12 lines in 7 files:
  - PR 1a: delete `SkipTenantLookup` in pkg/extsdk/client.go:90, pkg/c8ylogin/loginv2.go:215, pkg/cmd/sessions/create/create.manual.go:218, pkg/testing/mocksession/mocksession.go:90 and pkg/cmdutil/wsconnector_test.go:48,178. No `Close` is needed for correctness (no goroutines start until realtime is used).
  - PR 1b: `Agent:` becomes `UserAgent:` in pkg/cmdutil/clientv2.go:129, pkg/extsdk/client.go:88, pkg/cmd/sessions/create/create.manual.go:219 and pkg/cmd/devices/enroll/enroll.manual.go:299; `RetryNonIdempotent: true` in pkg/cmdutil/clientv2.go:132 (see design.md, "Retry rule and CLI parity").
- No CLI output, exit code or request shape changes. Two CLI requests that v2.59.0 never sent go away: the hidden `GET /tenant/currentTenant` of a session without a tenant, and of the second client in `devices enroll`.
