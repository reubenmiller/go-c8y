This change is third and last in round 9 (openspec/config.yaml). PR 9f can run in parallel with the other changes; PR 9g changes the log records of the realtime client and lands after 9c, so the two do not touch the same lines at once. It has two SDK PRs into `v2` (9f, 9g) and one go-c8y-cli PR into `v3` (9g CLI). 9f needs only a CLI check. The fake server work of 9f (bygroupid) comes in the same PR as the doc that describes it. Tasks marked (Q3) follow the answer in proposal.md. Task 9z, the fresh-eyes usability test, closes round 9.

## 9f. Types, pipeline, bygroupid and recipes (SDK PR 9f, size M)

- [x] 9f.1 (Q3) `measurements.CreateOptions.Values`, merged after `Fragments`, for `Create` and the items of `CreateMany`; godoc examples, README and examples/create-measurement use it (design.md D1)
- [x] 9f.2 `pipeline.Options.ReportUnread`; the doc of `OnSkipped` and `ForEach` (design.md D2)
- [x] 9f.3 Fake server: `groupMembers` returns the direct children; `TestInventoryQuery_ByGroupIDAndNot` changed and extended (design.md D3)
- [x] 9f.4 Docs: the scope of `bygroupid` in the childassets, childdevices and childadditions package docs; the partial outcome of `CreateMany`; the chunking recipe; the create-unless-open recipe for operations (design.md D3, D4)
- [x] 9f.5 Offline tests for each scenario of the public-surface (values), pipeline-execution, fake-server-fidelity and batch-outcomes deltas; the live test `TestLive_ByGroupIDScope` in test/c8y_api_test, run in the PR's test-live job
- [x] 9f.8 (BREAKING) Assign-style child reference calls (`Assign` of childassets, childdevices and childadditions, and `childrefs.Service.Assign`) take a typed child id (`ChildID string` in the options, or a `ManagedObject` reference with `ID()`) instead of an untyped Body `childID` (design.md D7). CHANGELOG migration row; BREAKING_CHANGE_CANDIDATES.md entry only if the CLI changes. Offline test: Assign with the typed id sends `{"managedObject":{"id":"<id>"}}`; an empty id fails before the request
- [x] 9f.9 A dry-run create returns a value that makes the dry run obvious, not a zero value without an id (design.md D8). Offline test: a dry-run `Create` of a managed object, an alarm and a measurement has `Result.DryRun` true and a value with the documented placeholder id, and no request is sent
- [x] 9f.10 A documented recipe for running `pkg/microservice` locally with the fake server or with a real tenant (design.md D9): environment variables, bootstrap versus service user, a runnable example in examples/. Offline test: the recipe's example runs against the fake server in CI and handles one request
- [x] 9f.6 `TestCompiledFunctionBudget does not rise; the PR body gives the numbers

## 9f (CLI). Check only

- [x] 9f.7 Pin go-c8y to the 9f head in a local CLI worktree, build c8y and the fake server, and run the offline suites (`task test-cli-offline`). The CLI does not use the changed APIs, and no test asserts the `bygroupid` subtree, so no CLI PR is expected; open a test-only PR if one breaks. No entry in BREAKING_CHANGE_CANDIDATES.md

## 9g. Log records (SDK PR 9g, size S-M, after 9c)

- [x] 9g.1 Constant messages with attributes (L1); durations as duration text through one internal helper (L2) (design.md D5)
- [x] 9g.2 A normal close logs at Debug in the realtime and Notification 2.0 clients (L3); a dry run without a handler logs at Debug (L4) (design.md D5)
- [x] 9g.3 Docs: docs/OBSERVABILITY.md (the records of the websocket clients, their levels and attributes; durations as text); the godoc of `WithDryRun`; CHANGELOG (every changed record)
- [x] 9g.4 Offline tests for each scenario of the client-lifecycle and public-surface (dry-run log) deltas, with a JSON handler and a text handler
- [x] 9g.5 `TestCompiledFunctionBudget` does not rise

## 9g (CLI). v2.59.0 log text (CLI PR 9g, size S)

- [x] 9g.6 Pin go-c8y to the 9g head; map `Retrying`, `Establishing connection` (`url`) and the notification2 `Subscribing` in pkg/cmdutil/wslog.go; keep "Channel has been closed" at Info for the notification2 handler (design.md D6)
- [x] 9g.7 Tests: a wslog_test.go case per new mapping; subscribe_parity.yaml and the notification2 offline tests pass unchanged; `c8y realtime subscribe --verbose` after a dropped websocket prints `Retrying in 1s`. No entry in BREAKING_CHANGE_CANDIDATES.md

## Close

- [x] 9g.8 All PRs above merged; archive this change, realtime-readiness and lookups-and-fast-failure (the other two were archived in their last PRs, 9c and 9e; this change is archived by the 9z PR)

## 9z. Fresh-eyes usability test (after every round 9 PR is merged)

- [x] 9z.1 Build c8y-fakeserver from the head of `v2` and run it with `--realtime-subscribe-delay 150ms` (the platform's answer time, from the live probe). Built from `5d1761fa` (head after 9g)
- [x] 9z.2 New agents that have not seen the SDK, the old apps or the round reports write 3 to 5 new apps from the docs alone (README, docs/, `go doc`), one per domain, in at least three of these five domains, which the old five did not cover: a device simulator or agent (realtime operations, status updates, a catch-up after a reconnect); a data export with typed series and a date range; a tenant migration (inventory, groups, users and roles from one tenant to another, with names that repeat); a Notification 2.0 microservice (subscription, health, state); a CLI-like admin tool (lookups by name, dry run, retries, logs). Each agent gets a short brief, not the design of round 9, builds with `-race` and runs its app against the fake
- [x] 9z.3 One reviewer re-runs the five old apps (fleet-health, firmware-rollout, alarm-escalation, measurement-etl, tenant-as-code) with their workarounds for round 9 items replaced by the intended API (the catch-up poll, the slice diff, the fragment copy, the uniqueness check, the dry-run handler that only silenced logs)
- [x] 9z.4 Same rubric as round 8 (correctness first, then docs, ergonomics, errors, discoverability); each finding with a severity and a check on origin/v2; target 9 or 10 for every app with no high or medium finding
- [x] 9z.5 Record the scores and findings in openspec prepare-v2-release task 4.4 (a table as for 8z), new items on docs/ROADMAP_AFTER_V2.md, and a round 10 design only if a high or medium finding remains

Result of 9z (2026-12-10; per-app notes and the full report in the scratchpad r9-apps folder, the table in prepare-v2-release task 4.4): four new apps in four domains (device-agent, series-export, n2-microservice, tenant-migrator; agent scores 8, 7, 7, 8, adjusted 8, 7, 7, 8) and the five old apps (9, 9, 9, 8, 8). The target is not met: one high finding (fake server series values) and nine medium findings are confirmed. They are on docs/ROADMAP_AFTER_V2.md under "Round 9 usability test (9z)", each marked before or after v2.0.0. The round 10 design is not part of the 9z PR: the maintainer decides its scope from that list.
