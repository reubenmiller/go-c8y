## Context

- Checked on go-c8y origin/v2 at 6d290d0f and go-c8y-cli origin/v3 at 046836d8b (which pins 6d290d0f). The probes of the proposal ran as a throwaway test in pkg/c8y/api and pkg/c8y/op of a worktree and were deleted; nothing ran against a tenant.
- Rounds 4 to 6 added the class tests this change extends: `TestNoSwallowedStatus`, `TestResultStatusAgreesWithErr`, `TestRetryableMatchesIsTemporary`, `TestDryRunSendsNothing` (reflection over every service method, pkg/c8y/api), `TestAPISurfaceRules` (go/ast) and `TestCompiledFunctionBudget` (pkg/c8y/internal/compilecost).
- The followup-fixes requirement "Retryable of a failure before the request" (`Retryable == core.IsTemporary(Err)` when nothing was sent) stays true under Q1 (a): a request that was not sent was not processed, so a temporary failure is safe to resend.
- This change lands first in round 7: PR 7a has no CLI change and fixes correctness; PR 7b changes one signature the CLI calls (`Meta.TotalPages`) and the meaning of one field it sets (`RetryOptions.Count`).

## Goals / Non-Goals

**Goals:**
- No zero or empty input sends a request to a URL the caller did not mean.
- `Retryable` never invites a duplicate create.
- A missing total is never read as zero.
- One zero-value rule in `RetryOptions`, and no unbounded sleep by default.
- Everything the client logs goes through the Logger.

**Non-Goals:**
- A retry hook for metrics (`RetryOptions.OnRetry`): after v2.0.0, additive. The debug line per retry covers operators first.
- A default `ResponseHeaderTimeout` on the SDK-built transport: revisit after v2.0.0, once `RetryAfterMax` and the timeout docs have shipped.
- Resending a POST or PATCH after a 401 (decided 2026-12-07: not in v2.0.0).
- Paging controls (`MaxPages`, `Iterator.First`): after v2.0.0. Only the total signatures move into this round, because they are breaking.

## Decisions

### D1 Empty path parameters fail before the request

- A non-generic `(*TryRequest).validate() error` in pkg/c8y/internal/httpcore runs at the top of `ExecuteResponseOnly`, before `Send`. Every execute path passes there: the typed `Execute*` functions, the collection and binary helpers, the deferred executor (when it runs) and the dry run (which sends through `DryRunTransport`). It is not inside a generic function, so the compile cost does not move.
- It fails when a value in the resty path-parameter maps (`PathParams` and `RawPathParams`) is empty after `strings.TrimSpace`, or when the URL template holds a `{name}` placeholder with no value. It does not check `{tenantId}`: the client fills that one later (lookup on first need, client-lifecycle) and `MiddlewareRemoveEmptyTenantID` handles an empty value. Any other parameter that may be empty on purpose goes into a table in httpcore with a reason; the drift test of D1 builds that table, it is not widened by hand.
- The error is `fmt.Errorf("%w: path parameter %q of %s %s", core.ErrEmptyID, name, method, template)`, returned through `httpcore.FailedBefore`, so `Status == op.StatusFailed`, `Retryable == false` (`core.IsTemporary` is false for it) and nothing is sent or reported to a dry-run handler.
- New sentinel `core.ErrEmptyID` ("empty id"). The resolver errors that say "empty ... reference" (lookup/scoped.go:51, source/registry.go:52, userroles, usergroups, trustedcertificates, dtm assets) wrap it, so `errors.Is(err, core.ErrEmptyID)` is the one answer for "I passed an empty id". `ManagedObjects.GetOrCreate` keeps its own message and wraps the sentinel too.
- `Client.Request` (the raw request of `c8y api`) takes a path, not parameters, and is not checked.
- Drift test `TestEmptyIDFailsBeforeRequest`: reflection over every service method reachable from `api.Client` whose parameters between `ctx` and `opt` are strings (the positional identity of R1); call each with `""` (and once with `" "`) in a dry run with a dry-run handler; require `errors.Is(result.Err, core.ErrEmptyID)`, `Status == op.StatusFailed` and no request reported. Parent parameters count too (`tenantoptions.Get(ctx, "", "key", ...)`). Exceptions are a table with `permanent:` reasons, empty at the start.
- R10 in docs/API_DESIGN.md gets one sentence: an empty identity is an error, not a request.

