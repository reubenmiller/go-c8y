## Why

Round 5 (PR 5f, archived change `2026-12-07-followup-fixes`, design D5) measured with the live matrix `TestLive_InventoryQueryMatrix` that the platform ignores `type`, `fragmentType`, `owner`, `childDeviceId` and `ids` when `q` or `query` is sent, and applies `text` and `onlyRoots`. PR 5f fixed `agents.List`, `managedobjects.List` and `Count`, and `devices.List`. Checked on go-c8y origin/v2 at 3d9fdcc2 and go-c8y-cli origin/v3 at f5801d930, some cases remain, and they change what a call returns, so they land before v2.0.0 (docs/maintainers/V2_STABILIZATION_REVIEW.md §5, design changes to make before freezing v2):

1. **`devices.Find` sends filters that the platform drops.** `FindOptions` sends `Type`, `FragmentType` and `IDs` next to `query` as they are (devices/api.go:156-185); its godoc says so. A caller who sets `Query` and `Type` gets objects of every type.
2. **The group-like lists do the same.** `devicegroups.ListOptions`, `deviceprofiles.ListOptions` and `smartgroups.ListOptions` have `Type` and `FragmentType` next to `Query` (`query`) and send them unchanged. The round 5 grep looked at `q` only.
3. **Two managed-object filters are not measured.** `ChildAdditionID` (`childAdditionId`) and `ChildAssetID` (`childAssetId`) of `managedobjects.ListOptions` are not in the matrix and are sent next to a query as before (D5 implementation note). The matrix also has no control request without a query, so "ignored" cannot be told apart from a probe that never matches.
4. **The matrix runs twice in CI.** The `test-live` job runs `go test ./test/...` and then the matrix test again with `-v` only to print its log (.github/workflows/v2.yml:168-170). The second run creates and deletes another five managed objects in the shared tenant, waits for the index again and can fail on its own.
5. **A dry run uploads files.** `repoitem.UploadAndSetURL` sends the upload with `ResolutionContext`, which turns the dry run off. It runs in `configuration.Update` with a `File` (a permanent `dryRunExceptions` entry) and, found while writing this design, in `configuration.Create` and `firmwareitems.Create` when both `Body` and `File` are set. `TestDryRunSendsNothing` does not see the two creates, because it calls them with a nil `Body`, which takes the `CreateWithBinary` path, and that path does not upload in a dry run. Whether the upload should stay is question Q1.

Source: the round 6 request of 2026-12-07; an offline probe against a recording server (dry-run handler and request log) for item 5 and `devices.Find`; go-c8y-cli v2.59.0 and go-c8y v0.38.0 source for Q1.

### Corrections and findings

- The SDK does not handle a dry run with a file the same way everywhere. With a dry-run handler, `configuration.Create` with only `File` reports `POST /inventory/binaries` and `POST /inventory/managedObjects` and sends nothing. With `Body` and `File` it sends `POST /inventory/binaries` for real and reports only the create. `configuration.Update` with `File` sends the upload for real and reports `PUT /inventory/managedObjects/{id}` and `POST /inventory/managedObjects/{id}/childAdditions`.
- go-c8y-cli v3 already differs from v2.59.0 for `c8y configuration update --file f --dry`: v2.59.0 printed only the PUT (its `AddChildAddition` post action did nothing on a dry-run response), and v3 also prints the child-addition POST that the SDK reports. This is not in docs/proposals/BREAKING_CHANGE_CANDIDATES.md yet.
- go-c8y-cli v3 calls neither `Devices.Find` nor any group list with `Type` or `FragmentType`. `devicegroups list`, `deviceprofiles list` and `smartgroups list` pass only `Query`, and `inventory list`, `inventory count` and `binaries list` set `ChildAdditionID` and `ChildAssetID` without a query. No CLI request changes from items 1 to 3.

## What Changes

- Behavior fix (item 1): `devices.Find` with `Query` folds `Type` and `FragmentType` into the query with `inventoryfold.Fold` and fails before the request when `IDs` is set (`inventoryfold.Reject`, error naming `IDs` and `Query`). Without `Query` the request is unchanged.
- Behavior fix (item 2): `devicegroups.List`, `deviceprofiles.List` and `smartgroups.List` (and their `ListAll`) with `Query` fold `Type` and `FragmentType` into it. Without `Query` the request is unchanged.
- Measurement first, then a fix (item 3): the matrix gets `childAdditionId` and `childAssetId` rows, a control row without a query for every selective filter, and a candidate query-language form for each child filter. The PR first runs the extended matrix in its `test-live` job and then applies the D5 rules to the outcome: keep and document, fold, or a validation error. **BREAKING** for SDK callers only if the outcome is a validation error: `managedobjects.List` and `Count` then fail when `ChildAdditionID` or `ChildAssetID` is set with `Query` or `DeviceQuery`. It must land before v2.0.0.
- CI (item 4): the matrix writes its table to the GitHub step summary when `GITHUB_STEP_SUMMARY` is set, and the second run is removed from the workflow.
- Tests (item 5): `TestDryRunSendsNothing` also calls each `Create` with a non-nil `Body`, so the `Body` plus `File` paths of `configuration.Create` and `firmwareitems.Create` are probed. What it then expects depends on Q1.
- Q1 (item 5), depending on the answer: keep the real upload and list the two creates as permanent exceptions (a), or make the upload a dry run in all four upload-then-write paths (b or c).

## Capabilities

### New Capabilities
- (none)

### Modified Capabilities
- `service-shape`: the requirement "A list does not send filters the platform ignores with a query" covers `Find`, the `query` parameter and the group-like lists, measures every filter parameter with a control request, and decides the child filters by the matrix.
- `result-semantics`: only if Q1 is answered (b), (c) or (d). The requirement "Dry run is pure" then names the upload-then-write paths. The delta is written in PR 6b after the answer.

