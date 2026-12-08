## Why

These items change what a call returns, so after v2.0.0 they would need a new major version. Checked on origin/v2 at 1118ad76:

1. **Dry run returns made-up success.** `WithDryRun(ctx, true)` also turns on mock responses "for backward compatibility" (pkg/c8y/internal/contexthelpers/dryrun.go:28-43). A dry-run `ManagedObjects.Create` returns `Err == nil`, `Status == Created`, `HTTPStatus == 201` and a "Mock Device" with id `12345`. docs/API_DESIGN.md:245-262 does not mention it. The CLI switches it off again (pkg/c8ystream/runner.go:443-444). `op.Result.Documents` has to guess dry run from `r.Request != nil` (pkg/c8y/op/documents.go:31).
2. **Whether a 404 or 409 is an error depends on the method.** 44 service methods in 38 files end with `.IgnoreNotFound()` (Delete, Unassign, Unsubscribe, ...), 11 end with `.IgnoreConflict()` (identity Create, microservices and applications Subscribe, trusted certificate and certificate authority Create, Notification 2.0 subscription Create, user group AssignUser, both AssignRole, AssignInventoryRole, child Assign), and 19 more places in 16 files turn a reference that resolves to nothing (or a 404 they check themselves) into `op.Skipped(..., "not found")` (for example inventory/managedobjects/service.go:418, microservices/api.go:360, dataprep/rules.go:158). The SDK's only consumer turns all of it off on every call: `WithConflictAsError(WithNotFoundAsError(...))` at pkg/c8ystream/runner.go:665 and batch.go:79, with the comment "The SDK would skip both". The resolver skip ignores even that switch (CLI pkg/cmd/microservices/delete_delete.go:91).
3. **Typed getters return `string`.** `Alarm.Severity()`, `Alarm.Status()` (pkg/c8y/jsonmodels/zz_generated_alarm.go:35,38) and `Operation.Status()` (zz_generated_operation.go:32), while the filters and `CreateOptions` take `types.AlarmSeverity`, `types.AlarmStatus` and `types.OperationStatus`. `op.Status() == types.OperationStatusFailed` does not compile.
4. **Update of operations and alarms is body-only.** `operations.UpdateOptions{Body any}` (pkg/c8y/api/operations/options.go:6-13) and `alarms.UpdateOptions{Body any}` (alarms/api.go:391-395), while their `CreateOptions` have typed fields. The SDK's own example sends `"status": "SUCCESSFUL"` as a literal (operations/example_test.go:32).
5. **`Devices.List` with zero-value options sends `q=`** (devices/api.go:71-72, `url:"q"` without `omitempty`). The platform adds `fragmentType=c8y_IsDevice` for a `q` query (docs/c8y-oas.yml:24849-24856), but the OAS gives `q` a minimum length of 1, so what an empty `q` returns is not specified.
6. **A null fragment cannot be sent.** `model.MergeFragments` uses an RFC 7386 merge patch (pkg/c8y/api/model/fragment.go:62), which deletes a key whose value is null. Cumulocity removes a fragment when it gets `"c8y_X": null`.
7. **`Result` has two retry answers and drifted docs.** The field `Retryable` follows `api.IsTemporary`, the method `IsRetryable()` (op/result.go:297-299) checks only the status, so a connection refused is `Retryable == true` and `IsRetryable() == false`. `op.NoMatch` ignores its `meta` argument (op/result.go:173). docs/API_DESIGN.md:126 says `IsSuccess()` is false for `StatusNoContent`; the code says true (op/result.go:288). API_DESIGN.md:131-146 shows `StatusNoMatch` for a device `Get`, which never happens.
8. **Iterator errors can vanish.** `pagination.Iterator.Seq()` skips every error and goes on (pagination/iterator.go:59-71), so a failed page looks like a short list, and an iterator from `NewIterator` (bulk streams) never sets `Err()`. There is no `Iterator.Collect`.
9. **A list result looks like an item.** `List` returns `op.Result[jsonmodels.ManagedObject]` whose `Data` is the JSON array of the page, so `res.Data.ID()` compiles and returns `""`. User decision 3 (2026-12-05): keep the type, document it, point to `Items()`, `Collect()` and `ListAll`, and add `Iterator.Collect()`.

Source: the assessment of 2026-12-04 (dimension results-errors, grade B; see docs/maintainers/assessment.md), docs/maintainers/V2_STABILIZATION_REVIEW.md §5 (the error contract must be fixed before v2.0.0), user decisions 1 and 3 of 2026-12-05.

Corrections to the assessment: it named only two 409 defaults (microservices Subscribe and trusted certificate Create); there are 11, plus one internal step in `applications.DeployHosted` that ignores a conflict on purpose. It also treated `Devices.List` as returning any managed object; the `q` parameter already restricts a non-empty query to devices, so only the empty `q` is open (item 5).

## What Changes

