## Context

- Checked on go-c8y origin/v2 at 3d9fdcc2 and go-c8y-cli origin/v3 at f5801d930 (which pins 3d9fdcc2). Nothing was run against a tenant. The dry-run and `devices.Find` behavior below comes from an offline probe that used a recording server and a dry-run handler.
- Round 5 left the fold helper `pkg/c8y/internal/inventoryfold` (`Filters`, `Fold`, `Reject`), `managedobjects.ListOptions.withQueryFilters`, the live matrix `TestLive_InventoryQueryMatrix` (test/c8y_api_test/inventory_query_matrix_live_test.go) and the offline tests in inventory_query_fold_offline_test.go. This change reuses all of them; it adds no new concept.
- D5 of the archived `followup-fixes` change gives the outcome rules: applied means keep and document; ignored but expressible in the query language means fold; ignored and not expressible means a validation error that names both fields, with no request.

## Goals / Non-Goals

**Goals:**
- No inventory-family method sends a filter next to a query when the platform ignores it there.
- Every filter parameter of GET /inventory/managedObjects is measured. Each one has a control request, so the job fails when the platform changes.
- The matrix runs once in CI and its table can be read without searching a raw log.
- A decision on the real upload in a dry run (Q1).

**Non-Goals:**
- The DTM services (`dtm.AssetService`, `SubAssetService`, `AssetDeviceService`, `DefinitionService`). They call another API (/service/dtm) with its own query and filters, which the inventory matrix does not measure.
- Shaping and paging parameters (`withParents`, `withChildren`, `withChildrenCount`, `skipChildrenNames`, `withGroups`, `withLatestValues`, `withTotalElements`, `withTotalPages`, `currentPage`, `pageSize`). They change what each returned object or page contains, not which objects match, so they are not filters and stay out of the matrix. They are sent as they are.
- Changing the paging strategy. `ResolveListStrategy` keeps seeing the filters as they were set, so a list with filters keeps using offset paging and no paging request changes.

## Decisions

### D1 Every inventory-family method that can send a query

The grep covered every options type with a field tagged `url:"q"` or `url:"query"`, every request to `/inventory/managedObjects`, and every options type with a `Query` field. It found these methods:

| Method | Query parameter | Filters next to the query today | Handling in PR 6a |
|---|---|---|---|
| `devices.List`, `ListAll` | `q`, always sent | `Type` and `FragmentType` folded, `Text` kept, `IDs` rejected (5f) | none |
| `devices.Find` | `query` | `Type`, `FragmentType` and `IDs` sent as they are | fold `Type` and `FragmentType`; reject `IDs` (D2) |
| `agents.List`, `ListAll` | `q` | `Type` and `FragmentType` folded (5f) | none |
| `managedobjects.List`, `ListAll`, `Count` | `query` and `q` | `Type`, `FragmentType` and `Owner` folded; `IDs` and `ChildDeviceID` rejected; `Text` and `OnlyRoots` kept (5f); `ChildAdditionID` and `ChildAssetID` sent as they are | `ChildAdditionID` and `ChildAssetID` per the matrix (D3) |
| `devicegroups.List`, `ListAll` | `query` | `Type` and `FragmentType` sent as they are | fold (D2) |
| `deviceprofiles.List`, `ListAll` | `query` | `Type` and `FragmentType` sent as they are | fold (D2) |
| `smartgroups.List`, `ListAll` | `query` | `Type` and `FragmentType` sent as they are | fold (D2) |
| `childdevices`, `childassets`, `childadditions` `List`, `ListAll` (`child.ListOptions`) | `query` | none (only `WithParents`, `WithChildren`, `WithChildrenCount`) | none |
| repository lists: `configuration`, `firmwareitems`, `firmwareversions`, `firmwarepatches`, `softwareitems`, `softwareversions` | `query`, built by the SDK | none: every typed field is `url:"-"` and is built into the query | none |
| `smartresttemplates.List` | `query`, built by the SDK | none | none |
| `microservices.GetStatus` | none | `type` only | none |
| `binaries.List` | none (no query field) | filters only | none |
| resolvers (`name:`, `query:`) of the services above | `query` or `q`, built by the SDK | none | none |
| `Client.Request` | whatever the caller sends | whatever the caller sends | none: a raw request is sent as given (the matrix itself relies on this) |

