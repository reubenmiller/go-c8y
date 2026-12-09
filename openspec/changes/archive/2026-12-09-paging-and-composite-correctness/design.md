## Context

- Checked on go-c8y origin/v2 at bb8bc46b, go-c8y-cli origin/v3 at 6a2680022 and go-c8y-cli tag v2.59.0.
- The live probe (go-c8y PR #301, closed; run 48202437496) created 23 measurements, 12 operations, events and alarms on the CI tenant and listed them with each `revert` value, then walked them with the keyset and the offset strategy at page size 5. Only queries with both `dateFrom` and `dateTo` were checked.
- The time keyset (pkg/c8y/api/pagination/time_keyset.go) assumes that `PageRequest.Ascending` names the order the server returns. Each service maps its own `Revert` to `Ascending` and back (measurements/api.go:96-115, operations/api.go:108-125, events/api.go:95-112; alarms/api.go:94 only seeds `Before`).
- The fake server (filtering.go:195-217) sorts every time series newest first unless `revert=true`.
- Round 7 decided: any non-2xx is an error (R10); only idempotent methods are retried by default; `Retryable` means a resend is safe; `RetryNone` is -1; no resend of POST or PATCH after a 401. This change keeps all of them.

## Goals / Non-Goals

**Goals:**
- The keyset walk of every time series yields every item once, in the order the platform returns for the caller's options.
- A dry run of a get-or-create shows what a real run would do; a real run creates only when the reference is not found.
- The helpers and filters behave alike across services (`IgnoreConflict` as `IgnoreNotFound`, Count as List).
- Retries and pipelines report what happened: the cause of a timeout, the items not started.
- go-c8y-cli v3 gets back the v2.59.0 behavior of `measurements list --includeAll`, `operations list --includeAll`, `alarms count --status A,B` and `measurements createBulk --retries N`.

**Non-Goals:**
- A cursor that is not inclusive, or keyset paging for alarms with an ascending order (the platform has none).
- Retrying a request whose response holds a `bulkRequest` error (some items may be written).
- New pipeline stages, or a pipeline in go-c8y-cli.

## Decisions

### D1 Time series order and keyset mapping

| Entity | `revert=false` (default) | `revert=true` | Keyset `Ascending` |
|---|---|---|---|
| measurements | oldest first | newest first | `!opt.Revert` |
| operations | oldest first | newest first | `!opt.Revert` |
| events | newest first | oldest first | `opt.Revert` (unchanged) |
| alarms | newest first | not supported | `false` (unchanged) |

- measurements and operations: `base.Ascending = !opt.Revert`; the seed is `After = opt.DateFrom` when ascending, `Before = opt.DateTo` otherwise; each page sends `o.Revert = opt.Revert` (the caller's value), not `req.Ascending`. The first request of a walk is the request of today, so `--dry` in the CLI does not change.
- The keyset cursor is inclusive and drops the boundary items it already yielded (time_keyset.go), as today.
- The doc of `PageRequest.Ascending` (strategy.go:47) says "oldest first in the server's order" and names the table above; today it says "oldest-first paging (Cumulocity revert=true)", which is right only for events. The `Revert` doc of measurements already says "false: oldest first" (zz_generated_options.go:30-34); the `Revert` doc of operations names only `revert=true` and gets the `false` case.
- The fake server orders each entity as the table (filtering.go `OrderTimeItems` takes the default order per entity; alarms ignore `revert`). This lands in the same PR, so the SDK tests stay green.
- A live test (`TestLive_TimeseriesKeysetOrder`, from the probe of PR #301) stays in test/c8y_api_test and runs in the PR's test-live job: for each entity and each `Revert`, the keyset walk at page size 5 yields the same ids in the same order as the offset walk. It also covers a measurement and an operation query with no `dateFrom` and no `dateTo`, which the probe did not check. If the platform orders those differently, the mapping of that case changes in the same PR.

**Implementation note (8b, live test of PR #305).** The live test without dates showed that the platform honors `revert` only for a range query (`dateFrom` or `dateTo` set), as its doc says. Without a range, a collection comes in its default order and `revert` has no effect: measurements and events newest first, operations oldest first (in a range query the table above holds). So the mapping depends on the range:

| Entity | No range: order | Range: `revert=false` | Range: `revert=true` | Keyset `Ascending` |
|---|---|---|---|---|
| measurements | newest first | oldest first | newest first | range: `!Revert`, no range: `false` |
| operations | oldest first | oldest first | newest first | range: `!Revert`, no range: `true` |
| events | newest first | newest first | oldest first | range: `Revert`, no range: `false` |
| alarms | newest first | newest first | not supported | `false` |

`pagination.NewTimeRequest` seeds the walk with this order, and `pagination.PageRevert` sends the caller's `Revert` on the first page (the request of today) and, on the pages after it (they carry a date bound, so `revert` is honored), the value that keeps the order of the first page. Events change too: a walk of events with `Revert: true` and no dates was wrong before. The fake server follows the same rules (`OrderTimeItems`, per entity, ranged or not).

**Implementation note (8b review).** The fake server lists audit records in the order of events (`OrderEvent`): newest first, oldest first with `revert=true` in a range query. The platform takes `revert` for audit records in a range query (the `Revert` doc of `auditrecords.ListOptions`), so they do not use the alarm order, which ignores `revert`. Audit records have no keyset walk, so the SDK does not change.

### D2 Dry run reads references for real

- A get-or-create reads for real in a dry run: the lookup (`ext:`, `name:`, `query:`, an id) and the read of the found object. Only the create is a dry-run request. `ResolutionContext` already does this for every resolver, so the lookup of the family `GetOrCreate` (internal/lookup/family.go:78, through the resolver) and of `repoitem.GetOrCreate` is real today. Their read of the found object is not: it is a dry-run GET, so the result is `Skipped` with `Meta["found"] == true` and an empty `Data` (probe). `managedobjects.GetOrCreate` (get_or_create.go:82-118 and :180-215), the family and `repoitem.GetOrCreate` read the found object through `ResolutionContext` too.
- Confirmed by the maintainer (2026-12-09): the read of the found object is real in a dry run, also in the family `GetOrCreate` and the repository `GetOrCreate`.
- The result-semantics requirement "Dry run is pure" is restated: a dry run sends no request that changes data; it may send the GET requests of a reference lookup and of a get-or-create read, and reports them in the request log as sent.
- `WithDryRun` (api/context_options.go) says the same.

### D3 Get-or-create creates only on not found

- `managedobjects.GetOrCreate` (the `ext:` path at get_or_create.go:200-205) creates only when the lookup result is a not-found (`core.IsNotFound(err)`, an empty `name:` or `query:` result). Any other lookup error (401, 500, a refused connection, a timeout) ends the call with that error, and `Meta["found"]` is not set. The family `GetOrCreate` (family.go:76-90) and `repoitem.GetOrCreate` (repoitem.go:95-115) already follow this rule; 8c adds tests for them.
- The error text names the reference: `getOrCreate "ext:c8y_Serial:SN-1": <cause>`. No new error type.
- The `nolint` comment at get_or_create.go:201 goes.

Implementation note (8c review): the repository services share `repoitem.FindByRef` between `GetOrCreate` and `Upsert`. A failed lookup of either names the operation and the reference (`getOrCreate "name:tedge:apt": <cause>`, `upsert "name:tedge:apt": <cause>`) and leaves `Meta["found"]` unset, as `managedobjects.GetOrCreate` does. Because the find is shared, `Upsert` also reads the found item for real in a dry run; only its update or create is a dry-run request. go-c8y-cli does not call these methods.

### D4 Devices.Create marks a device (Q2)

- `Devices.Create` sets `c8y_IsDevice: {}` on a map body and on the typed fields (as a fragment) when they do not set it, through the defaults hook that `DeviceGroups.Create` and `Agents.Create` already use (internal/lookup/family.go:57-67). A raw body (`json.RawMessage`, `[]byte`, `string`) is sent unchanged.
- go-c8y-cli `devices create` sends raw JSON that already holds the marker (create_create.go:101-102, :122), so its request does not change.
- If Q2 is answered (b), this decision is replaced by a doc on `Devices.Create` in names-types-and-docs.

Implementation note (8c review): `Devices.Create` uses `lookup.Family.Create` with a defaults hook that sets `c8y_IsDevice`, so it shares the code of the other families. `Family.Create` now adds the defaults to a copy of a map body (before, it changed the map of the caller) and also to an empty document (options with no body and no typed fields), for every family. go-c8y-cli sends raw bodies, so its requests do not change.

### D5 Ignore helpers match the error

- `IgnoreConflict` clears the result when `HTTPStatus == 409` or `api.StatusCode(r.Err) == 409` (api/helpers.go:118), as `IgnoreNotFound` does with `core.IsNotFound`. `IgnoreStatusCodes` does the same for each code. The status of the result becomes `StatusDuplicate` for 409 and `StatusSkipped` otherwise, as today.
- The op package must not import api (import cycle). The check uses `core.ErrHasStatus` (core is already imported by op).

Implementation note (8c): `IgnoreStatusCodes(r, 404)` now also clears the failed lookup of a name, external id or query (HTTPStatus 0, the error is a 404). `TestLookupFailureHasNoHTTPStatus` asserted the opposite; it now asserts the match. This follows from the rule above, so `IgnoreNotFound` and `IgnoreStatusCodes(404)` agree.

### D6 Count filters encode as List

- `alarms.CountOptions` gets `url:"severity,comma,omitempty"`, `url:"status,comma,omitempty"` and `url:"type,comma,omitempty"`, the tags of `ListOptions`. It also gets `WithSourceChildren` and `WithSourceAdditions`, which the count endpoint takes (docs/c8y-oas.yml, `getNumberOfAlarms`) and `ListOptions` has (alarms/api.go:478, :490). A drift test compares the URL tags of the shared fields of every `CountOptions` and `ListOptions` pair (alarms, events, measurements, operations), so the two cannot drift again.
- go-c8y-cli `alarms count --status ACTIVE,CLEARED` sends `status=ACTIVE,CLEARED` again (v2.59.0 used `WithStringSliceCSV`).

### D7 A deadline during a retry keeps the cause

- When the context ends while the client waits before a retry, the error is `fmt.Errorf("%w (last attempt: %w)", ctx.Err(), lastErr)`. `errors.Is(err, context.DeadlineExceeded)` stays true, so go-c8y-cli still prints `command timed out` with exit code 106 (pkg/c8ystream/errors.go:42). `errors.Is(err, syscall.ECONNREFUSED)` is also true.
- The last error is kept by the retry hook that already sees each attempt (api/client_retry.go:206-224).
- A context that ends during the first attempt (no retry yet) keeps today's error.

### D8 Requests with several items follow the retry rule of a POST

- The five builders that set `SetRetryCount(0)` (measurements/api.go:450, managedobjects/api.go:284 and :320, trustedcertificates/bulk.go:40, devices/registration/api.go:340 and :353) drop it.
- They follow the rule of every POST: retried on 429, and on 503 with a `Retry-After` header (the platform did not process the request), and on every retryable status when `RetryNonIdempotent` is set. A response whose body holds a `bulkRequest` object (a `*core.BatchError`) is never resent, whatever the options say, because some items may be written.
- `Result.Retryable` of a batch request is true only for 429 and for 503 with `Retry-After` (httpcore/execute_helpers.go sets it false for batches today).
- The client-lifecycle requirement "Retry rule by method" and the batch-outcomes requirement "Batch requests are never retried automatically" are restated.
- go-c8y-cli sets `RetryNonIdempotent` when `--retries` is above 0 (clientv2.go:146-150), so `measurements createBulk --retries 2` retries a 500 again, as v2.59.0 did through go-retryablehttp. Without `--retries`, `RetryNone` sends one request.
- Confirmed by the maintainer (2026-12-09): retrying measurement collections on a plain 500 with `RetryNonIdempotent` may write duplicates, as v2.59.0 did.

**Implementation note (8d).**
- D7: resty passes a nil error to its retry hooks (it overwrites the variable before it calls them), so the last attempt is recorded by the retry condition (`shouldRetry`, which gets the real error) in a holder on the request context (internal/contexthelpers/last_attempt.go). `ExecuteResponseOnly` and `Client.Request` wrap the error. The `(last attempt: ...)` suffix is also added when the context ends during an attempt after a retry, not only during the wait; the first attempt keeps today's error.
- D8: `ManagedObjects.UpdateBulk` is a PUT. It follows the rule of a POST as the spec says (`retryrule.BulkUpdate`: a PUT of a managed object collection), so a 5xx is retried only with `RetryNonIdempotent`, and its `Result.Idempotent` is false.
- D8: the two bulk registration builders keep `SetRetryCount(0)`. They send multipart requests, which resty cannot send again: it closes the file of `FilePath` after the first attempt (`seek ...: file already closed`) and cannot rewind a form field (`Register`) or a reader without `Seek` (`reader is not seekable`), so a retry would replace the error of the response. A 429 or a 503 with `Retry-After` still gives `Retryable == true`.
- D8: `Resendable` stays false for any `core.BatchError`, so a 429 with a `bulkRequest` body is not `Retryable`, which matches that it is never resent.

### D9 Pipeline contract (Q4)

- Return value of `ForEach` and `Collect`:
  - nil when every item succeeded;
  - `*AbortError` when `MaxErrors` or `ErrorThreshold` stopped the run;
  - `*PipelineError` when the run completed and some items failed;
  - when the context ended: `errors.Join(ctx.Err(), pipelineErr)` where `pipelineErr` is the `*PipelineError` of the failures so far (nil when there are none), so `errors.Is(err, context.Canceled)` and `errors.As(err, &pe)` both work.
- After the context ends, the pipeline calls no new `fn` and reads no new item from the source. Items already running finish; their results go to `OnError` and `OnProgress` (pipeline.go:546-548 drops them today).
- Items read from the source but not started are passed to `Options.OnSkipped(item any)` and counted in `Stats.Skipped`. `any` is used because `Options` is not generic; the doc shows the type assertion.
- `OnProgress` is called once more after the last item with the final `Stats`.
- The doc of `ForEach` (pipeline.go:85-89) and the package doc state the contract.
- Implementation note (8e): the context error is joined only when the run was cut short (an item was skipped or the source was stopped early). A caller that cancels after the last item finished gets the normal result, not `context.Canceled`. An error element which the source yields after the context ended (like `FromChannel` does) is not counted as a failure. `Stats.Total` is Completed + InFlight + Skipped.
- If Q4 is answered (b), only the docs change; with (c), `OnSkipped` and `Stats.Skipped` are left out.

## Risks / Trade-offs

- [The keyset mapping is wrong for queries with no dates] -> the live test of D1 checks them in the same PR, and the first request is unchanged.
- [Real reads in a dry run surprise a caller] -> they were already real for every resolver; the spec and `WithDryRun` now say so, and the request log reports them as sent.
- [Retrying a batch after a 500 with `RetryNonIdempotent` may write twice] -> this is what the option means for any POST, and what v2.59.0 did; the default stays off, and a `bulkRequest` error is never resent.
- [`Devices.Create` changes a body] -> only map and typed bodies, only when the marker is missing; a raw body is unchanged; release note.
- [Pipeline callers check `err == nil` after a cancel] -> they got a `*PipelineError` or `context.Canceled` before; both still match with `errors.As` and `errors.Is`.

## Compile cost

No new generic type or instantiation. D5 adds one condition to `IgnoreConflict` and `IgnoreStatusCodes`, in the shape of `IgnoreNotFound`: no new function, and a few bytes of text per `Result` instantiation. D9 adds a few lines to the generic `execute`, compiled only by callers of pipeline. `TestCompiledFunctionBudget` stays at or under 2,093 functions and under the text budget of 330,000 bytes (arm64); the PR body reports both numbers.

## Test strategy

Offline, in test/c8y_api_test and the package tests, one test per scenario of the spec deltas: a keyset walk of 23 measurements and 12 operations at page size 5 against the fake with both `Revert` values (every id once, same order as offset); a dry-run `Devices.GetOrCreate` with `ext:` for an existing and a missing serial; a lookup that fails with 500 does not create; `Devices.Create` with a map, a typed and a raw body; `IgnoreConflict` on `op.Failed(api.ErrConflict)`; Count and List of alarms send the same query string; a timeout during a retry against a closed port matches both `context.DeadlineExceeded` and `syscall.ECONNREFUSED`; a measurement collection that gets 429 then 201 is sent twice, one that gets a `bulkRequest` 500 with `RetryNonIdempotent` once; pipeline cancel after one failure (both `errors.Is` and `errors.As`, `OnSkipped` gets the rest, every started item reported) with `-race`. The live keyset test runs in the PR's test-live job.
