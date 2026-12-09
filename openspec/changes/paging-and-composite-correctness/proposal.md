## Why

The round 8 usability test (2026-12-09: five agents built fleet-health, firmware-rollout, alarm-escalation, measurement-etl and tenant-as-code against the fake server; a reviewer verified the friction) found that the SDK gives wrong or silent results on core paths. Agent scores averaged 7.2 and the reviewer's adjusted scores 6.0, mostly because of the items below. docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover them. Each item was checked again on origin/v2 at bb8bc46b, with a throwaway offline probe where it was cheap, and the keyset order on a real tenant (live probe, go-c8y PR #301, closed, run https://github.com/reubenmiller/go-c8y/actions/runs/48202437496).

1. **The time keyset walks measurements and operations the wrong way.** `ListAll` sets `Ascending: opt.Revert` for measurements (measurements/api.go:96, :109), operations (operations/api.go:108, :121) and events (events/api.go:95, :108). The live probe found: measurements and operations return the oldest first for `revert=false` and the newest first for `revert=true`; events return the reverse; alarms have no revert option and always return the newest first. So the mapping is right only for events. With page size 5, the keyset `ListAll` of 23 measurements yielded 9 items, 5 distinct, 4 duplicates, for both `Revert` values, and of 12 operations 9 items, 5 distinct; the offset strategy and the event and alarm walks were right. The fake server sorts every time series newest first unless `revert=true` (internal/pkg/fakeserver/filtering.go:195-217), so no offline test caught it. go-c8y-cli `measurements list --includeAll` and `operations list --includeAll` use this walk (pkg/c8ystream/pagination.go:48-63; v3 uses the time keyset only for `--includeAll` or `--paginationStrategy time`), so on a real tenant they print a wrong subset with duplicates today. v2.59.0 followed the `next` links of the first request (pkg/request/request.go:448-500 at tag v2.59.0) and printed every item in the platform order.
2. **GetOrCreate with an `ext:` reference fails in a dry run, and creates after any lookup error.** Probe: `Devices.GetOrCreate(dryCtx, "ext:c8y_Serial:SN-1", ...)` gives `Failed` with `empty managed object reference`; `name:d` gives `Skipped` with a POST. The lookup step checks only `identResult.Err` (inventory/managedobjects/get_or_create.go:200-205): the dry-run identity read has no error and no data, so the next `Get` has an empty id. The same lines also treat every identity error (401, 500, a refused connection) as "not found" and create. The `name:` and `query:` paths report their lookup as a dry-run request (get_or_create.go:88) and so always plan a create, while the scoped family (`DeviceGroups.GetOrCreate`, internal/lookup/family.go:76-90) and every resolver look up for real in a dry run (`ResolutionContext`, internal/contexthelpers/deferred.go:41). But the family and the repository `GetOrCreate` (repository/internal/repoitem/repoitem.go:98) then read the found object with a dry-run GET. Probe: `DeviceGroups.GetOrCreate` and `Software.Items.GetOrCreate` of an existing item in a dry run give `Skipped` with `Meta["found"] == true` and an empty `Data`. Both already create only on not found.
3. **`Devices.Create` does not mark a device.** Probe (dry run): `Devices.Create{Name: "d1"}` sends `{"name":"d1"}`; `DeviceGroups.Create{Name: "g1"}` sends `{"c8y_IsDeviceGroup":{},"name":"g1","type":"c8y_DeviceGroup"}`; `Agents.Create{Name: "a1"}` sends `{"c8y_IsDevice":{},"com_cumulocity_model_Agent":{},"name":"a1"}`. devices/api.go:211-215 passes the options through, while `Devices.GetOrCreate` adds `c8y_IsDevice` (devices/api.go:238-241). fleet-health created 30 objects that no device query found. (Q2)
4. **`IgnoreConflict` does not clear a faked conflict.** Probe: `op.Failed[T](api.ErrConflict, false).IgnoreConflict()` stays `Failed` with `[409]`, while `op.Failed[T](api.ErrNotFound, false).IgnoreNotFound()` becomes `Skipped`. `IgnoreNotFound` also matches the error (op/result.go:276); `IgnoreConflict` (op/result.go:301-309) and `IgnoreStatusCodes` (op/result.go:327-341) read only `HTTPStatus`. A fake built as docs/TESTING.md shows breaks code that uses `IgnoreConflict`.
5. **`alarms.Count` encodes list filters differently from `List`.** Probe (dry run): Count sends `severity=MAJOR&severity=MINOR&status=ACTIVE&status=CLEARED`, List sends `severity=MAJOR%2CMINOR&status=ACTIVE%2CCLEARED`. `CountOptions` lacks the `comma` tag on `Severity`, `Status` and `Type` (alarms/api.go:133, :141, :144). go-c8y-cli `alarms count --status ACTIVE,CLEARED` builds `CountOptions` (pkg/cmd/alarms/count_count.go:98-117), so v3 repeats the parameter; v2.59.0 sent one comma-separated `status` (`flags.WithStringSliceCSV("status", ...)`, pkg/cmd/alarms/count/count.auto.go:122 at tag v2.59.0).
6. **A deadline during a retry hides the cause.** Probe: `DeviceGroups.Get(ctx, "name:x")` against `127.0.0.1:1` with a 700 ms timeout and retries returns `context deadline exceeded`; the refused connection is not in the error. Without a timeout, fleet-health waited about 19 s (the default 3 retries) before it saw "connection refused".
7. **Requests with several items are never retried, not even after a 429.** `SetRetryCount(0)` is set on measurements `CreateMany` (measurements/api.go:450), managed objects `CreateBulk` and `UpdateBulk` (inventory/managedobjects/api.go:284, :320), trusted certificates `CreateBulk` (trustedcertificates/bulk.go:40) and the bulk registration (devices/registration/api.go:340, :353). A 429 or a 503 with `Retry-After` means the platform did not process the request, so a resend is safe; measurement-etl wrote its own retry loop. go-c8y-cli sets `RetryNonIdempotent` to keep v2.59.0, which retried every method through go-retryablehttp when `--retries` was given (pkg/cmdutil/clientv2.go:146-150), but `measurements createBulk --retries 2` is never retried on v3.
8. **The pipeline contract is wrong in its doc and loses results on cancel.** The `ForEach` doc says it returns nil when items failed (api/pipeline/pipeline.go:85-89); the code returns `*PipelineError` (pipeline.go:654-662). Probe: one failure, then a cancel: the error is a `*PipelineError`, `errors.Is(err, context.Canceled)` is false, `fn` ran 3 times and `OnProgress` was called once, because a worker drops its result when the context ends (pipeline.go:546-548). A caller cannot tell which items were never started (firmware-rollout wrote a diff of its own). (Q4)

