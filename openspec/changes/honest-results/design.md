## Context

- Checked on origin/v2 at 1118ad76; go-c8y-cli origin/v3 at 546df1ac; v2.59.0 at its tag (go-c8y v1 v0.38.0, which returned every non-2xx response as an error and had no dry-run mocks in the SDK).
- `op.Result[T]` already has the opt-ins this change relies on: `IgnoreNotFound()`, `IgnoreConflict()` and `IgnoreStatusCodes(...)` (op/result.go:215-260). Today they are applied inside the services and switched off again by context flags (`keepNotFound`, `keepConflict`, set by `httpcore.keepIgnorable` from `WithNotFoundAsError` and `WithConflictAsError`).
- `applications.DeployHosted` calls `Update(...).IgnoreConflict()` on an internal step (deploy_hosted.go:158-160): activating a version that is already active is not an error of the deploy. Internal steps of a composite method stay free to opt in; the rule is about the result of the request the caller asked for.
- Lands after client-lifecycle: both touch pkg/c8y/api/client.go and pkg/c8y/internal/httpcore.

## Goals / Non-Goals

**Goals:**
- A result never says "success" for something that did not happen (dry run, a 404, a 409).
- The same rule for every method, checked by a test, with the opt-in at the call site.
- Read and write sides use the same enum types.
- No error is lost by an iterator.

**Non-Goals:**
- A collection type for `List` (user decision 3: keep `op.Result[T]` with `Data` as the page array; see docs/ROADMAP_AFTER_V2.md, "Dropped").
- `Operations.Wait`, pointer helpers, `ErrNotJSON`, `MaxPages`, `Iterator.First`: additive, after v2.0.0.
- Removing `StatusNoMatch` (it is produced by `microservices.FindFirst` and the dtm definition lookups); only its docs are corrected.

## Decisions

### D1 A pure dry run

- `ctxhelpers.WithDryRun` sets only the dry-run key. The "mock unless explicit" branch and `mockResponsesAutoKey` go away. `WithMockResponses(ctx, true)` stays the explicit way to get canned data, with or without dry run.
- `httpcore.dryRunResult` sets `Status = op.StatusSkipped`, zero `Data`, `Request`, `Meta["reason"] = "dry run"` and the new field `Result.DryRun = true`. `op.Result.Documents` tests `r.DryRun || r.IsDeferred()` instead of `r.Request != nil`.
- A dry run with mocks (`WithDryRun` and `WithMockResponses`) keeps the mock data and also sets `DryRun = true`, so a caller can tell.
- docs/API_DESIGN.md "Dry Run Mode" shows the result of a dry run and the two switches.

Alternative: *keep the coupling and document it.* Rejected: an `id := created.Data.ID()` that returns `12345` under dry run is a trap, and the only consumer turns it off.

### D2 Rule R10: a non-2xx response is an error

- Delete the `.IgnoreNotFound()` and `.IgnoreConflict()` at the end of service methods (44 and 11) and the 19 `op.Skipped(..., "not found")` branches. A reference that resolves to nothing returns the lookup error (a `core.LookupError` for which `api.IsNotFound(err)` is true, the test the services use today before they skip), as `Get` already does.
- `Result.IgnoreNotFound()` matches `HTTPStatus == 404` or `core.IsNotFound(r.Err)`, so `Delete(ctx, "name:gone", opt).IgnoreNotFound()` is `Skipped` too. `IgnoreConflict()` matches 409. Both keep `HTTPStatus` and `Request`, and set `Idempotent = true`, as today.
- Remove `api.WithNotFoundAsError`, `IsNotFoundAsError`, `WithConflictAsError`, `IsConflictAsError`, the contexthelpers behind them, `httpcore.keepIgnorable`, `op.WithKeepNotFound`, `op.WithKeepConflict` and the two `Result` fields. The rule R8 list of switches in API_DESIGN.md loses the two entries.
- Internal steps of composite methods (`DeployHosted`, `GetOrCreate`, `Upsert`, the dtm and repository helpers) keep or add an explicit `Ignore*` on the inner call when the step is idempotent by design. The drift test lists them as permanent exceptions with a reason.
- Drift test, in two parts:
  1. go/ast rule in `TestAPISurfaceRules`: in a non-test file under pkg/c8y/api, an exported method's `return` expression SHALL NOT end with `.IgnoreNotFound()`, `.IgnoreConflict()` or `.IgnoreStatusCodes(...)`, and no exported method calls `op.Skipped` with the reason `"not found"`. Exceptions need a `permanent:` reason (`applications.DeployHosted` internal step).
  2. `TestNoSwallowedStatus` (reflection, like `TestServiceShape`): every service method named `Delete*`, `Unassign*` or `Unsubscribe*` is called with `"1"` for each string parameter and zero options against an `httptest` server that answers 404 to everything; every `Create*`, `Assign*` and `Subscribe*` (except `SubscribeStream`) against one that answers 409. Each result must have `Err != nil` and the matching status code. Methods that cannot run with zero options are listed with a reason.

