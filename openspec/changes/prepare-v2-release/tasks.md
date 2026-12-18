## 1. Documentation

- [x] 1.1 Rewrite `README.md` for v2 (install, quick start, minimum Go version 1.27, stability promise, links to design docs)
- [x] 1.2 Fix `/v2` import paths in `docs/V2.md` and `docs/DEFERRED_EXECUTION.md`
- [x] 1.3 Document the difference between `applications.List` filters and the `ListBy*` methods
- [x] 1.4 Document that `Tenant` on tenant-scoped options defaults to the client tenant and can be overridden with `api.WithTenant`

## 2. Exported surface

- [x] 2.1 List exported identifiers in `pkg/c8y/*.go` and `api/client_compat.go`; check go-c8y-cli usage for each
- [x] 2.2 Document used identifiers as supported; move unused ones to `internal`
- [x] 2.3 Review `go doc -all ./pkg/...` once more for anything exported by accident

## 3. CI

- [x] 3.1 Add a CI job that fails on v1 import paths in `README.md` and `docs/`
- [x] 3.2 Add a CI job that extracts and builds `package main` code blocks from docs
- [x] 3.3 Add a `gorelease` job comparing PRs to the latest v2 tag (non-blocking until `v2.0.0` exists, then blocking)

## 4. Release

