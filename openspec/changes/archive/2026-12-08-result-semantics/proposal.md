## Why

The round 7 assessment of origin/v2 at 6d290d0f (2026-12-08, five dimensions, go-c8y-cli v3 at 046836d8b as the reference consumer) found defects in what a result tells the caller. They bite new users silently, and every one of them freezes at v2.0.0. docs/maintainers/V2_STABILIZATION_REVIEW.md §5 (design changes to make before freezing v2, the error contract) is the matching section. Each claim below was checked again on a worktree of origin/v2 at 6d290d0f with an offline probe (a throwaway test against httptest, deleted afterwards).

1. **An empty id hits the collection URL.** In a dry run, `client.Events.Delete(ctx, "", events.DeleteOptions{})` builds `DELETE /event/events/`, `client.Alarms.Get(ctx, "", ...)` builds `GET /alarm/alarms/`, `client.Operations.Get(ctx, "", ...)` builds `GET /devicecontrol/operations/` and `client.Events.Update(ctx, " ", ...)` builds `PUT /event/events/%20`, all with `Err == nil`. Only the services that resolve a reference first refuse (`ManagedObjects.Delete(ctx, "")` fails with "empty managed object reference", pkg/c8y/internal/lookup/scoped.go:51). There are 337 `SetPathParam` calls in 69 non-test files. The usual source of an empty id is a dry-run result: `Create(WithDryRun)` returns a zero `Data`, so `created.Data.ID()` is `""` and the next call gets it. A DELETE on a collection URL may be read by the platform as a delete by filter without filters.
2. **`Result.Retryable` tells callers to resend a POST.** A `POST /devicecontrol/operations` answered 500 gives `Retryable == true`, `Idempotent == false`, `Attempts == 1` (pkg/c8y/internal/httpcore/execute_helpers.go:176 and pkg/c8y/api/client_request.go:393 set `Retryable = core.IsTemporary(Err)` for any method). The client itself does not resend it (the retry rule of client-lifecycle), but docs/API_DESIGN.md:725-732 shows `if result.Err != nil && result.Retryable { // Safe to retry ... Operations.Create(...) }`. Cumulocity has no idempotency key, so following the docs creates a second operation, alarm or event. The field doc (pkg/c8y/op/result.go:61) says "a failed request may succeed when sent again", which is true and still unsafe.
3. **The op helpers classify errors by their text.** `isRetryableError` (pkg/c8y/op/get_or_create.go:189-222) matches "500", "503", "timeout", "connection refused" and others in `err.Error()` with a hand-written `contains`/`findInString`; `isConflictError` (pkg/c8y/op/upsert.go:270) matches "409" and "conflict". The probe: a 404 whose text names managed object `15003` is retryable, and `op.TryGetOrCreate` sent the create three times after one 500. The services do not call these helpers (they use `GetOrCreateR` and `UpsertR`), but the helpers are exported and documented on the op page.
4. **A missing total reads as zero.** `Meta.TotalElements()` and `TotalPages()` return 0 when the server sent no total (pkg/c8y/op/result_funcs.go:83-97; the probe got 0 and 0 for a page without them), and `Iterator.TotalCount()` and `TotalPages()` return the sentinel -1 until a page with totals was read (pkg/c8y/api/pagination/iterator.go:146-157). A platform that does not send totals, or a forgotten `WithTotalElements`, looks like an empty collection.
5. **`RetryOptions` has two zero-value rules.** `Count` 0 means no retries, while `WaitMin` and `WaitMax` 0 mean the default (pkg/c8y/api/client.go:337-347, :616-622), and `CircuitBreakerOptions` 0 means the default too. The probe: `Retry: &api.RetryOptions{WaitMin: time.Millisecond}` against a 503 sent the request once. It is documented ("`RetryOptions{}` sends every request once", docs/API_DESIGN.md), so it is a trap rather than a bug.
6. **A long `Retry-After` blocks a call.** resty's `backoffWithJitter.NextWaitDuration` returns the `Retry-After` of a 429 or 503 before any clamp (resty.dev/v3@v3.0.0-rc.4/retry.go:154-158), so `WaitMax` does not apply, and `ClientOptions.Timeout` has no default. A server answering `Retry-After: 3600` makes a call without a context deadline sleep an hour.
7. **The debug dump bypasses the Logger.** `debugLogMiddleware` writes 30 `fmt.Fprintf(os.Stderr, ...)` lines (pkg/c8y/api/client.go:1171ff), while the doc of `ClientOptions.Logger` (client.go:251-253) says the Logger receives "the request and response logs of Debug". A test cannot capture it and a service cannot filter it by level. Retries are not logged.

