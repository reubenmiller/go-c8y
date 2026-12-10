## Why

The round 8 re-run (task 8z, 2026-12-09) left small items in four of the five apps: a slice of measurement values that does not fit the options, items the pipeline never read, a `bygroupid` recipe with an unstated scope, and log lines that are noisy or hard to read. Each costs a user a workaround or a surprise, so together they keep the apps below 9 (goal items 3, 4 and 5, 2026-12-10). docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover them; the re-run and a live probe are their source.

Each item was checked on origin/v2 at 5fee4e23, and the `bygroupid` scope on a real tenant with the live probe of go-c8y PR #312 (closed unmerged; run https://github.com/reubenmiller/go-c8y/actions/runs/48430149920).

1. **Measurement values do not fit `CreateOptions.Fragments`.** The builders return `model.MeasurementFragment` (api/model/measurements.go:239-292), and `measurements.CreateOptions.Fragments` is `[]model.Fragment` (measurements/api.go:254-258). Go has no conversion from `[]model.MeasurementFragment` to `[]model.Fragment`, so measurement-etl copies its values one by one.
2. **The pipeline does not report items it never read.** `OnSkipped` gets the items read but not started; its doc ends with "Items that were not read from the source are not reported" (api/pipeline/pipeline.go:48-61). In firmware-rollout, a canceled batch of 12 reported 4 through `OnSkipped`; the app found the other 5 with its own diff against the slice.
3. **The scope of `bygroupid` is unstated, and the fake differs from the platform.** The childassets package doc offers `bygroupid` to read "the whole managed objects" of the assets of a group (managedobjects/childassets/doc.go:12-21) without saying which objects. The fake returns the subtree: child devices, assets and additions at any depth (`groupMembers`, internal/pkg/fakeserver/handler_inventory.go:531-551), and its test asserts that (cli_gaps_test.go:143-209). Live probe: `bygroupid(G)` returns the direct children of G only: its child assets (a subgroup and a device) and its child additions; `bygroupid(<device>)` returns the child devices of the device. Objects one level further down are not returned. fleet-health lost its subgroup attribution on the fake and went back to the IDs recipe.
4. **The partial outcome of a measurement collection is not documented.** The `CreateMany` doc covers `BatchAppliedNone` and `BatchAppliedUnknown` (measurements/api.go:420-425), not `BatchAppliedPartial`, which `core.NewBatchError` sets when the error names a marker fragment (core/batch.go:107-134). There is no recipe for an input larger than one request, and none for "create an operation unless one is open" (firmware-rollout wrote it by hand).
5. **Log records are hard to read.**
   - Some messages are format strings: `Retrying in %ds` (realtime_client.go:828; notification2/notification2.go:580), `Establishing connection to %s` (realtime_client.go:857; notification2.go:507), `Subscribing to %s` (notification2.go:748), `Proxying traffic to %v via %v for %v` (pkg/remoteaccess/client.go:178, :265).
   - Durations are `slog.Duration` values, which the JSON handler writes as integer nanoseconds: `retryIn` (pkg/microservice/notifications.go:138, :177), `duration` and `wait` of the debug log (api/debug_log.go:72, :105). alarm-escalation logged `"retryIn":1000000000`.
   - A normal close logs at Info: "ws ReadJSON" with `use of closed network connection` and "Connection has been closed by the client" (realtime_client.go:918-922), "Context cancelled, unsubscribing" (:1242), "Context cancelled before subscription completed" (:1228), "Successfully disconnected with server" (:966); notification2 "Channel has been closed", "Worker is shutting down" and "unsubscribing" (notification2.go:707, :831, :839). firmware-rollout saw three Info lines on every shutdown.
   - A dry-run request without a handler logs one Info line "DRY RUN" (api/middleware.go:160-175, api/websocket.go:522-535), and a dry-run subscribe "DRY RUN subscribe" (realtime/dryrun.go:83-92). tenant-as-code printed 10 such lines before its own plan.

## What Changes