### D2 Retryable means a resend is safe (Q1)

With answer (a), one internal, non-generic function decides, used by httpcore (execute_helpers.go:176), `Client.Request` (client_request.go:393) and package op:

```go
// in pkg/c8y/internal/retryrule
func Resendable(err error, idempotent bool) bool {
	if err == nil || !core.IsTemporary(err) || isBatchError(err) {
		return false
	}
	return idempotent || notProcessed(err)
}
```

`notProcessed` is true for a 429, a 503 with `Retry-After` (`core.Error.RetryAfter()`), `core.ErrCircuitOpen`, a `*net.OpError` whose `Op` is `dial` (the connection was refused or never made) and a DNS error. A timeout or an unexpected EOF of a POST may have been processed, so it is false there. For responses it is the rule the client already uses to decide its own retries (`shouldRetry`, client_retry.go:45-74: a POST or PATCH only on a 429 or a 503 with `Retry-After`). It goes one step further for errors without a response: `shouldRetry` never resends a POST or PATCH after a network error, while `Resendable` is true for a dial or DNS error of any method, because the request did not reach the server. The client's own retries do not change.

- A failure before the request (D1 of followup-fixes) passes `idempotent = true`, because nothing was sent: `Retryable == core.IsTemporary(Err)` as before.
- The field doc (op/result.go:61) becomes: "Retryable reports whether sending the same request again is safe and may succeed: a temporary error of an idempotent request, or of any request the server did not process (429, 503 with Retry-After, an open circuit, a refused connection). A POST or PATCH that failed with a 5xx or a timeout is not Retryable, because Cumulocity may have processed it. api.IsTemporary(Err) gives the plain classification."
- docs/API_DESIGN.md "Retry and Idempotency": the example uses `client.Operations.Update(ctx, id, ...)`, and a paragraph says what to do for a `Create` (look the resource up first, for example with `GetOrCreate`).
- With (b): a new field `Resendable bool` with the rule above, `Retryable` unchanged, and only the docs example changes. With (c): the field is removed and `TryGetOrCreate` uses `retryrule.Resendable(err, false)` itself.

### D3 The op helpers classify by type

- Delete `isRetryableError`, `isConflictError`, `contains` and `findInString`.
- A lookup error (the getter, a GET) is retried in `UpsertWithConflictResolution` and `UpsertWithOptimisticLocking` when `core.IsTemporary(err)`; a conflict is `errors.Is(err, core.Error{Code: http.StatusConflict})`.
- `failed[T](err)` takes the step: a getter error uses `retryrule.Resendable(err, true)`, a creator or updater error uses `retryrule.Resendable(err, false)` (the helper cannot know the method, so it assumes a create is a POST and an update may be a PUT or a POST; the safe side is false). So `op.TryGetOrCreate`, which loops while `Retryable` is true, no longer resends a create after a 500.
- Test: a getter error with the text "GET /inventory/managedObjects/15003: [404]" is not retried; a creator `core.Error{Code: 500}` is sent once by `TryGetOrCreate`; a creator `core.Error{Code: 503}` with `Retry-After` is sent again; a getter `core.Error{Code: 503}` is retried.

### D4 Totals with a presence flag

```go
func (m Meta) TotalElements() (int64, bool)
func (m Meta) TotalPages() (int64, bool)
func (it *Iterator[T]) TotalCount() (int64, bool)
func (it *Iterator[T]) TotalPages() (int64, bool)
```

`ok` is false when the server did not send the value (or, for the iterator, before `Preview` or the first page with totals). `Meta` is a non-generic map type; the two iterator methods stay one-line field reads, so no new function is compiled per instantiation. `CurrentPage` and `PageSize` keep one return value: a collection response always carries them. The godoc of each says which request option makes the server send the total (`WithTotalElements`, `WithTotalPages`). The CLI's `c8ywait.Total` takes `n, _ :=` and keeps printing 0 for a missing total, as v2.59.0 did.

