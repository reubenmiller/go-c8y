Each numbered group is one SDK PR into `v2` and one go-c8y-cli PR into `v3` pinned to the SDK PR head. Merge the SDK PR, re-pin the CLI PR to the merge commit, run the CLI offline suites, merge. In every group: add the CHANGELOG migration table (old -> new); update godoc, README.md and the docs the group touches; run `go vet ./...`, `GOOS=windows go vet ./...`, `go test -race ./pkg/...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`, `task check-api-surface` and `task check-docs` in the SDK, and in the CLI `go build ./...`, `GOOS=windows go vet ./...` and the offline suites (`test-go-offline`, `test-cli-offline`, `-realtime`, `-manual`, `-extensions`) with no expectation changes. PR 1a runs in parallel with realtime-streams PR 2a (different packages).

## 1a. Pure constructor, lazy realtime, Close, no Resty() (SDK PR 1a, size M)

- [x] 1a.1 Add the goroutine leak helper (internal, stdlib only) and a test that records the baseline; add the request-recording option to the fake server if it is missing
- [x] 1a.2 Delete the tenant lookup and the eager login from `NewClient` (client.go:794-804); remove `ClientOptions.SkipTenantLookup` and `EagerLogin`; update the godoc of `NewClient`, `ResolveTenant` and `Login`
- [x] 1a.3 Add the lazy tenant middleware with singleflight; tests: no request at construction, one lookup before the first `{tenantId}` request, 20 concurrent first requests share one lookup, failed lookup is not cached, cancelled context cancels the lookup, no lookup for a path without `{tenantId}`, a context tenant wins without a lookup (microservice case)
- [x] 1a.4 Create the realtime client lazily (first `Realtime()`, `SubscribeStream` or `Connector` use); add `Client.Close()` (idempotent, `sync.Once`); tests: 100 clients plus Close return to the baseline, concurrent Close under `-race`, a subscription after Close fails with `ErrClientClosed`. The "client that used realtime returns to the baseline" check moves to realtime-streams PR 2a, which stops the hub and write handler goroutines (see design.md, Implementation notes)
- [x] 1a.5 Remove `Client.Resty()`; drop the exception from tools/scripts/check-api-surface.sh and from the Taskfile description; add the go/ast rule for exported resty error values to `TestAPISurfaceRules`
- [x] 1a.6 Add `RequestOptions.Output io.Writer` to `Client.Request`; tests for a streamed 2xx body and a buffered error body
- [x] 1a.7 pkg/microservice keeps its transport and uses it in `httpClientForValidation`; test that validation keeps the TLS settings and sends no `Authorization`
- [x] 1a.8 Move the 7 test files that call `Resty()` to `ClientOptions.Retry` or `Client.Request`
- [x] 1a.9 Docs: README (client lifecycle, `defer client.Close()`), docs/API_DESIGN.md:641-644 (raw requests, no escape hatch), docs/V2.md; CHANGELOG with the note that v2.0.0 depends on `resty.dev/v3 v3.0.0-rc.4` internally and no exported API names it

## 1a (CLI). Remove SkipTenantLookup (CLI PR 1a, size S)

- [x] 1a.10 Delete `SkipTenantLookup` in pkg/extsdk/client.go:90, pkg/c8ylogin/loginv2.go:215, pkg/cmd/sessions/create/create.manual.go:218, pkg/testing/mocksession/mocksession.go:90, pkg/cmdutil/wsconnector_test.go:48,178, and the comments that explain it
- [x] 1a.11 Check the commands that create a client in a long-running process (`mcp serve`, the subscribe commands) and close the clients they create per request; the one-shot commands need no `Close`
- [x] 1a.12 Check that no offline expectation listed the hidden `GET /tenant/currentTenant` (session without a tenant, `devices enroll`); v2.59.0 did not send it

## 1b. Retry rule, breaker, User-Agent, configuration docs (SDK PR 1b, size S)

- [x] 1b.1 Replace the status part of `tokenRenewalRetry` (client.go:2266-2268) with the method rule of design.md D4; set `SetRetryAllowNonIdempotent(true)` on the client; add `RetryOptions.RetryNonIdempotent`; bulk create and update requests set `SetRetryCount(0)`; the 401 renewal path is unchanged
- [x] 1b.2 Retry tests: the table of design.md (method x 503 with and without `Retry-After`, 429, 500, 501, connection refused, untrusted TLS certificate), with and without `RetryNonIdempotent`; the batch-outcomes "No automatic resend" scenario with `RetryNonIdempotent`
- [x] 1b.3 `CircuitBreakerOptions.Enabled` replaces `Disabled` (default off); `api.ErrCircuitOpen` wraps the resty sentinel; `IsTemporary` reports it; tests for both scenarios
- [x] 1b.4 `ClientOptions.UserAgent` replaces `Agent`; default `go-c8y/<version> (<go>; <os>/<arch>)` from `debug.ReadBuildInfo`; update client_headers_test.go:54 and the websocket header (websocket.go:403)
- [x] 1b.5 Unexport the `authentication.Environment*` variables; README "Configuration" table; the table test; `examples/certificate-login` uses `NewClientFromEnvironment`
- [x] 1b.6 Docs: the RetryOptions godoc and docs/API_DESIGN.md "Retry and Idempotency" state the rule and the defaults (3 retries, 2 s to 30 s, breaker off, no timeout)

## 1b (CLI). UserAgent and retry parity (CLI PR 1b, size S)

- [x] 1b.7 `Agent:` -> `UserAgent:` in pkg/cmdutil/clientv2.go:129, pkg/extsdk/client.go:88, pkg/cmd/sessions/create/create.manual.go:219, pkg/cmd/devices/enroll/enroll.manual.go:299
- [x] 1b.8 `RetryNonIdempotent: true` in pkg/cmdutil/clientv2.go:132, with the comment that v2.59.0 retried every method through go-retryablehttp when `settings.defaults.retries` > 0
- [x] 1b.9 Go test in pkg/cmdutil against an `httptest` server: with 1 retry a POST that gets 503 is sent twice and a GET that gets 501 once; with 0 retries each is sent once

## 1c. Close

- [x] 1c.1 Both PR pairs merged; `check-api-surface.sh` has no exception; the http-client-contract main spec has no `Resty()` sentence in its Purpose; archive this change