CLI parity: the CLI runner and batch path already run every call with both switches on (runner.go:665, batch.go:79), which is exactly R10. They drop the wrappers. For SDK calls the CLI makes outside those two paths (resolvers, session and login helpers, extension and microservice helpers), CLI PR 3a lists each call of a method that swallowed a status, checks what v2.59.0 did for the same command (go-c8y v1 returned the error), and adds `.IgnoreNotFound()` or `.IgnoreConflict()` only where v2.59.0 also ignored it. `microservices delete` keeps its own `ResolveID` (pkg/cmd/microservices/delete_delete.go:89-93), which now matches the SDK, and only its comment changes.

Alternatives considered:
- *Keep the per-method defaults and the context switches* (option 2 of decision 1). Rejected by the user: users have to learn per method whether 404 is an error, and the only consumer switches it off.
- *Keep `WithNotFoundAsError` as a no-op.* Rejected: no shims before v2.0.0.

### D3 Typed getters

The c8ygen type map gets a rule: a property whose OAS schema has an `enum` and whose name maps to a type in `types` (the same map that types the filters, for example `alarm.severity` -> `types.AlarmSeverity`) is generated as `func (m Alarm) Severity() types.AlarmSeverity { return types.AlarmSeverity(m.Get("severity").String()) }`. The regenerated diff is reviewed; at least `Alarm.Severity`, `Alarm.Status` and `Operation.Status` change. The enums are string types, so `fmt` and `string(x)` work unchanged.

### D4 Typed update fields

`operations.UpdateOptions{Body any; Status types.OperationStatus; FailureReason string; Fragments []model.Fragment}` and `alarms.UpdateOptions{Body any; Status types.AlarmStatus; Severity types.AlarmSeverity; Text string; Fragments []model.Fragment}`, applied over `Body` with `bodydoc` like the create options: with only `Body` set the request body is byte-identical to today. operations/example_test.go uses `Status: types.OperationStatusSuccessful`.

### D5 Devices.List never sends an empty `q`

`q` is the device query of the platform: it adds `fragmentType=c8y_IsDevice` (docs/c8y-oas.yml:24849-24856), and v2.59.0's `devices list` relied on it (every request had a non-empty `q`, at least `$orderby=name`). The OAS gives `q` a minimum length of 1, so an empty `q=` is undefined. `Devices.List` and `ListAll` send `Query` unchanged when it is set; when it is empty they send `model.NewInventoryQuery().HasFragment("c8y_IsDevice").Build()`, that is `q=$filter=(has(c8y_IsDevice))`. The `_id` keyset cursor (`model.WithIDCursor`) composes with it as with any query.

Open item for the maintainer: the manual live suite (test-live.yml, dispatched by hand) should confirm that `q` combined with `type`, `fragmentType` or `text` still applies those parameters. If the platform ignores them when `q` is set, `Devices.List` folds `Type` and `FragmentType` into `q` with the same builder. This change does not run anything against a tenant.

