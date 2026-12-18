This change is round 11 (openspec/config.yaml). It has two SDK PRs into `v2` (11a, 11b; they can run in parallel), one go-c8y-cli PR into `v3` pinned to the 11a head (11a CLI), and the closing re-check 11z with a CLI pin PR. The platform facts come from the live probe of go-c8y PR #336 (closed unmerged; run 50333381792), so no live check comes first. Tasks marked (Q1) to (Q4) follow the answers in proposal.md. The compile budget does not change: `TestCompiledFunctionBudget` must not rise in any PR.

## 11a. Versions without patches (SDK PR 11a, size S)

- [ ] 11a.1 `firmwareversions.listB` and `softwareversions.listB` add `not(has(c8y_Patch))` right after the type term (design.md D1); the resolvers get it through `List`
- [ ] 11a.2 Unit tests with `httptest` (as softwareversions/api_test.go) for the exact `query` of every row of the table in design.md D1: list without and with `Version`, with `Query`, the software list without `SoftwareID`, the `ByVersion` lookup with the page size of both lookup modes, and the unchanged firmware patch query
- [ ] 11a.3 One seed helper in test/c8y_api_test that builds the probe tree on the fake server (design.md D3), the software patch through `Annotations` with `c8y_Patch`
- [ ] 11a.4 Offline tests for the scenarios of "Repository versions leave out patches": the firmware list and `ListAll` with page size 1; the version filter; `Get`, `Update` and `Delete` by the number of a patch (the patch stays); `ByVersionAndName`; `GetOrCreate` twice and `Upsert` by the number of a patch; the strict lookup of a version and a patch with one number; the software lists and lookup with a software patch
- [ ] 11a.5 (Q2) Offline tests for the scenarios of "The patch service returns only patches" (no code change with Q2 (a); with Q2 (b) the `softwarepatches` package of design.md D6 and its tests; with Q2 (c) the `firmwarepatches` query change)
- [ ] 11a.6 Offline tests for the two scenarios of "Repository patches and binaries are stored as on the platform"; fix the fake only where a fact is not met, and add the facts with the run 50333381792 to docs/maintainers/FAKESERVER_COVERAGE.md
- [ ] 11a.7 (Q3) With Q3 (a): the three `Upsert` updaters delete the old binary for any `File` (`!opt.File.IsZero() || opt.URL != ""`), with an offline test that runs `Upsert` with a `File.Reader` twice and finds one binary; with Q3 (c) also `DeleteOptions.DeleteBinary` and its test; with Q3 (b) nothing here (the godoc is in 11b)
- [ ] 11a.8 Godoc: the package docs of `firmwareversions` and `softwareversions`, `ListOptions`, `List`, `ListAll`, `ByVersion`, `ByVersionAndName` and `GetOrCreate` say that patches are left out, that `Query` is added to the filter, and where patches are read; the `softwareversions` doc says that the platform accepts a software version with `c8y_Patch` which no SDK call creates
- [ ] 11a.9 `TestLive_RepositoryVersionsWithoutPatches` in test/c8y_api_test (from the probe of PR #336, with its binary cleanup); it runs in the test-live job of the PR; the PR body quotes its result
- [ ] 11a.10 CHANGELOG section with the **Breaking (behavior)** row and the migration table of design.md D2 (and the row of design.md D7 with Q3 (a)); `TestCompiledFunctionBudget` does not rise, the PR body gives the numbers

## 11a CLI. Keep v2.59.0 (go-c8y-cli PR into `v3`, size S-M)

- [ ] 11a.11 Pin go-c8y to the 11a head. Capture with a build of tag v2.59.0 and a local capture server (no tenant) the requests of `firmware versions list`, `firmware patches list` and `software versions list` without flags and with `--version` (`--dependency`), `--url`, `--query`, `--queryTemplate`, `--orderBy`, `--includeAll` and `--totalPages 2`, and `software versions list` without `--software`; keep them in the PR body
- [ ] 11a.12 pkg/cmd/firmware/versions/list_list.go, pkg/cmd/firmware/patches/list_list.go and pkg/cmd/software/versions/list_list.go build the v2.59.0 query (design.md D4), apply `--orderBy`, and call `client.ManagedObjects.ListAll` with the get options and the paging rule of the other typed lists
- [ ] 11a.13 A Go test compares the `--dry` request of each captured case with the v2.59.0 string; the auto tests of tests/auto/firmwareversions, firmwarepatches and softwareversions match the full `query`; request_parity.yaml gets the three first requests
- [ ] 11a.14 Offline test against the fake server with the probe tree: `firmware versions get|delete --firmware <F> --id 1.0.1` give the exit code and text of v2.59.0 against the same fake (captured in the PR), `--id 1.0.0` returns the version, `firmware patches get --id 1.0.1` returns the patch, `software versions get --id 1.0.1` with a software patch gives the v2.59.0 answer, and the three lists hold no item of the other kind
- [ ] 11a.15 docs/proposals/BREAKING_CHANGE_CANDIDATES.md: rewrite line 355 (lookups and lists restored; the lookup request keeps the differences of topic 6); a difference of `--includeAll` or `--totalPages` that the paging rule cannot avoid goes next to line 349. The PR body says which v2.59.0 requests, outputs and exit codes changed (none expected) and that the default list order is newest first again

## 11b. Docs before v2.0.0 (SDK PR 11b, size S-M)

- [ ] 11b.1 (Q1) N2: the godoc of `GetValuesForSeriesByName` and the `ListSeries` sentence (design.md D5); with Q1 (b) also the `fragment.series` match and its test
- [ ] 11b.2 N6: README import table rows for `api/core`, `api/authentication` and `pkg/microservice`
- [ ] 11b.3 N7: README realtime section and the api/notification2 package doc point to `microservice.SubscribeNotifications` and say how a single-tenant service gets its tenant
- [ ] 11b.4 N8: README.md:335 and the `SubscribeNotifications` godoc follow L1 fact 3
- [ ] 11b.5 N9: `Message.Payload`, `StreamData.Data` and the api/notification2 package doc say that an alarm UPDATE has no `source.name`
- [ ] 11b.6 (Q3) N11 and Q3: the `Upsert` godoc of the three services and the `Delete` godoc of the five services (design.md D5, D7)
- [ ] 11b.7 N12: the binaries `Download` example, `Meta.HasNextPage`, `SetOnStateChange`, and the docs/GROUP_TREES.md section on alarms and operations, linked from the alarms and operations package docs
- [ ] 11b.8 Offline tests, one per scenario of the public-surface delta, in pkg/c8y/api/docs_before_v2_test.go (go/doc and Markdown reads) and test/c8y_api_test (the two series fragments, the single-tenant service user, the `Upsert` with the same file, the full last page, the recipe extracted from docs/GROUP_TREES.md and run against the fake server, as the round 10 recipe test does)
- [ ] 11b.9 The doc gate of round 8, the code-block job and `TestAPISurfaceRules` pass; no exported API changes; the PR body lists each statement with its source (design.md D5); CHANGELOG section "Docs before v2.0.0 (round 11)"
- [ ] 11b.10 go-c8y-cli check: 11b changes no code that the CLI calls (comments, Markdown, tests); the 11z pin covers it

## 11z. Re-check and close

- [ ] 11z.1 Copy the 10z re-check programs and apps of the session scratch directory (`r10-apps`, read only) to a new directory; point the copy at the head of `v2` after 11a and 11b (a `replace` in the copy only, never committed); build `c8y-fakeserver` of the same commit with `--realtime-subscribe-delay 150ms`
- [ ] 11z.2 Add the N1 program (the probe tree on the fake, the lists, the lookups, `GetOrCreate` and `Delete` by the number of a patch, the patch service) and run every program; record each result
- [ ] 11z.3 Run repo-sync, ops-dashboard and bulk-onboarding again with their workarounds for N1, N2 and the doc items replaced by the intended API; check alarm-ticket-bridge for N7, N8 and N9
- [ ] 11z.4 (Q4) Re-score repo-sync, ops-dashboard, bulk-onboarding and every other app whose findings changed, with the rubric of 8z to 10z and both scores of round 10 Q5 (with Q4 (a) the second score also leaves out N3, N4, N5, N10, N13 and N14); record the table in prepare-v2-release task 4.4 and the open items on docs/ROADMAP_AFTER_V2.md
- [ ] 11z.5 go-c8y-cli PR into `v3`: pin go-c8y to the head after 11z, build, run the offline suites (check only)
- [ ] 11z.6 Archive this change (openspec archive), update openspec/config.yaml (round 11 done) and docs/ROADMAP_AFTER_V2.md (the round 11 items checked), in the 11z PR; stop every process and remove every directory the round started