### D5 RetryOptions: one zero-value rule (Q2) and RetryAfterMax

With answer (b):

- `Count` 0 means the default, 3 retries. `api.RetryNone` (`const RetryNone = -1`) and any negative count mean no retry. `newRestyClient` (client.go:616) becomes `SetRetryCount(retryCount(r.Count))` with `0 -> 3`, `<0 -> 0`.
- The field docs and docs/API_DESIGN.md ("`RetryOptions{}` sends every request once") change: "`RetryOptions{}` keeps the defaults; `RetryOptions{Count: api.RetryNone}` sends every request once."
- The SDK's own tests that build `RetryOptions{}` or `Count: 0` to mean "no retry" are rewritten to `api.RetryNone` (grep before the change; a test that relied on the old meaning would otherwise wait 2 s to 30 s).
- With (a): `func NoRetry() *RetryOptions { return &RetryOptions{} }` and a doc note on each field. With (c): `Count *int`, nil meaning the default.

`RetryAfterMax time.Duration` (additive, under every answer): 0 means the default (2 minutes), a negative value means no cap. resty returns `Retry-After` before any clamp or delay strategy, so the cap is enforced in the SDK's retry condition (`shouldRetry`, client_retry.go): a 429 or 503 whose `Retry-After` is longer than the cap is not retried, and the response is the result. The caller still reads the wait from `core.Error.RetryAfter()`. Waiting less than the server asked is not an option: the next attempt would most likely fail the same way. The doc of `ClientOptions.Timeout` says that there is no default and that a context deadline is the per-call limit.

### D6 Debug logging through the Logger

- `debugLogMiddleware` (client.go:1171ff) logs one record per request and one per response through `c.Logger()` at `slog.LevelDebug`: message "request" or "response", attributes `method`, `path`, `status`, `duration`, `attempt`, `request_id`, and the headers and body as `slog.Group` values, redacted as today (`ShowSensitive` keeps them). The client certificate details become attributes of the request record.
- `ClientOptions.Debug` turns the records on; the handler of the Logger decides whether they are printed. So that `Debug: true` still shows something with no other setting, a client with `Debug` and no `Logger` uses `slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))` instead of `slog.Default()`. With a Logger, the caller sets its level (`slog.LevelDebug` to see the records). `SetDebug` and `SetDebugWithAuth` follow the same rule.
- One debug record per retry: `retry` with `method`, `path`, `status`, `attempt`, `wait`.
- The INFO messages of the HTTP layer keep their level. The doc sentence at client.go:251-253 is corrected.
- go-c8y-cli does not set `Debug` (grep: 0 uses of `Debug:` in ClientOptions and of `SetDebug`), so no CLI output changes.

## Risks / Trade-offs

- [A legitimately empty path parameter fails] -> the drift test lists every id-taking method; a parameter the platform allows to be empty goes into the httpcore table with a reason, and `{tenantId}` is exempt by design.
- [A caller that resent a POST on `Retryable` loses it] -> that resend could create a duplicate; the CHANGELOG migration table says to look the resource up first, and `GetOrCreate` exists for the inventory family.
- [`RetryOptions{}` now retries three times] -> listed in the CHANGELOG; the CLI sets `api.RetryNone` explicitly. Tests that build `RetryOptions{}` change in the same PR.
- [A server sends a long `Retry-After` and the call now fails at once] -> the caller sees the 429 or 503 and its `RetryAfter()`; `RetryAfterMax: -1` restores waiting.
- [The debug output changes shape] -> no consumer parses it; the CLI does not use it.
- [Compile cost] -> all new code is non-generic; the iterator methods keep one line each. `TestCompiledFunctionBudget` runs in both PRs.

## Test strategy