- **BREAKING** (behaviour) `api.WithDryRun(ctx, true)` is a pure dry run: no request is sent, `Status == op.StatusSkipped`, `Data` is the zero value, `Request` holds the request, and the new field `Result.DryRun` is true. Mock data needs `api.WithMockResponses(ctx, true)`. `op.Result.Documents` reads `DryRun`.
- **BREAKING** (behaviour) Rule R10: a non-2xx response is always an error, and a reference that resolves to nothing in a Delete-style method is a not-found error. Callers who want idempotent calls write `client.Events.Delete(ctx, id, opt).IgnoreNotFound()` or `.IgnoreConflict()`, which also accept a not-found lookup error. The 44 `IgnoreNotFound`, 11 `IgnoreConflict` and 19 "not found" skips in service methods are removed.
- **BREAKING** `api.WithNotFoundAsError`, `api.IsNotFoundAsError`, `api.WithConflictAsError`, `api.IsConflictAsError`, `op.WithKeepNotFound` and `op.WithKeepConflict` are removed, with the `keepNotFound` and `keepConflict` fields of `op.Result`.
- New drift test: no service method swallows a status on its own (go/ast rule plus a reflection test that calls every Delete, Unassign and Unsubscribe method against a 404 server and every Create, Assign and Subscribe method against a 409 server).
- **BREAKING** Generated getters return the typed enum when the OAS enum has a `types` counterpart: `Alarm.Severity() types.AlarmSeverity`, `Alarm.Status() types.AlarmStatus`, `Operation.Status() types.OperationStatus` (and any other the c8ygen type map finds).
- Typed update fields, applied over `Body` as in `CreateOptions`: `operations.UpdateOptions{Status, FailureReason, Fragments}` and `alarms.UpdateOptions{Status, Severity, Text, Fragments}`.
- Behaviour fix: `Devices.List` and `ListAll` never send an empty `q`. With an empty `Query` they send `q=$filter=(has(c8y_IsDevice))`; a non-empty `Query` is sent as today.
- Behaviour fix: `model.MergeFragments` keeps explicit nulls; new `model.RemoveFragment(key)`.
- **BREAKING** `Result.IsRetryable()` is removed (`Retryable` is the one answer). `op.NoMatch` keeps its `meta`. docs/API_DESIGN.md is corrected (`IsSuccess`, `Meta`, the `StatusNoMatch` example).
- Behaviour fix: `Iterator.Seq()` stops at the first error and records it for `Err()`, also for iterators from `NewIterator`. New `Iterator.Collect() ([]T, error)`.
- Docs: the godoc of every `List` and docs/API_DESIGN.md say that the `Data` of a list result is the page as a JSON array, and point to `Items()`, `Collect()` and `ListAll`.

## Breaking list

| Old | New |
|---|---|
| `WithDryRun` alone returns mock data with `Created`/201 | `Skipped`, zero `Data`, `DryRun == true`; mocks only with `WithMockResponses(ctx, true)` |
| Delete/Unassign/Unsubscribe of a missing resource: `Err == nil`, `Skipped` | `Err` is not found; `.IgnoreNotFound()` gives `Skipped` |
| Create/Assign/Subscribe of an existing resource (11 methods): `Err == nil`, `Duplicate` | `Err` is the 409; `.IgnoreConflict()` gives `Duplicate` |
| `api.WithNotFoundAsError`, `IsNotFoundAsError`, `WithConflictAsError`, `IsConflictAsError` | removed (the rule is always on) |
| `op.WithKeepNotFound`, `op.WithKeepConflict` | removed |
| `Alarm.Severity() string`, `Alarm.Status() string`, `Operation.Status() string` | typed enums (convert with `string(...)`) |
| `Result.IsRetryable()` | `Result.Retryable` |
| `Iterator.Seq()` skips errors | stops at the first error, `Err()` has it |
| `Devices.List(ctx, devices.ListOptions{})` sends `q=` | sends `q=$filter=(has(c8y_IsDevice))` |
| a null fragment is dropped from the body | it is sent as `null` |

Additive: `Result.DryRun`, typed `UpdateOptions` fields of operations and alarms, `model.RemoveFragment`, `Iterator.Collect`.

## Capabilities

### New Capabilities
- `result-semantics`: what a result says: pure dry run, typed getters, typed update fields, the device list query, explicit null fragments, one retry answer, iterator errors and `Collect`, and the documented shape of a list result.

### Modified Capabilities
- `service-shape`: adds rule R10 (a non-2xx response is an error; idempotent behaviour is an explicit opt-in at the call site) and its drift test.

## Impact

- SDK: pkg/c8y/internal/contexthelpers (dryrun.go, notfound.go, conflict.go), pkg/c8y/internal/httpcore (keepIgnorable, dryRunResult), pkg/c8y/op (result.go, result_funcs.go, documents.go), about 50 service files (the removed `Ignore*` calls and resolver skips), pkg/c8y/api/context_options.go, tools/c8ygen type map and the regenerated jsonmodels, operations and alarms options, devices/api.go, model/fragment.go, pagination/iterator.go, docs/API_DESIGN.md (Result, Dry Run, the 404 section at 729-747, context switches at 614), README.
- go-c8y-cli v3, about 10 to 20 lines:
  - PR 3a: drop `WithMockResponses(ctx, false)` at pkg/c8ystream/runner.go:444 (redundant); drop the `WithConflictAsError(WithNotFoundAsError(...))` wrapping at runner.go:665 and batch.go:79 (keep `WithApprovalScope`); update the comment at pkg/cmd/microservices/delete_delete.go:89-91; check the SDK calls outside the runner and the batch path and give each the v2.59.0 behaviour (see design.md D2).
  - PR 3b: no compile break found for the typed getters (the one `.Status()` use, pkg/completion/deviceregistration.go:36, is a device request and formats with `%s`); the devices list command always passes a non-empty `Query` (`--orderBy` defaults to `name`), so its request does not change; the three update commands keep sending `Body`.
- CLI output, exit codes and requests stay those of v2.59.0. Two v3 differences from v2.59.0 close: a `--template` with a top-level `null` is sent with the null again (MergeFragments), and an SDK call outside the runner no longer hides a 404 that v2.59.0 reported.