- `measurements.CreateOptions.Values []model.MeasurementFragment`: the measurement values, merged after `Fragments`. It works for `Create` and for the items of `CreateMany`. Additive. (Q3)
- `pipeline.Options.ReportUnread`: when a run stops early, the pipeline reads the rest of the source without calling `fn` and reports each item to `OnSkipped` (and `Stats.Skipped`). For in-memory sources such as `FromSlice`. Additive.
- The childassets doc states the scope of `bygroupid` (direct children: child assets, child additions and child devices), and the fake server returns the same. Fake and doc only.
- Docs: the partial outcome of `CreateMany`, a recipe that splits a large input into requests with the position of a failed item, and a recipe for "create an operation unless one is open".
- **BREAKING** (log output, before v2.0.0): log messages are constant strings with the values in attributes; durations are logged as duration text (`"retryIn":"2s"`); a normal close of a realtime or Notification 2.0 client logs at Debug only; a dry-run request or subscribe without a handler logs at Debug. No API change. go-c8y-cli maps the new records to its v2.59.0 texts.

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `public-surface`: measurement values go into the options as built; the dry-run log line is Debug; the child list recipe states its scope.
- `pipeline-execution`: unread items can be reported.
- `fake-server-fidelity`: `bygroupid` lists the direct children.
- `batch-outcomes`: the collection doc covers every outcome.
- `client-lifecycle`: log records are structured and quiet on a normal close.

## Impact

- go-c8y: measurements (`CreateOptions.Values`), pipeline (`Options.ReportUnread`), childassets, childdevices and childadditions docs, internal/pkg/fakeserver (`groupMembers`), the realtime and notification2 clients, pkg/microservice, api (debug log, dry-run log), operations docs, docs/OBSERVABILITY.md, docs/TESTING.md, CHANGELOG.
- Compile cost: `Values` is a field (its merge goes into the non-generic body builder); `ReportUnread` adds a few lines to the generic `execute`, which is compiled only where a caller uses pipeline; the log changes are in non-generic code. `TestCompiledFunctionBudget` (2,093 functions, 317,376 bytes on arm64 at 5fee4e23) must not gain a function.
- go-c8y-cli v3 (origin/v3 at 5b6ecb86e):
  - It does not import pipeline, builds measurement bodies as raw JSON (pkg/cmd/measurements/create_create.go) and uses `bygroupid` only in requests (for example `devices list --group`), which do not change. Its offline suite runs against the new fake in 9f: no test asserts a subtree (`grep bygroupid tests/offline` finds nothing).
  - Logs: it writes the records of the websocket clients in the v2.59.0 format with its own handler, which maps SDK messages and attributes to the old texts (pkg/cmdutil/wslog.go:142-217) and logs the realtime Debug records at Info (`debugAsInfo`, wslog.go:33-36). The new constant messages need new mappings ("Retrying" with `retryIn` to `Retrying in 5s`, "Establishing connection" with `url`), and the notification2 records that move to Debug keep the v2.59.0 level through a level list in the handler ("Channel has been closed" was Info in v2.59.0). With these, `--verbose` and `--debug` print the v2.59.0 text (9g CLI). Its HTTP client logger keeps only Warn and above (pkg/cmdutil/clientv2.go:271) and its runner always sets a dry-run handler (pkg/c8ystream/runner.go:463), so the dry-run and debug-log changes are not visible.
  - No entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md.

## Decisions (answered 2026-12-10)

### Q3. How do measurement values go into the options?

- (a) Recommended: a typed field `measurements.CreateOptions.Values []model.MeasurementFragment`, merged after `Fragments` (D1). It is where a reader of `CreateOptions` looks, it needs no conversion, and it costs no generic code.
- (b) A generic helper `model.FragmentsOf[T model.Fragment](items ...T) []model.Fragment`. It helps any typed fragment slice (also of managed objects), but the user must find it, and each type it is used with compiles its own copy.
- (c) Both.

Answer (2026-12-10): (a) Recommended.

Tasks marked (Q3) follow answer (a); the options (b) and (c) are the alternatives that were not taken. With (b), task 9f.1 adds the helper instead of the field; with (c), it adds both.
