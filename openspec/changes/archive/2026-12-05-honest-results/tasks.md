Each numbered group is one SDK PR into `v2` and one go-c8y-cli PR into `v3` pinned to the SDK PR head (same merge and check routine as client-lifecycle/tasks.md). PR 3a starts after client-lifecycle PR 1b is merged (both touch client.go and httpcore); PR 3b starts after PR 3a.

## 3a. Pure dry run and rule R10 (SDK PR 3a, size M)

- [x] 3a.1 Drift test first: the go/ast rule (no `Ignore*` at the end of an exported method's return, no `op.Skipped(..., "not found")`) and `TestNoSwallowedStatus` (reflection, 404 and 409 servers), with every current violation listed under the reason `round 4: PR 3a` so the test passes; the stale-entry check applies
- [x] 3a.2 Pure dry run: remove the mock coupling from `ctxhelpers.WithDryRun`; add `Result.DryRun`; `dryRunResult` sets it; `op.Result.Documents` reads it; tests for both dry-run scenarios
- [x] 3a.3 Remove the 44 `.IgnoreNotFound()`, the 11 `.IgnoreConflict()` and the 19 `op.Skipped(..., "not found")` of service methods; a missing reference returns its lookup error; delete each entry of 3a.1 as it is fixed
- [x] 3a.4 `IgnoreNotFound` accepts a not-found lookup error; remove `WithNotFoundAsError`, `IsNotFoundAsError`, `WithConflictAsError`, `IsConflictAsError`, their contexthelpers, `httpcore.keepIgnorable`, `op.WithKeepNotFound`, `op.WithKeepConflict` and the `keepNotFound`/`keepConflict` fields
- [x] 3a.5 Composite methods: give the idempotent internal steps an explicit opt-in (DeployHosted, GetOrCreate, Upsert, dtm, repository); the table keeps only `permanent:` entries for them
- [x] 3a.6 Check examples/ and pkg/microservice for code that relied on `Skipped` or `Duplicate`; fix or add the opt-in
- [x] 3a.7 Offline tests for every scenario of the service-shape delta
- [x] 3a.8 Docs: docs/API_DESIGN.md "Dry Run Mode", the 404 section (729-747) and the switch list (614); README; CHANGELOG migration table (`Delete(...)` -> `Delete(...).IgnoreNotFound()`, `WithMockResponses(ctx, true)` for mocks)

## 3a (CLI). Drop the switches (CLI PR 3a, size S)

- [x] 3a.9 Delete `apiv2.WithMockResponses(ctx, false)` at pkg/c8ystream/runner.go:444
- [x] 3a.10 runner.go:665 and batch.go:79: keep `WithApprovalScope`, drop `WithConflictAsError(WithNotFoundAsError(...))` and the comment "The SDK would skip both"
- [x] 3a.11 List the CLI's SDK calls outside the runner and batch paths of the methods that swallowed a status (Delete*, Unassign*, Unsubscribe*, the 11 conflict methods); for each, check v2.59.0 and add `.IgnoreNotFound()` or `.IgnoreConflict()` only where v2.59.0 ignored the status; record the list in the PR description
- [x] 3a.12 Update the comment at pkg/cmd/microservices/delete_delete.go:89-91
- [x] 3a.13 Offline suites with no expectation changes

## 3b. Typed reads and writes, lists, iterators (SDK PR 3b, size M)

- [x] 3b.1 c8ygen type-map rule for typed enum getters; regenerate; review the diff (at least `Alarm.Severity`, `Alarm.Status`, `Operation.Status`); compile test
- [x] 3b.2 Typed fields in `operations.UpdateOptions` and `alarms.UpdateOptions` over `Body`; dry-run body tests; operations/example_test.go uses `types.OperationStatusSuccessful`
- [x] 3b.3 `Devices.List` and `ListAll` send `q=$filter=(has(c8y_IsDevice))` for an empty `Query`; tests with zero options, a user query and the `_id` cursor; add the live check of design.md D5 as a go-c8y live test (`TestLive_DevicesList_QueryCombinedWithFilters`; the test-live job of the PR runs it, nothing is run against a tenant by hand)
- [x] 3b.4 `MergeFragments` keeps nulls (top level and nested); `model.RemoveFragment`; tests
- [x] 3b.5 Remove `Result.IsRetryable()`; `op.NoMatch` keeps its meta; correct API_DESIGN.md (`IsSuccess`, `Meta`, the `StatusNoMatch` example)
- [x] 3b.6 `Iterator.Seq` stops at and records the first error (also `NewIterator`); `Iterator.Collect`; tests for both iterator scenarios
- [x] 3b.7 One sentence on list results in each service doc.go, pagination/doc.go and API_DESIGN.md; CHANGELOG

## 3b (CLI). Follow the types (CLI PR 3b, size S)

- [x] 3b.8 Build; convert with `string(...)` where a typed getter feeds a string (none found at 546df1ac; pkg/completion/deviceregistration.go:36 formats with `%s`)
- [x] 3b.9 Confirm in a test that `devices list` never passes an empty `Query` (`--orderBy` defaults to `name`); if `--orderBy ""` with no filter can produce one, compare with what v2.59.0 sent and keep that request
- [x] 3b.10 Offline suites with no expectation changes

## 3c. Close

- [x] 3c.1 Both PR pairs merged; the drift tables hold only `permanent:` entries; archive this change (the service-shape delta becomes part of the main spec)