### Corrections to the assessment

- The synthesis said `Upsert` and `GetOrCreate` must "stop retrying their POST". They already do not retry the create on a temporary error: `UpsertWithConflictResolution` (upsert.go:119) and `UpsertWithOptimisticLocking` (upsert.go:256) retry only the lookup, which is a GET. The POST is resent by `op.TryGetOrCreate`, which loops while `Result.Retryable` is true, and `Retryable` comes from the text match. The fix is the same (classify by type, apply the rule of item 2), the reason is narrower.
- The CLI never reads `Result.Retryable` or `Idempotent` (0 uses in go-c8y-cli origin/v3 at 046836d8b), never sets `ClientOptions.Debug` or calls `SetDebug`, and calls `Meta.TotalPages()` once (pkg/c8ywait/checks.go:250) and `Meta.TotalElements()`, `Iterator.TotalCount()` and `Iterator.TotalPages()` never.
- go-c8y-cli v2.59.0 used go-retryablehttp v0.7.8, whose `DefaultBackoff` also returns `Retry-After` without a cap. Keeping the CLI unbounded therefore keeps v2.59.0 behavior, as the synthesis assumed.

## What Changes

- **BREAKING** (behavior, before v2.0.0): a request whose path parameter is empty or only whitespace, or whose path still holds an unresolved `{param}` placeholder, fails before it is sent, in a dry run too: `Status == op.StatusFailed`, `Retryable == false`, `errors.Is(err, core.ErrEmptyID)`. New sentinel `core.ErrEmptyID`. The empty-reference errors of the resolvers wrap it. A drift test dry-runs every id-taking method of every service with `""`.
- **BREAKING** (semantics, before v2.0.0; depends on Q1): `Result.Retryable` means "a resend is safe and may succeed". It is true for a temporary error of an idempotent request, and for any request the server did not process (429, 503 with `Retry-After`, an open circuit, a connection that was refused or a failure before the request was sent). It is false for a POST or PATCH that failed with a 500 or a timeout. `api.IsTemporary(err)` keeps the plain classification. The docs example changes to an `Update`.
- **BREAKING** (behavior, before v2.0.0): the op helpers classify by type instead of text (`core.IsTemporary`, and a 409 through `errors.Is(err, core.Error{Code: 409})`, which is what `api.ErrConflict` matches); the `Retryable` of a failed create in `op.GetOrCreate`, `op.TryGetOrCreate` and the `Upsert*` helpers follows the rule above, so `TryGetOrCreate` no longer resends a POST after a 500. `isRetryableError`, `isConflictError`, `contains` and `findInString` are deleted.
- **BREAKING** (signatures, before v2.0.0): `Meta.TotalElements()` and `Meta.TotalPages()` return `(int64, bool)`; `Iterator.TotalCount()` and `Iterator.TotalPages()` return `(int64, bool)` instead of -1.
- **BREAKING** (semantics, before v2.0.0; depends on Q2): with the recommended answer, `RetryOptions.Count` 0 means the default (3), like every other field, and the new constant `api.RetryNone` (-1) turns retries off.
- **BREAKING** (behavior, before v2.0.0): new field `RetryOptions.RetryAfterMax time.Duration` (0 means the default, 2 minutes; a negative value means no cap). A 429 or 503 whose `Retry-After` is longer is not retried and is returned at once; `core.Error.RetryAfter()` still tells the wait. The field is additive, but the default cap changes what a client does today: it waits for any `Retry-After`. The doc of `ClientOptions.Timeout` says there is no default and shows `context.WithTimeout`.
- **BREAKING** (output format, not API): `ClientOptions.Debug` logs each request and response through `Client.Logger()` at `slog.LevelDebug` with the attributes `method`, `path`, `status`, `duration`, `attempt` and `request_id`, redacted as today; nothing is written to `os.Stderr`. Each retry is logged at debug level with the wait. The doc of `ClientOptions.Logger` is corrected.
- go-c8y-cli: keeps the v2.59.0 requests and output. `pkg/cmdutil/clientv2.go:132` maps `HTTPRetryMax() == 0` to `api.RetryNone` (Q2 b) and sets `RetryAfterMax: -1`; `pkg/c8ywait/checks.go:250` takes the new `TotalPages` signature and keeps 0 for a missing total.