`TestAPISurfaceRules` gets a guard for this table. For every exported options type of a public package that has a field tagged `url:"q"` or `url:"query"` and a field tagged with a filter name (`type`, `fragmentType`, `text`, `owner`, `onlyRoots`, `childAdditionId`, `childAssetId`, `childDeviceId`, `ids`), a function or method of the same package whose receiver or a parameter has that type must refer to package `inventoryfold` (go/ast). This holds today for `devices.ListOptions` (`listB`, `rejectIDs`), `agents.ListOptions` (`folded`) and `managedobjects.ListOptions` (`withQueryFilters`), and after PR 6a for `FindOptions` and the three group-like `ListOptions`. The exception table has reasons; its only entries are permanent ones for the DTM options types (another API with its own query). A new options type that combines a query with a filter then fails the test, instead of slipping through as `devices.Find` and the group lists did.

### D2 Fold and reject in `Find` and the group-like lists

- `devices.Find`: when `Query` is set, `Type` and `FragmentType` are folded with `inventoryfold.Fold(opt.Query, inventoryfold.Filters{Type, FragmentType})` and cleared, and `IDs` makes the call fail before any request with `inventoryfold.Reject("Query", inventoryfold.Unsupported{Field: "IDs", Set: len(opt.IDs) > 0})`, through `op.Failed(err, false)`, the same shape as `devices.List`. The godoc of `FindOptions` changes from "Find sends the options as they are" to the rule. Without `Query` nothing changes. The matrix measured `type`, `fragmentType` and `ids` with `query`, the parameter `Find` sends (all ignored), so this needs no new measurement.
- `devicegroups`, `deviceprofiles` and `smartgroups` `List`: when `Query` is set, `Type` and `FragmentType` are folded the same way (a `folded()` method on each `ListOptions`, like `agents.ListOptions.folded`). `ListAll` calls `List`, so it is covered. The `withChildren` pin of `devicegroups.listB` is unchanged.
- When `Query` is empty the filters are sent as separate parameters, as today. Without a query the platform applies them.

#### Implementation note (PR 6a): one shared fold instead of `folded()` methods

The group-like `ListOptions` have no `folded()` method. The fold is one helper, `inventoryfold.FoldTypeAndFragmentType(query, typ, fragment)`, which returns the query and the two filters to send; `devicegroups`, `deviceprofiles` and `smartgroups` `List`, `devices.Find` (in `findB`) and `agents.List` (whose `folded()` method it replaces) call it in one line. Four copies of the same method failed the SonarCloud duplication gate of the PR (5.3% new duplication). The requests are the ones this section describes.

### D3 The child filters: measure first, then apply D5

The matrix is extended in the first commit of PR 6a. The `test-live` job of the PR runs it, and the outcome decides the second commit. Nothing is run against a tenant by hand.