### Corrections to the report

- The report asked to "treat a skipped dry-run read as not found" in `GetOrCreate`. That would make every dry-run plan say "create", also for objects that exist, while the scoped `GetOrCreate` and all resolvers already read for real in a dry run. The design makes the lookup of `managedobjects.GetOrCreate` a real read too (D5), which also fixes `ext:`.
- The report assumed "WithDryRun is pure: reads are not sent". Reference lookups have always been sent in a dry run (`ResolutionContext`); the result-semantics spec "Dry run is pure" did not say so. This change states the rule.
- The report proposed "until then, default these two entities to the offset strategy". The live probe confirmed the direction, so the fix goes in directly.
- New findings, not in the report: item 2 (any identity error creates), the CLI parity gaps of items 1, 5 and 7, and that alarms on the fake honor `revert` (the platform ignores it).
- "Consider one fast retry for connection refused" stays dropped (round 7, docs/ROADMAP_AFTER_V2.md).

## What Changes

- Time keyset (fix, no API change): measurements and operations walk oldest first for `Revert == false` and newest first for `Revert == true`; events keep their mapping; alarms walk newest first. `Revert` is sent as the caller set it on every page; the first request is unchanged. The fake server orders each entity as the live probe found. A live test that compares keyset and offset stays in the suite.
- **BREAKING** (behavior, before v2.0.0): every `GetOrCreate` reads for real in a dry run (lookup and read of the found object) and reports only the create as a dry-run request; only a not-found lookup creates, any other lookup error ends the call with that error; the error text names the reference.
- **BREAKING** (behavior, before v2.0.0): `Devices.Create` adds `c8y_IsDevice` to a map body and to the typed fields when they do not set it, as `DeviceGroups.Create` adds its marker. A raw JSON body is sent unchanged. (Q2)
- `IgnoreConflict` and `IgnoreStatusCodes` also match the status of the error, as `IgnoreNotFound` does (fix, no API change).
- `alarms.CountOptions` sends `Severity`, `Status` and `Type` as comma-separated values, as `ListOptions` does (fix, no API change), and gets `WithSourceChildren` and `WithSourceAdditions`, the two filters of the count endpoint it lacks (additive).
- When the context ends during a retry wait, the error is the context error (`errors.Is` keeps matching it) and its text names the last attempt's error.
- **BREAKING** (behavior, before v2.0.0): requests with several items follow the retry rule of a POST: retried on 429 and on 503 with `Retry-After`, and with `RetryNonIdempotent` like any POST. A response with a `bulkRequest` error is never resent.
- **BREAKING** (behavior and doc, before v2.0.0): pipeline: the context error wins (`errors.Is(err, context.Canceled)` after a cancel, joined with the failure summary), `*PipelineError` for a run that completed with failures, `*AbortError` for `MaxErrors` and `ErrorThreshold`, nil only when every item succeeded; no new `fn` call after the context ends; every finished item is reported to `OnError` and `OnProgress`; new `Options.OnSkipped` and `Stats.Skipped` for items read from the source but not started. (Q4)

## Capabilities

### New Capabilities