## Capabilities

### New Capabilities
- (none)

### Modified Capabilities
- `result-semantics`: `Retryable` means a resend is safe (MODIFIED "One retry answer"); totals tell a missing value from zero; the op helpers classify errors by type.
- `service-shape`: an empty path parameter fails before the request (an addition to R10).
- `client-lifecycle`: one zero-value rule for `RetryOptions`; a cap on `Retry-After`; the debug log goes to the Logger.

## Impact

- SDK: pkg/c8y/internal/httpcore (`TryRequest.validate`, the `Retryable` rule in execute_helpers.go), pkg/c8y/api/client_request.go, pkg/c8y/api/core (`ErrEmptyID`), pkg/c8y/internal/lookup and the resolvers that return "empty ... reference", pkg/c8y/op (get_or_create.go, upsert.go, result.go, result_funcs.go), pkg/c8y/api/pagination/iterator.go, pkg/c8y/api/client.go and client_retry.go (`RetryOptions`, `RetryAfterMax`, debug logging), the tests in pkg/c8y/api, docs/API_DESIGN.md (R10, Retry and Idempotency, Result type), README (Configuration), CHANGELOG.
- go-c8y-cli v3: 2 call sites (pkg/cmdutil/clientv2.go:132, pkg/c8ywait/checks.go:250). Requests and output stay those of v2.59.0; see tasks 7a.8 and 7b.8 for the one empty-id case to check.
- Compile cost: the validate step, the `Retryable` rule and the debug logging live in non-generic code; `Meta` is a non-generic map type; the two `Iterator` accessors stay one-line methods. `TestCompiledFunctionBudget` must pass unchanged.

## Open questions for the maintainer

**Q1. What should `Result.Retryable` mean?** Today it is `core.IsTemporary(Err)` for every method, so it is true for a POST that failed with a 500 or a timeout, and the docs example resends it.

- (a) Recommended: "a resend is safe and may succeed": temporary AND (the request is idempotent, OR the server said it did not process it: 429, 503 with `Retry-After`, an open circuit, a refused connection, a failure before sending), AND not a batch error. `api.IsTemporary` keeps the plain classification. The name and the docs already promise "safe to retry", the SDK's own retry rule resends a POST or PATCH only on a 429 or a 503 with `Retry-After`, and the CLI reads the field 0 times.
- (b) Keep `Retryable` as "temporary" and add a second field (`Resendable` or `SafeToRetry`); fix only the docs example. Two fields that differ only for POST and PATCH are easy to mix up.
- (c) Remove `Retryable`; callers combine `api.IsTemporary(result.Err)` and `result.Idempotent`. This removes a field that the README and `TryGetOrCreate` use.

Answer (2026-12-08): (a) Recommended. Tasks 7a.2, 7a.3 and 7a.4 depend on the answer.

**Q2. How should the zero values of `RetryOptions` work?** `Count` 0 means "no retries" while `WaitMin`, `WaitMax` and the circuit breaker fields 0 mean "default", so `&RetryOptions{WaitMin: time.Millisecond}` turns retries off without saying so.

- (a) Keep it (documented today); add `api.NoRetry()` and a doc note only.
- (b) Recommended: 0 means the default for every field (3 retries), as `aws-sdk-go-v2` `retry.Standard` treats `MaxAttempts`; "none" is the constant `api.RetryNone` (-1, any negative count). One rule for the whole struct and a named "off". The CLI change is one line and keeps its v2.59.0 behavior (every request sent once unless `--retries` is given).
- (c) Make `Count` a `*int` (stripe-go style). It works, but every caller then needs a pointer helper for a common setting.

Answer (2026-12-08): (b) Recommended. Tasks 7b.2 and 7b.7 depend on the answer.