- New test objects, so the existing rows keep their meaning: D, a plain managed object (not a device, name `<prefix>_d`) created as a child addition of A; E, a plain managed object (name `<prefix>_e`) assigned as a child asset of B. D and E have no `c8y_IsDevice`, so the base query (`has(c8y_IsDevice) and name eq '<prefix>*'`) still returns A, B and C. A and B keep no parents, so the `onlyRoots` row is unaffected.
- New rows, each with `q` and with `query`: `childAdditionId=<D>` (applied gives `{A}`) and `childAssetId=<E>` (applied gives `{B}`).
- A control row without any query parameter for every selective filter: `type`, `fragmentType`, `owner`, `childDeviceId`, `childAdditionId`, `childAssetId` and `ids` (expected `{A}`, `{A}`, `{}`, `{A}`, `{A}`, `{B}`, `{A,B}`; the labels filter the tenant-wide result). `text` already has its own poll without a query. `onlyRoots` has no control row, because without a query it returns every root of the tenant. A failing control row fails the job: the probe is wrong, and no outcome is read from that run.
- A candidate fold for each child filter, logged in the first commit and not asserted: the JSON path of the reference, for example `childAdditions.references.managedObject.id eq '<D>'`, `childAssets.references.managedObject.id eq '<E>'`, and the same form for `childDevices` and `<C>`. The query language documents no condition for "has child X" (`bygroupid(X)` selects the children of X, which is the other direction), so the candidate counts only if it returns exactly the applied subset with `q` and with `query`.

Outcome rules per possible result. The same rules apply to `childAdditionId` and to `childAssetId`, each on its own:

| Observed (with `q` / with `query`) | Handling in `managedobjects.List` and `Count` | Matrix after the second commit |
|---|---|---|
| applied / applied | keep sending it; godoc of the field: "the platform applies it together with a query" | assert the applied subset |
| ignored / ignored, candidate fold matches with both | fold: a new field in `inventoryfold.Filters`, folded by `withQueryFilters` like `Owner` | assert ignored, and assert the folded form through `ManagedObjects.List` |
| ignored / ignored, no candidate matches | **BREAKING** validation error: `withQueryFilters` passes it to `inventoryfold.Reject`, and the error names the field and `Query`, `DeviceQuery` or both | assert ignored, and assert the error and `res.Request == nil` through the SDK |
| applied with one, ignored with the other | validation error only when the ignoring parameter is set: `Query` (`query`) or `DeviceQuery` (`q`) | assert both cells |
| an error status (4xx) when combined | keep sending it: the platform fails loudly and nothing is dropped silently; godoc says so | assert the status |
| control row fails | no SDK change in this PR; fix the probe and run again | no outcome is read from that run |

If the candidate for `childDevices` matches with both parameters, `ChildDeviceID` changes from a validation error (5f) to a fold. That relaxes a rejection, so it is not breaking. Otherwise it stays rejected.

#### Implementation note (PR 6a): the observed matrix