- [x] 4.1 Confirm the must-land changes are merged, including adopt-generic-methods
- [x] 4.2 Vendor the core spec again; `c8ygen lint --strict` passes
- [x] 4.3 Group the CHANGELOG by area with migration tables for every breaking change
- [ ] 4.4 Tag `v2.0.0` (maintainer decision; archive this change after tagging)
  - The tag PR removes the section "Before v2.0.0" from README.md (docs-before-v2 task 10d.1).
  - Round 4 (client-lifecycle, realtime-streams, honest-results, shape-residue-and-docs) is merged; round 5 (compile-cost, followup-fixes) must merge first; order in openspec/config.yaml.
  - Round 7 (result-semantics, names-types-and-surface, operations-and-streams, docs-testing-and-auth) must merge first, in that order; rounds 5 and 6 are merged. The maintainer answers Q1 to Q4 of the round 7 proposals before the PRs start; with Q4 (c) the additive items of round 7 move to docs/ROADMAP_AFTER_V2.md. Order in openspec/config.yaml.
  - Round 8 (fake-server-fidelity, paging-and-composite-correctness, streams-and-microservice, names-types-and-docs) must merge first, in that order, from the usability test of 2026-12-09 (scores: agent average 7.2, adjusted 6.0). The maintainer answered Q1 to Q5 of the round 8 proposals on 2026-12-09 with "Yes, use defaults" (Q1 (b), Q2 (a), Q3 (a), Q4 (a), Q5 (a)). Task 8z re-runs the five apps and records the new scores here. Order in openspec/config.yaml.
  - Round 8 is merged and archived (2026-12-09). Task 8z re-ran the five apps of the usability test: each app was copied, pinned to `90dc0309` (head of `v2` after 8h), its workarounds for round 8 findings were replaced with the intended API, and it was run against the `c8y-fakeserver` binary of the same commit (one reviewer, same rubric; the per-app notes are RERUN.md next to each app in the scratchpad r8-8z-apps folder).

    | App | Round 8 agent | Round 8 adjusted | Re-run | What changed |
    |---|---|---|---|---|
    | fleet-health | 7 | 6 | 8 | Devices found without the hand-added marker; group alarm count matches; child list items documented as references |
    | firmware-rollout | 8 | 7 | 8 | Pipeline cancel contract and `OnSkipped`; realtime operations channel works against the binary |
    | alarm-escalation | 7 | 6 | 8 | `SubscribeNotifications` with `Subscription`, `OnStateChange` and `AddHealthCheck`: the stream code went from 138 lines to 82; Notification 2.0 runs end to end |
    | measurement-etl | 7 | 5 | 8 | Keyset export correct in both orders; typed `CreateManyOptions.Items`; throttled collections retried by the SDK |
    | tenant-as-code | 7 | 6 | 8 | Dry-run `GetOrCreate` with `ext:`; distinct user package names; `IgnoreConflict` on faked errors |
    | Average | 7.2 | 6.0 | 8.0 | |

    Only tenant-as-code had a compile break (the four package moves, 12 import lines). Nothing new blocked v2.0.0 as a bug at the time. New, all additive or docs, on docs/ROADMAP_AFTER_V2.md: a ready signal for a realtime subscription (operations created before it is active reach no stream), the `State` values of Notification 2.0 re-exported from `api/notification2`, the scope of `bygroupid` in the child list recipe, `OnSkipped` and items never read, and the partial outcome of a measurement collection. Still open from round 8 by decision: typed identity bodies, `Upsert`, typed series reads, `CreateManyStream`, strict name lookups, a realtime state callback.
  - Round 9 (from 8/10 to 10/10, goal set 2026-12-10) must merge first: realtime-readiness, lookups-and-fast-failure and types-docs-and-logs, order in openspec/config.yaml. The maintainer answers Q1 to Q5 of the round 9 proposals before the PRs start. It takes the round 8 items above that keep the apps at 8 (the ready signal and state callback, strict lookups, measurement values, unread items, bygroupid, the logs) and reopens the round 7 decision on refused connections (Q4). typed-identity-bodies and measurement-create-stream are designed and wait until after v2.0.0. Task 9z (in types-docs-and-logs) runs a fresh-eyes usability test: 3 to 5 new apps by new agents from the docs alone, and a re-run of the five apps above, with the same rubric. Record its table here as for 8z; v2.0.0 waits for a score of 9 or 10 for every app and no high or medium finding.
  - Round 9 is merged and archived (2026-12-10). Task 9z ran the fresh-eyes test against `5d1761fa` (head of `v2` after 9g) and the `c8y-fakeserver` binary of the same commit (`--realtime-subscribe-delay 150ms` for realtime). Four new agents built four new apps from the docs alone; one reviewer checked every high and medium finding and a sample of the low ones against origin/v2 and the fake server, and adjusted the scores for agent errors. The five old apps were re-pinned, their round 9 workarounds replaced by the intended API, and run again (same rubric; notes in RERUN.md next to each app, and REPORT.md, in the scratchpad r9-apps folder).

    | App | Kind | Agent (new) / 8z (old) | Adjusted (new) / 9z (old) | What decides the score |
    |---|---|---|---|---|
    | device-agent | new | 8 | 8 | Subscribe, list, stream and re-list after a reconnect work as documented; install line, the example does not re-list, `Attempts` 0 on `GetOrCreate` |
    | series-export | new | 7 | 7 | Paging and dry run correct; the fake returns no series values, `AggregationInterval` godoc wrong, raw values untyped |
    | n2-microservice | new | 7 | 7 | `SubscribeNotifications` and health work; message fields and the scope of a group subscription undocumented; fake token lifetime and deleted subscription |
    | tenant-migrator | new | 8 | 8 | Strict lookups and dry run correct; identity get-or-create and typed views (after v2.0.0 by decision), `DeviceGroups.ListAll` unscoped, stale README dry-run sentence |
    | fleet-health | old | 8 | 9 | `bygroupid` recipe replaced the child hydration; duplicate group name fails; refused connection 0.5 s (was 17 to 26 s) |
    | firmware-rollout | old | 8 | 9 | Catch-up poll and unread-item diff replaced by the subscribe recipe and `ReportUnread`; no operation left PENDING |
    | alarm-escalation | old | 8 | 9 | Realtime state callback and resync; one `State` import; duration text; a repeated N2 rejection still loses the status |
    | measurement-etl | old | 8 | 8 | `CreateOptions.Values`; typed series reads and fake series values deferred |
    | tenant-as-code | old | 8 | 8 | Strict lookups; typed identity bodies deferred; the dry-run placeholder id needed a fix |
    | Average | | 7.5 (new) | 7.5 (new), 8.6 (old) | |

    The target is not met: no new app reached 9, and one high and nine medium findings are confirmed (the list is on docs/ROADMAP_AFTER_V2.md under "Round 9 usability test (9z)"). Compile breaks in the old apps: only `AssignOptions.ChildID` (three apps, one or two lines). Before v2.0.0: the device group list scope, the first-connect rejection text of Notification 2.0, and doc fixes (pre-tag install note, the README dry-run sentence, `AggregationInterval`, Notification 2.0 message fields and group scope, the device-agent example, `Attempts`, `RetryOptions.Count`, the dry-run id of `GetOrCreate`). After v2.0.0 without an API change, but needed for 9 or 10 in every app: fake server series values and Notification 2.0 fidelity. Deferred by decision (round 8 Q5, round 9 Q5), and needed for 9 or 10 in tenant-migrator, tenant-as-code, series-export and measurement-etl: typed identity bodies with get-or-create, and typed series reads. A round 10 design for the before-v2.0.0 items is the maintainer's next decision.
  - Round 10 (close the 9z findings, designed 2026-12-11) must merge first: fake-series-and-hooks, scoped-lists-and-connect-errors and docs-before-v2, order in openspec/config.yaml. The maintainer answers Q1 to Q5 of the round 10 proposals before the PRs start; Q3 needs a Notification 2.0 role for the CI user (or the answer (c)). It takes every 9z item that is not deferred by decision: fake series values and Notification 2.0 fidelity, scoped typed inventory lists (all four typed services, live probe), the first-connect rejection text, `Attempts`, `Agents.GetOrCreate` with `ext:`, the subscription source type, and the doc fixes. Typed identity bodies (C9) and typed series reads (C10) stay after v2.0.0 by decision. The PR that tags v2.0.0 removes the README section "Before v2.0.0" (docs-before-v2 task 10d.1). Task 10z (in docs-before-v2) runs a fresh-eyes usability test: four new apps by new agents in new domains and a re-run of the nine earlier apps. Record its table here as for 9z; v2.0.0 waits for a score of 9 or 10 for every app and no confirmed high or medium finding, with findings that need C9 or C10 counted as Q5 of docs-before-v2 says.
  - Round 10 is merged and archived (2026-12-18). Task 10z ran the fresh-eyes test against `e67e5327` (head of `v2` after 10e) and the `c8y-fakeserver` binary of the same commit (`--realtime-subscribe-delay 150ms`). Four new agents built four new apps in new domains from the docs alone; one reviewer ran them again, checked every high and medium finding and a sample of the low ones against origin/v2 and the fake server (one program per finding), and adjusted the scores for agent errors. The nine earlier apps could not be re-run (their sources were deleted on 2026-12-16), so each confirmed 9z finding was re-checked with a program against the fake server and each app re-scored from its 9z score (docs-before-v2 design.md, Implementation note (10z)). Q5 (a): two scores, with every finding and without the findings that need C9 or C10.

    | App | Kind | Agent (new) / 9z (earlier) | Adjusted (new) | All findings | Without C9/C10 | What decides the score |
    |---|---|---|---|---|---|---|
    | repo-sync | new | 7.5 | 7 | 7 | 7 | Mirror, resume and binaries work; firmware versions include patches and `Versions.GetOrCreate` finds a patch as the version (high) |
    | alarm-ticket-bridge | new | 8.5 | 9 | 9 | 9 | All 12 scenario checks under `-race`; README pointers, reconnect logs, fixed retry floor |
    | ops-dashboard | new | 7 | 7.5 | 7.5 | 7.5 | Paging, series, realtime correct; the fake ignores `withSourceChildren` and `createdFrom`; `GetValuesForSeriesByName` ignores the fragment |
    | bulk-onboarding | new | 7 | 8 | 8 | 8 | `GetOrCreate` with `ext:`, `IgnoreConflict`, `Register` work; the fake ignores the group path of a bulk registration |
    | device-agent | earlier | 8 | | 9 | 9 | Install, example re-list, `Attempts`, rejected-subscription recipe fixed |
    | series-export | earlier | 7 | | 8 | 9 | Fake series values and `AggregationInterval` fixed; typed series reads (C10) open |
    | n2-microservice | earlier | 7 | | 9 | 9 | Group subscriptions, message fields, token lifetime, own writes fixed |
    | tenant-migrator | earlier | 8 | | 8 | 9 | Scoped lists, dry-run docs, agents `ext:` fixed; typed identity bodies (C9) open |
    | fleet-health | earlier | 9 | | 9 | 9 | `RetryOptions.Count` doc fixed |
    | firmware-rollout | earlier | 9 | | 9 | 9 | Nothing open |
    | alarm-escalation | earlier | 9 | | 9 | 9 | First-connect rejection names the status |
    | measurement-etl | earlier | 8 | | 8 | 9 | Fake series values fixed; C10 open |
    | tenant-as-code | earlier | 8 | | 8 | 9 | Dry-run id documented; C9 open |

    The target is not met: on the second score repo-sync (7), ops-dashboard (7.5) and bulk-onboarding (8) are below 9, and one high and four medium findings outside C9 and C10 are confirmed. Every 9z item that round 10 took is fixed, and all nine earlier apps reach 9 on the second score. Before v2.0.0: firmware and software versions must leave out patches in lists and version lookups (high; go-c8y-cli v2.59.0 excluded them), the series name rule of `GetValuesForSeriesByName` must be documented, and small doc fixes (the README import table, a pointer to `microservice.SubscribeNotifications`, two sentences that contradict the live check about deleted subscriptions, `source.name` in an alarm UPDATE, `Upsert` with a `File`, `HasNextPage`). After v2.0.0 without an API change, but needed for 9 in ops-dashboard and bulk-onboarding: the fake's `withSourceChildren`, created and lastUpdated filters, bulk registration group path and `source.name`. The list, with before and after marks, is on docs/ROADMAP_AFTER_V2.md under "Round 10 usability test (10z)". A round 11 for the before items is the maintainer's next decision.
  - Round 11 (the before items of 10z, designed 2026-12-18 as `versions-without-patches-and-docs`) must merge first: PR 11a (firmware and software versions leave out patches, with a go-c8y-cli PR that keeps the v2.59.0 requests), PR 11b (docs), then task 11z (re-run the 10z re-check programs and the N1 scenario, re-score, close). The maintainer answers Q1 to Q4 of its proposal before the PRs start. The fake server gaps N3, N4, N5 and N10, N13 and N14 stay after v2.0.0 by decision (2026-12-18).
  - Round 11 is merged and archived (2026-12-18): 11a (PR #338) and its go-c8y-cli PR (#927), 11b (PR #339), and task 11z. Task 11z re-ran the 10z programs against `434989da` (head of `v2` after 11a and 11b) and the `c8y-fakeserver` binary of the same commit (`--realtime-subscribe-delay 150ms`), with a new program for N1 (the probe tree of PR #336: lists, lookups, `Update`, `Delete`, `GetOrCreate` and `Upsert` by the number of a patch, the patch service, the software patch, the Q3 binary rules; 22 of 22 checks pass) and 18 more doc checks (44 of 44 pass). repo-sync and ops-dashboard ran again without their workarounds for N1, N2 and the doc items, bulk-onboarding ran again, and alarm-ticket-bridge passed its 12 checks with the documented tenant lookup and `source.name` rule; all under `-race`. One reviewer, the rubric of 8z to 10z. Q4 (a): the second score leaves out C9, C10, N3, N4, N5, N10, N13 and N14.

    | App | Kind | 10z all | 10z without C9/C10 | 11z all | 11z second score | What decides the score |
    |---|---|---|---|---|---|---|
    | repo-sync | round 10 | 7 | 7 | 9 | 9 | Patches left out of the version lists and lookups; a version and a patch of one number now sync. N14 open (the app parses the binary id itself) |
    | alarm-ticket-bridge | round 10 | 9 | 9 | 9 | 9 | `SubscribeNotifications`, the tenant of a single-tenant service, the deleted subscription and `source.name` of an alarm UPDATE documented. N10, N13, N14 open |
    | ops-dashboard | round 10 | 7.5 | 7.5 | 8 | 9 | Series of two fragments told apart by the documented index rule, `hasNext` right on the last page, the group tree recipe for alarms and operations. N3 and N4 (fake, medium) open |
    | bulk-onboarding | round 10 | 8 | 8 | 8 | 9 | Import table fixed. N5 (fake, medium) and N14 open |
    | device-agent | earlier | 9 | 9 | 9 | 9 | No change |
    | series-export | earlier | 8 | 9 | 8 | 9 | C10 open |
    | n2-microservice | earlier | 9 | 9 | 9 | 9 | The stale deleted-subscription sentences (R3, = N8) fixed |
    | tenant-migrator | earlier | 8 | 9 | 8 | 9 | C9 open |
    | fleet-health | earlier | 9 | 9 | 9 | 9 | No change |
    | firmware-rollout | earlier | 9 | 9 | 9 | 9 | No change |
    | alarm-escalation | earlier | 9 | 9 | 9 | 9 | No change |
    | measurement-etl | earlier | 8 | 9 | 8 | 9 | C10 open |
    | tenant-as-code | earlier | 8 | 9 | 8 | 9 | C9 open |

    The target is met: every app scores 9 on the second score, and no confirmed high or medium finding is open outside the deferred set (C9, C10, N3, N4, N5, N10, N13, N14). No app reaches 10. On the first score the six apps with a deferred medium item stay at 8. New and low: a failed `Upsert` update leaves the newly uploaded binary (R11-1, code reading, after v2.0.0). No finding must land before v2.0.0. What is left is this task: the tag PR removes the README section "Before v2.0.0", and go-c8y-cli v3 pins the tag. The open items are on docs/ROADMAP_AFTER_V2.md under "Round 11 re-check (11z)".