Alternative: *always AND `has(c8y_IsDevice)` into the query* (the assessment's proposal). Rejected: it changes the request of every CLI `devices list` call (`q=$filter=... $orderby=name` gets a second filter) without changing the result, because `q` already implies the device criterion.

### D6 Explicit nulls in fragments

`MergeFragments` uses a deep merge that copies a `null` value instead of deleting the key (objects merge recursively, everything else replaces). `model.RemoveFragment(key string) Fragment` returns `Frag(key, nil)` and documents that the platform removes the fragment. The CLI's `ParseVersionBody` (pkg/cmdutil/versionbody.go:45) passes template values through `model.Frag`, so a template with `"x": null` is sent with the null again, as v2.59.0 sent the template body unchanged.

### D7 One retry answer and accurate docs

`Result.IsRetryable()` is removed; `Retryable` (set from `api.IsTemporary`) is the answer. `op.NoMatch(meta...)` copies its meta. API_DESIGN.md: `IsSuccess` is true for `OK`, `Created`, `Updated`, `NoContent` and `Skipped`; `Meta` is `op.Meta`; the status switch example uses `api.IsNotFound(result.Err)` for a device `Get`.

### D8 Iterators: no silent error, Collect

- `Iterator.Seq()` stops at the first error and stores it, so `Err()` returns it after the loop; `NewIterator` iterators store theirs too. The godoc of `Seq` says to check `Err()`.
- `func (it *Iterator[T]) Collect() ([]T, error)` reads until the end or the first error and returns the items read before the error together with that error, so a caller can keep a partial walk.
- List results: the godoc of every `List` method (one shared sentence in each service's doc.go and in pagination/doc.go) and API_DESIGN.md say that `Data` of a list result is the page as a JSON array, that `Items()` and `Collect()` read it, and that `ListAll` reads all pages.

## Risks / Trade-offs

- [R10 changes what microservices and examples see on delete] -> grep examples/, pkg/microservice and the SDK's composite helpers for code that relied on `Skipped`; each gets an explicit opt-in or a test that shows the error is right.
- [A user relied on mock data in dry run] -> the CHANGELOG gives the one-line migration (`WithMockResponses(ctx, true)`).
- [The empty-`q` default changes the request of `Devices.List` with zero options] -> only that case changes; the CLI always passes a `Query`; the live check of D5 is listed.
- [Typed getters break code that assigns to a `string`] -> compile error with an obvious fix (`string(...)`); 0 CLI sites.
- [A deep merge that keeps nulls changes a body that relied on the drop] -> only bodies with explicit nulls change; a test pins both a nested and a top-level null.

## Test strategy

- Dry run: a dry-run `Create`, `Update`, `Delete` and `List` return `Skipped`, zero `Data`, `DryRun == true`, a `Request`, and the fake server records nothing; with `WithMockResponses(ctx, true)` the mock data comes back with `DryRun == true`.
- R10: the go/ast rule and `TestNoSwallowedStatus`; offline tests for `Events.Delete` of a missing id (error, then `Skipped` with `.IgnoreNotFound()`), `ManagedObjects.Delete(ctx, "name:gone", ...)` (lookup error, then `Skipped`), `Identity.Create` of an existing id (409, then `Duplicate` with `.IgnoreConflict()`), and `DeployHosted` with an already active version (no error, as today).
- Getters: a compile test (`var s types.AlarmSeverity = alarm.Severity()`) and the generated-code check in CI (`task generate` and `git diff --exit-code`).
- Update fields: dry-run body tests (only `Body`: byte-identical; typed fields over `Body`).
- Devices.List: dry-run query tests for zero options, a user query, and `ListAll` with the `_id` cursor.
- Fragments: `RemoveFragment("c8y_X")` gives `{"c8y_X":null}`; a nested null is kept.
- Iterators: a fake server that fails page 3; `Seq` yields pages 1 and 2 and `Err()` returns the page-3 error; `Collect` returns the items of pages 1 and 2 and the error; a `NewIterator` stream error is in `Err()`.
- All offline; `go test -race ./pkg/...` and `TEST_MODE=offline go test ./test/c8y_api_test/...`. CLI: the offline suites with no expectation changes.