Observed by the `test-live` job of PR 6a (go-c8y#289, run 47817998350). Every control request returned the expected set, so no outcome was discarded. "applied" and "ignored" are the verdicts of the step summary: ignored means all of A, B and C came back.

| Parameter | Control (no query) | With `q` | With `query` |
|---|---|---|---|
| type | {A} | ignored | ignored |
| fragmentType | {A} | ignored | ignored |
| text | - | {A} applied | {A} applied |
| owner | {} | ignored | ignored |
| onlyRoots | - | {A,B} applied | {A,B} applied |
| childDeviceId | {A} | ignored | ignored |
| childAdditionId | {A} | ignored | ignored |
| childAssetId | {B} | ignored | ignored |
| ids | {A,B} | ignored | ignored |

Candidate folds (`childAdditions.references.managedObject.id eq '<D>'`, the same for `childAssets` with E and `childDevices` with C): `{}` with `q` and with `query` for all three, so none matches. Outcome per the D3 table, third row: `ChildAdditionID` and `ChildAssetID` are rejected next to `Query` or `DeviceQuery` (**BREAKING** for SDK callers only), `ChildDeviceID` stays rejected, and the matrix asserts both the ignored outcome and that the candidates match nothing (a match later fails the job and says the filter can be folded).

Two details of the implementation that the design did not spell out:

- The first run of the step summary printed an empty `cat` of `GITHUB_STEP_SUMMARY` in a separate step, because each step has its own summary file. The `Run live tests` step now prints the file itself after `go test` (the run page renders it, but the REST API does not return it, so the table was not readable by a script otherwise).
- The summary verdict compares with what the filter selects when applied, not with the expected cell, so an ignored filter reads "ignored" and an applied one "applied".
- The control rows are polled with `require.Eventually` (up to 60 s), because the inventory index is asynchronous; a control row that never returns the expected set fails the job.

### D4 The matrix table goes to the step summary, and the matrix runs once

Decision: the matrix test writes a Markdown table to the file named by `GITHUB_STEP_SUMMARY` when that variable is set. The second run (`Inventory query matrix log` in .github/workflows/v2.yml) is deleted.

- A helper in test/c8y_api_test/testcore, `StepSummary(t testing.TB, markdown string)`, appends to the file (`O_APPEND|O_CREATE`) and does nothing when the variable is empty. A write error is a `t.Log`, not a failure.
- The matrix collects one row per probe (parameter, control, with `q`, with `query`, expected, verdict) and the candidate folds. It writes the table in a `t.Cleanup`, so a run whose assertions fail still writes the rows it has. `assert`, not `require`, is used in the matrix loop, so every row runs. The `t.Logf` lines stay, because `go test` prints the log of a failing test without `-v`.
- The heading says the tenant host is not shown. The table holds only labels (A to E) and parameter names, no ids and no names, so nothing about the tenant reaches the public run page.

Why this option and not the alternative (exclude the test from the main run with `-skip '^TestLive_InventoryQueryMatrix$'` and run it alone with `-run ... -v`):
- Both run the matrix once. The alternative still needs two `go test` invocations and a regular expression kept in two places, and a later rename silently runs the test zero times or twice.
- The summary is a rendered table on the run page, which can be copied into the PR description as it is (task 5f.1 of round 5 asked for that). The alternative still needs a `grep` over a raw log in a collapsed step.
- The summary also works locally: without the variable nothing is written, and `-v` shows the log as before.

### D5 The dry-run probe calls `Create` with a body

`statusProbeArgs` gives an options struct with a `Body any` field a non-nil `Body` (`map[string]any{}`) in `TestDryRunSendsNothing`, in addition to the one-byte upload reader it already sets. Without this, the probe takes the `CreateWithBinary` path of `configuration.Create` and never reaches `repoitem.CreateFromBody`. With it, `configuration.Create` and `firmwareitems.Create` show the real upload. With Q1 (a) they become permanent `dryRunExceptions` entries with the reason of `configuration.Update`, in PR 6a. With Q1 (b), (c) or (d) the body probe lands in PR 6b together with the fix, and the `configuration.Update` entry goes: `TestExceptionTablesArePermanent` accepts only `permanent:` reasons, so the two creates cannot wait in the table as temporary entries. Only `TestDryRunSendsNothing` gets the body: the 404, 409 and 500 probes keep their arguments, so their results do not move.

### D6 Q1: the real upload in a dry run

The options and the CLI impact of each are in proposal.md (Q1). Recommended (b). With (b) the code is:

- `repoitem.UploadAndSetURL(ctx, ...)` first checks `ctxhelpers.IsDryRun(ctx)`. In a dry run it calls `bins.Create` with the caller's context, so the upload is reported to the dry-run handler and not sent, writes the placeholder `{host}/inventory/binaries/{id}` (an unexported const in repoitem) with `SetURL`, and returns an empty binary id. `LinkBinary` already returns early on an empty id. Outside a dry run it keeps `ResolutionContext` as today. That context also removes the request approver, so a CLI with confirmation still asks once, for the write, and not for the upload, as v2.59.0 did. (The upload then happens before that prompt, and a declined prompt leaves the binary, as in v2.59.0. This change does not alter that.)
- `configuration.Update` and `repoitem.CreateFromBody` need no other change. The executor already runs under the dry-run context, so the PUT or POST is reported after the upload.
- `managedobjects.CreateWithBinary` writes the same placeholder when `SetURLField` is set and the upload was a dry run (today it writes `""`).
- The godoc of `configuration.UpdateOptions.File`, `CreateOptions.File`, `firmwareitems.CreateOptions.File` and the comment of `UploadAndSetURL` describe the dry run. The `dryRunExceptions` entry goes. The result-semantics delta (MODIFIED "Dry run is pure", with a scenario for `configuration.Update` with a `File`) is added in PR 6b.

With (c): the same, but in a dry run `UploadAndSetURL` does not call `bins.Create` at all. With (d): `configuration.Update`, `configuration.Create` and `firmwareitems.Create` return `op.Failed(err, false)` in a dry run when a `File` is set, with a new sentinel `core.ErrDryRunUpload`.

#### Implementation note (PR 6b)

Q1 was answered (b), implemented as D6 says. Two details the design left open: the placeholder is an exported-in-`internal` const, `contexthelpers.DryRunBinaryURL`, because `repoitem` imports `managedobjects` (for `LinkBinary`) and so `managedobjects` cannot read an unexported const of `repoitem`; both write the same text. And `UploadAndSetURL` in a dry run still returns the error of a failed upload report (a request that cannot be built), like the real path. The body probe of D5 is `statusProbeArgsBody(ctx, m, true)`, used by `TestDryRunSendsNothing` only; it gives an options struct a `Body` of `map[string]any{}` when the field is an interface.

Review fix: `CreateWithBinary` also returns an empty binary id in a dry run, like `UploadAndSetURL`. With mock responses the reported upload returned a mock binary with an id, so the dry run reported a child-addition request, against "SHALL NOT attempt to link the binary". `TestDryRunUpload_ReportsTheUploadAndSendsNothing` runs every method with and without mock responses.

## Risks / Trade-offs

- [A validation error for a child filter breaks an SDK caller who combined it with a query] -> the platform already ignored the filter, so the caller got a wrong result; the error names the field to drop. The CLI never combines them (guard test). Recorded in the CHANGELOG.
- [The candidate fold matches by accident] -> it is adopted only if it returns exactly the applied subset with both parameters, and the second commit asserts the folded form through the SDK, so a later platform change fails the job.
- [New test objects (child addition, child asset) change other rows] -> D and E are not devices and are outside the base query; A and B keep no parents. The control rows show it in the same run.
- [The step summary is not written when the job is cancelled] -> the `t.Logf` lines and the uploaded `live-tests.log` remain; a cancelled run gives no outcome anyway.
- [Q1 (b) changes `--dry` output for `configuration create|update --file`] -> the request that is not sent is shown, and the url is a placeholder; recorded as a CLI difference like CLI#805.

## Test strategy

- Offline (fake server, dry run): `TestDevicesFind_FoldsFiltersIntoQuery` (`Query` with `Type` and `FragmentType` gives one `query` that contains both conditions and no `type` or `fragmentType` parameter; without `Query` the parameters are sent as before), `TestDevicesFind_RejectsIDs` (error naming `IDs` and `Query`, `Status == op.StatusFailed`, no request), `TestGroupLists_FoldTypeAndFragmentTypeIntoQuery` (devicegroups, deviceprofiles, smartgroups, with and without `Query`), the child-filter test that matches the D3 outcome (fold, reject or keep), all in test/c8y_api_test/inventory_query_fold_offline_test.go.
- The go/ast guard of D1 in `TestAPISurfaceRules`, with a negative fixture: an options type with a `Query` field tagged `url:"query"` and a `Type` field tagged `url:"type"`, where no function of its package refers to `inventoryfold`.
- `inventoryfold` unit tests for any new `Filters` field.
- `testcore.StepSummary`: a unit test with `t.Setenv("GITHUB_STEP_SUMMARY", tmpfile)` (the file gets the table) and without the variable (nothing is written).
- `TestDryRunSendsNothing` with the body probe (D5).
- Live: the extended matrix in the `test-live` job of PR 6a; nothing by hand.
- `go test -race ./pkg/...` and `TEST_MODE=offline go test ./test/c8y_api_test/...`. CLI: offline suites with no expectation changes; the extended guard test.