- 7a: `TestEmptyIDFailsBeforeRequest` (drift, dry run, every id-taking method); unit tests of `validate` (blank value, unresolved placeholder, `{tenantId}` exempt); the resolver sentinel (`errors.Is(err, core.ErrEmptyID)` for `ManagedObjects.Delete(ctx, "")`); a method x status table test of `Retryable` against httptest (GET, PUT, DELETE, POST, PATCH x 500, 502, 503, 503 with `Retry-After`, 429, timeout, refused connection, open circuit); the op tests of D3; `TestRetryableMatchesIsTemporary` keeps passing for failures before the request.
- 7b: Meta and iterator totals with and without totals in the page; `RetryOptions` zero value against a 503 (4 attempts with fast waits), `RetryNone` (1 attempt); `RetryAfterMax` (a 429 with `Retry-After: 3600` returns at once with `RetryAfter() == 1h`; `RetryAfterMax: -1` waits, checked with a short context deadline); debug records captured with a `slog` handler (redacted `Authorization`, no write to `os.Stderr`, one `retry` record per retry).
- All offline: `go test -race ./pkg/...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`, `go test ./pkg/c8y/internal/compilecost`. CLI: offline suites with no expectation changes.

## Implementation note (7a)

- The resolvers wrap the sentinel through a small helper, `core.EmptyReference(what)`, which keeps the text "empty <what>" and matches `core.ErrEmptyID` with `errors.Is`. The repository, dtm and other resolvers that had their own wording ("identifier cannot be empty", "external id is required", "fragment and series are required") use the sentinel too, and trim whitespace, so that `" "` fails like `""`.
- `validate` looks at `PathParams` only: resty v3 beta stores raw path parameters in the same map, and `SetPathParam` escapes the value, so a blank value arrives as `%20` and is unescaped before the check.
- `TestEmptyIDFailsBeforeRequest` has `permanent:` entries for methods whose string is not a path segment (a tenant id, which the client fills, a value of the body or the query, a file path). This is the table of D1 for parameters that may be empty on purpose.
- In `withRequestMetadata` and `Client.Request` a failure with no attempt made (`attempts == 0`) counts as idempotent, because nothing was sent.
- The binary downloads (`ExecuteBinary`) send the request themselves, not through `ExecuteResponseOnly`, so they call `validate` too. So does the preview of a deferred call (`api.WithDeferredExecution`): it builds the request in a dry run, which reports it to a dry-run handler, so an empty id fails there at once instead of when the executor runs. `TestEmptyIDFailsBeforeRequest` probes every method with a result, not only the honesty verbs (`Get`, `List`, `Create`, ...), because `Download`, `Activate` or `Enable` take an id as well. Outside those verbs a method may fail before the request with its own validation error (a file path, a value of the body); there the test only requires that nothing is sent or reported.
- The upserts (`UpsertWithConflictResolution`, `UpsertWithOptimisticLocking`) do not retry a temporary lookup error once the context of the call has ended: `core.IsTemporary` is true for `context.DeadlineExceeded`, but another attempt cannot succeed. The removed text matcher never retried a context error.

## Implementation note (7b)

- The SDK always installs its own retry wait schedule (`retryDelay` in client_retry.go) instead of resty's default, so that the `retry` debug record can say the wait. The default schedule is the same as resty's (capped exponential backoff with jitter, at least `WaitMin`, at most `WaitMax`); `Exponential` is unchanged. A 429 or 503 with a `Retry-After` header is waited for by resty without asking the schedule, so a retry hook logs the record for that case. With a nil `Retry` the wait and count defaults are applied in `newRestyClient` like for an empty `RetryOptions`.
- `RetryAfterMax` is enforced at the top of `shouldRetry`, for the statuses 429 and 503 only (resty ignores the header of other statuses). The 401 token renewal does not go through that rule.
- The debug records are written after the response arrived, as the old output was, so the `request` record comes first and the `response` record second, one pair per attempt. The body is one attribute `body`, the headers a group `headers`. The record `request` has no `request_id` unless the caller set the `X-Request-ID` header. Both records are skipped (no body is rendered) when the handler does not accept debug level. The token client of the browser login flow passes the logger of its parent client.
- Iterator totals are held in one small non-generic struct (`totals`) filled by the non-generic `totalsOf`, so the two accessors stay one-line reads and no code is compiled per type.
- Tests which built `RetryOptions{}` or `Count: 0` for "no retry" use `api.RetryNone`; the helper `fastRetry(0)` of the api tests maps 0 to `RetryNone`.