- `time-series-paging`: the order of each time series on the platform, the keyset walk that follows it, and the fake server order.
- `pipeline-execution`: what `pipeline.ForEach` and `pipeline.Collect` return and report.

### Modified Capabilities

- `result-semantics`: a dry run reads references for real; `IgnoreConflict` matches the error; a deadline during a retry keeps the cause.
- `service-shape`: `Devices.Create` marks a device; get-or-create creates only when nothing is found; Count and List encode filters alike.
- `client-lifecycle`: the retry rule covers requests with several items.
- `batch-outcomes`: requests with several items are retried only when the platform did not process them.

## Impact

- go-c8y: pagination (doc of `PageRequest.Ascending`), measurements, operations (ListAll), internal/pkg/fakeserver (order), inventory/managedobjects (GetOrCreate), internal/lookup (family GetOrCreate), devices (Create), op (IgnoreConflict, IgnoreStatusCodes), alarms (CountOptions), the retry code of api and internal/httpcore, the five bulk request builders, pipeline.
- Compile cost: no new generic instantiation and no new function reachable from `api.Client`. `pipeline.execute` grows by a few lines; it is compiled only where a caller instantiates it, and the compile-cost probe does not use pipeline. `IgnoreConflict` is a `Result` method, so its extra condition adds a few bytes per `Result` instantiation. `TestCompiledFunctionBudget` (2,093 of 2,150 functions, 316,976 of 330,000 bytes on arm64 at bb8bc46b): the function count must not rise, and the text must stay under the budget.
- go-c8y-cli v3 (origin/v3 at 6a2680022), three CLI PRs, each pinned to its SDK PR head:
  - 8b: `measurements list --includeAll` and `operations list --includeAll` print the v2.59.0 items in the v2.59.0 order again; the first request and `--dry` are unchanged. Offline tests, and expectations that encoded the old fake order.
  - 8c: `alarms count --status A,B` sends one comma-separated `status` again, as v2.59.0. `devices create` is unchanged: its body is raw JSON that already holds `c8y_IsDevice` from its required template (pkg/cmd/devices/create_create.go:101-102, :122). The CLI uses no `GetOrCreate`; its one `IgnoreConflict` (pkg/cmd/microservices/serviceuser/create_create.manual.go:129) gets a real 409 and is unchanged.
  - 8d: `measurements createBulk --retries N` retries again, as v2.59.0. Without `--retries` (`RetryNone`) nothing changes. A timeout still prints `command timed out` with exit code 106 (pkg/c8ystream/errors.go:42 matches `context.DeadlineExceeded`, which the new error keeps). The CLI does not use pipeline.
  - No CLI request or output differs from v2.59.0 after these PRs, so docs/proposals/BREAKING_CHANGE_CANDIDATES.md gets no new entry; the three restored behaviors are listed in the CLI PR bodies.

## Open questions for the maintainer

### Q2. Should `Devices.Create` add `c8y_IsDevice`?

- (a) Recommended: yes, for a map body and the typed fields, when they do not set it; a raw JSON body (`json.RawMessage`, `[]byte`, `string`) is sent unchanged, as `DeviceGroups.Create` and `Agents.Create` do. The CLI is unchanged (raw JSON with the marker). A caller who wants a plain managed object uses `ManagedObjects.Create`.
- (b) No code change: the godoc of `Devices.Create` says loudly that it does not add the marker, and points to `Devices.GetOrCreate` and `model.Frag(devices.FragmentIsDevice, ...)`.
- (c) Remove `Devices.Create` and keep only `ManagedObjects.Create` and `Devices.GetOrCreate`. Breaks every caller for little gain.

Answer (2026-12-09): (a) Recommended: `Devices.Create` adds `c8y_IsDevice` to map and typed bodies; raw bodies are sent unchanged.

Tasks marked (Q2) follow the answer. With (b) task 8c.2 becomes a doc task in PR 8g.

### Q4. What is the pipeline error and cancel contract?

- (a) Recommended: the context error wins: after a cancel or a deadline the error matches `errors.Is(err, ctx.Err())` and is joined with the `*PipelineError` of the failures so far; `*AbortError` for `MaxErrors` and `ErrorThreshold`; `*PipelineError` for a run that completed with failures; nil only when every item succeeded. The pipeline calls no `fn` after the context ended, reports every finished item, and reports the items it read but did not start with `Options.OnSkipped(item any)` and `Stats.Skipped`. The final `OnProgress` call has the final `Stats`.
- (b) Docs only: say that a run with failures returns `*PipelineError` and that a cancel after a failure is not `context.Canceled`; keep the dropped results.
- (c) As (a) without `OnSkipped` and `Stats.Skipped`; callers diff their own input.

Answer (2026-12-09): (a) Recommended: the context error wins, skipped items are reported with `OnSkipped` and `Stats.Skipped`.

Tasks marked (Q4) follow the answer. With (b), task 8e.4 (docs) is the only task of PR 8e.
