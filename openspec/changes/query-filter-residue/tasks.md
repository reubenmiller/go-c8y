Round 6 is one SDK PR into `v2` (6a) with one go-c8y-cli PR into `v3` pinned to its head, plus a second pair (6b) only if Q1 is answered (b), (c) or (d). Same merge and check routine as round 5. 6b starts after 6a is merged.

## 6a. Query-filter residue (SDK PR 6a, size M)

- [x] 6a.1 First commit, the measurement only: extend `TestLive_InventoryQueryMatrix` as in design.md D3. Add objects D (a child addition of A) and E (a child asset of B), the `childAdditionId` and `childAssetId` rows with `q` and `query` (logged, not asserted), the control rows without a query (asserted), and the candidate folds for `childAdditions`, `childAssets` and `childDevices` (logged). Push, and let the PR's `test-live` job run it (no manual run against a tenant)
- [x] 6a.2 In the same first commit: `testcore.StepSummary` and the matrix table written to `GITHUB_STEP_SUMMARY` in a `t.Cleanup` (design.md D4); delete the step `Inventory query matrix log` from .github/workflows/v2.yml; unit test of `StepSummary` with and without the variable
- [x] 6a.3 Copy the step-summary table of the `test-live` job into the PR description and into a D3 Implementation note of design.md
- [x] 6a.4 Apply the D3 outcome rules to `ChildAdditionID` and `ChildAssetID` in `managedobjects.ListOptions.withQueryFilters` (keep and document, fold through a new `inventoryfold.Filters` field, or `inventoryfold.Reject`); the same for `ChildDeviceID` only if its candidate fold matched; turn every logged row into an assertion, including the folded or rejected form through `ManagedObjects.List`
- [x] 6a.5 `devices.Find`: fold `Type` and `FragmentType` into `Query`, reject `IDs` with `Query` (design.md D2); new godoc of `FindOptions` and `Find`
- [x] 6a.6 `devicegroups.List`, `deviceprofiles.List` and `smartgroups.List`: fold `Type` and `FragmentType` into `Query` (a `folded()` method per `ListOptions`; implemented as the shared `inventoryfold.FoldTypeAndFragmentType`, see the D2 implementation note); godoc of the three `ListOptions`
- [x] 6a.7 The go/ast guard of design.md D1 in `TestAPISurfaceRules` (an options type with a query field and a filter field needs an `inventoryfold` call in its package), with the permanent DTM entries and a negative fixture
- [x] 6a.8 (moved to 6b.3 with Q1 (b)) `TestDryRunSendsNothing` gives a non-nil `Body` (design.md D5). With Q1 (a): add `configuration.Create` and `firmwareitems.Create` to `dryRunExceptions` as permanent entries with the reason of `configuration.Update` (and, if the maintainer wants exact CLI parity, the one-line dry-run skip in `repoitem.LinkBinary` with an offline test). With Q1 (b), (c) or (d): this task moves to PR 6b (6b.3), because every exception entry must be `permanent:` (`TestExceptionTablesArePermanent`) and the two creates are fixed there
- [x] 6a.9 Offline tests for every scenario of the service-shape delta (inventory_query_fold_offline_test.go: `devices.Find` fold and `IDs`, the three group lists with and without `Query`, the child-filter outcome); `inventoryfold` unit tests for any new field
- [x] 6a.10 docs/API_DESIGN.md (inventory family: `Find`, the group lists, the child filters, the measured table); godoc of `ChildAdditionID` and `ChildAssetID`; the package comment of `inventoryfold` (which filters are measured and how each is handled); CHANGELOG (**BREAKING** only if 6a.4 adds a validation error)
- [x] 6a.11 `go test -race ./pkg/...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`, `openspec validate --all --strict` (-race on the touched packages locally, no concurrency change; the full `./pkg/...` and the offline suite in PR CI)

## 6a (CLI). Pin and guard (CLI PR 6a, size S)

- [x] 6a.12 Pin the SDK PR 6a head; extend `TestInventoryCommandsNeverCombineFiltersWithQuery` (pkg/cmd/inventory/query_filters_test.go): `ChildAdditionID` and `ChildAssetID` among the filter fields, `devicegroups`, `deviceprofiles` and `smartgroups` among the option packages (and their directories), `FindOptions` next to `ListOptions`, and a higher minimum literal count
- [x] 6a.13 Confirm again that the CLI calls `Devices.Find` nowhere, and that `devicegroups list`, `deviceprofiles list` and `smartgroups list` pass only `Query`; offline suites with no expectation changes
- [x] 6a.14 (does not apply with Q1 (b)) With Q1 (a): record in docs/proposals/BREAKING_CHANGE_CANDIDATES.md that `configuration update --file --dry` prints the child-addition POST that v2.59.0 did not print (unless 6a.8 added the `LinkBinary` skip), with an offline test that pins the printed requests

## 6b. Dry run without a real upload (SDK PR 6b, size S; only if Q1 is answered (b), (c) or (d))

- [ ] 6b.1 (depends on Q1) With (b): `repoitem.UploadAndSetURL` reports the upload in a dry run and writes the placeholder url; outside a dry run it is unchanged (design.md D6). With (c): no upload and no report in a dry run, same placeholder. With (d): `core.ErrDryRunUpload` from `configuration.Update`, `configuration.Create` and `firmwareitems.Create` in a dry run with a `File`
- [ ] 6b.2 (depends on Q1, (b) or (c)) `managedobjects.CreateWithBinary` writes the same placeholder instead of an empty url in a dry run
- [ ] 6b.3 The body probe of design.md D5 in `TestDryRunSendsNothing`; remove the `dryRunExceptions` entry of `configuration.Update`; offline tests with a dry-run handler for the three methods (requests reported, nothing sent, placeholder in the body, no link) and one for a real run (one upload, no approver call for it)
- [ ] 6b.4 The result-semantics delta in this change (MODIFIED "Dry run is pure", with a scenario for `configuration.Update` with a `File`); godoc of the three `File` fields and of `UploadAndSetURL`; docs/API_DESIGN.md (dry run); CHANGELOG

## 6b (CLI). Pin (CLI PR 6b, size S; only with PR 6b)

- [ ] 6b.5 Pin the SDK PR 6b head; offline test of `c8y configuration update --id 1 --file f --dry` and `c8y configuration create --name x --file f --dry` that pins the printed requests and checks that nothing is uploaded
- [ ] 6b.6 Record the difference in docs/proposals/BREAKING_CHANGE_CANDIDATES.md under "Not restored because v2.59.0 was wrong", next to CLI#805; offline suites with no other expectation changes

## 6z. Close

- [ ] 6z.1 All PR pairs merged; `dryRunExceptions` and the D1 guard table hold only `permanent:` entries; archive this change (the deltas become part of the main specs)