## Impact

- SDK: devices/api.go (`Find`), devicegroups, deviceprofiles and smartgroups api.go (`List`), inventory/managedobjects/api.go (`withQueryFilters`, godoc of `ChildAdditionID` and `ChildAssetID`), pkg/c8y/internal/inventoryfold (new filters only if the matrix shows a fold), test/c8y_api_test (matrix, offline fold tests), test/c8y_api_test/testcore (step summary helper), .github/workflows/v2.yml, pkg/c8y/api/service_shape_status_test.go (dry-run probe with a body), docs/API_DESIGN.md (inventory family), CHANGELOG. With Q1 (b) or (c): pkg/c8y/api/repository/internal/repoitem, configuration, firmwareitems, inventory/managedobjects/service.go (`CreateWithBinary` placeholder url).
- go-c8y-cli v3: pin bumps; the guard test `TestInventoryCommandsNeverCombineFiltersWithQuery` also covers `ChildAdditionID`, `ChildAssetID`, `devices.FindOptions` and the device group, device profile and smart group commands. CLI requests and output stay those of v2.59.0 for items 1 to 4. For item 5, see Q1; every option records a CLI difference in docs/proposals/BREAKING_CHANGE_CANDIDATES.md.

## Questions for the maintainer

Answered on 2026-12-07: **Q1 (b)**. PR 6b is part of round 6.

**Q1. Should a dry run upload the file of `configuration.Update`, and of `configuration.Create` and `firmwareitems.Create` with a `Body`?**

Today `repoitem.UploadAndSetURL` (pkg/c8y/api/repository/internal/repoitem/repoitem.go:205) calls `binaries.Create` with `ctxhelpers.ResolutionContext(ctx)`, which clears the dry run, the deferred execution and the request approver. In a dry run the binary is created in the tenant. Its url is written into the reported PUT or POST, and the binary is never linked, so it is orphaned. The godoc justifies this: "the url of the item must reference an uploaded binary for the rendered request to be meaningful". `TestDryRunSendsNothing` lists `configuration.Update` as permanent (pkg/c8y/api/service_shape_status_test.go:336). The spec "Dry run is pure" (result-semantics) has no exception. `managedobjects.CreateWithBinary`, which `configuration.Create` uses without a `Body`, already reports the upload and does not send it.

go-c8y-cli v2.59.0 did the same as the SDK does today. `configuration update` and `configuration create` built the body with `c8ybinary.WithBinaryUploadURL` (pkg/c8ybinary/c8ybinary.go:198 at v2.59.0). That helper called the go-c8y v0.38.0 `Inventory.CreateBinary` with `context.Background()`, and `CreateBinary` goes through `Client.Do`, which has no dry-run check (only `SendRequest` has one). So `--dry` uploaded the file for real, while building the body and before any confirmation. It then printed only the PUT or POST, with the real url. The link post action did nothing on a dry-run response. go-c8y-cli v3 has already moved away from this for extension commands: an extension `binaryUploadURL` parameter no longer uploads under `--dry` and shows the placeholder url `{host}/inventory/binaries/{id}` (CLI#805, listed under "Not restored because v2.59.0 was wrong").

- (a) Keep the real upload. Only tests change: `dryRunExceptions` gets `configuration.Create` and `firmwareitems.Create` as permanent entries with the same reason, and the probe reaches them with a `Body`. CLI: `configuration create|update --file --dry` keeps uploading, as v2.59.0 did. The child-addition POST that v3 prints for `configuration update --file --dry` (v2.59.0 did not) goes into BREAKING_CHANGE_CANDIDATES.md. Alternatively, one line in `repoitem.LinkBinary` skips the link in a dry run, which makes the CLI output equal to v2.59.0.
- (b) Recommended: report the upload, send nothing. In a dry run `UploadAndSetURL` uses the caller's context, so the upload goes to the dry-run handler as `POST /inventory/binaries` and is not sent. Outside a dry run nothing changes (the upload still skips the request approver, so the CLI asks once, as v2.59.0 did). The body gets the placeholder url `{host}/inventory/binaries/{id}` (the text of CLI#805). The link is not attempted, because there is no binary id. The result is `Skipped` with `DryRun` set. `CreateWithBinary` writes the same placeholder instead of an empty url. The `dryRunExceptions` entry is removed, and the four upload-then-write paths behave the same. CLI: `configuration create|update --file --dry` uploads nothing. It prints the upload request, then the POST or PUT with the placeholder url, and no link. v2.59.0 uploaded the file and printed one request with a real url. Recorded in BREAKING_CHANGE_CANDIDATES.md under "Not restored because v2.59.0 was wrong", next to CLI#805.
- (c) Skip the upload without reporting it. In a dry run `UploadAndSetURL` sends nothing and reports nothing, and the body gets the same placeholder. CLI: one request, with a placeholder instead of the real url. This is the closest to the v2.59.0 output and the same as CLI#805. The difference is recorded in the same place. The cost: the dry run hides a request that the real call sends, unlike `CreateWithBinary`.
- (d) Fail. A dry run with a `File` returns a validation error before any request. CLI: `--dry --file` exits 101 where v2.59.0 printed the request. Scripts that preview with `--dry` break. Not recommended.

Recommendation: (b). A dry run that leaves an orphaned binary in the tenant every time it runs is a v2 bug, not behavior to keep. The spec says a dry run sends nothing. The SDK already reports instead of sending in `CreateWithBinary`. The CLI has taken the same direction with CLI#805. (b) is preferred over (c) because a dry run should show every request that the real call would send.

PR 6b exists only for (b), (c) or (d). With (a), the test changes go into PR 6a (and the optional `LinkBinary` line, if wanted).
