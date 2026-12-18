This change is third and last in round 10 (openspec/config.yaml). It has two SDK PRs into `v2` (10d docs, 10e after the live check), a probe PR for the live check L1 (closed unmerged), one go-c8y-cli PR that pins go-c8y after 10e, and the closing usability test 10z. 10d merges after 10b (its godoc describes the scoped lists). L1 depends on Q3; 10e depends on L1. Tasks marked (Q3), (Q4) or (Q5) follow the answers in the proposals (Q4 is in scoped-lists-and-connect-errors).

## 10d. Docs, examples and recipes (SDK PR 10d, size M)

- [x] 10d.1 README "Before v2.0.0" install section (design.md D1); prepare-v2-release task 4.4 gets the sub-item "remove the section in the tag PR"
- [x] 10d.2 README dry-run sentence; `RetryOptions.Count`; the godoc of the 12 `GetOrCreate` methods that set `Meta["found"]`, `lookup.Family`, and a check of the other four; `Identity.Create` and `IgnoreConflict` (design.md D2). Source: the offline probe of round 10 on 105cd531
- [x] 10d.3 `ListSeriesOptions` godoc and the `ListSeries` answer shape; the flag help of examples/measurement-series (default `1h`, already valid) names the units (design.md D3). Source: the live probe of PR #324 and docs/c8y-oas.yml lines 16549-16596 and 25384-25411, cited in the PR body
- [x] 10d.4 Notification 2.0 field docs of `StreamData` and `Message`, `TypeFilter` and the own-writes note in the api/notification2 package doc (design.md D4, first part). Source: the parser (notification2.go:635-672) and the OAS lines 32300-32400
- [x] 10d.5 examples/device-agent re-lists on `StateConnected` after `StateReconnecting`; OBSERVABILITY.md: the rejected-subscription step, the Ctrl-C pattern, `Failed to send JSON message` in the list of records (design.md D5)
- [x] 10d.6 Absolute links for the ten examples with their own go.mod and the sentence about the module download; the notification2-microservice README and its configurable listen address (design.md D6)
- [x] 10d.7 Subgroup, device and group tree recipe in the childassets and devicegroups docs (design.md D7). Source: the live probe of PR #324 (the platform does not add `c8y_IsDeviceGroup` to a `c8y_DeviceSubgroup`)
- [x] 10d.8 `InitConfiguration` logs a missing application.properties at Debug, an unreadable one at Warn (design.md D8)
- [x] 10d.9 Offline tests, one per scenario of the public-surface and microservice-tenant-lifecycle deltas: doc tests for the README, the godoc (go/doc), OBSERVABILITY.md and the example READMEs; the dry-run `ListAll` test; the series example and the recipe against the fake server; the device-agent drop test with the control endpoint of 10a (Q2 (a); with another answer, `fakeserver.Realtime.DropConnections` in an in-process test); the own-writes test of the notification2-microservice example; the two configuration tests
- [x] 10d.10 The doc gate of round 8 and the code-block job of prepare-v2-release task 3.2 pass; `TestCompiledFunctionBudget` unchanged; CHANGELOG row for the log level

## L1. Live check of Notification 2.0 (probe PR, closed unmerged)

- [x] L1.1 (Q3) The maintainer grants the role (Q3 (a)) or approves the temporary user (Q3 (b)). With Q3 (c), L1 is left out and 10e follows the OAS
- [x] L1.2 (Q3) A `TestLive_` probe in test/c8y_api_test for the five facts of design.md D9; it creates its group tree, devices, subscriptions and tokens with a run-unique prefix and deletes them at the end, also on failure
- [x] L1.3 (Q3) Open the probe PR against `v2`; the test-live job of the PR runs it; record the results (with the run URL) in the PR body of 10e and in docs/maintainers/FAKESERVER_COVERAGE.md; close the probe PR unmerged

## 10e. After the live check (SDK PR 10e, size S)

- [x] 10e.1 (Q3) The fake follows L1 for a deleted subscription, the token of a deleted subscription and an expired token; FAKESERVER_COVERAGE.md cites the run (design.md D10); offline tests for the two scenarios of the fake-server-fidelity delta
- [x] 10e.2 (Q3) The api/notification2 package doc and OBSERVABILITY.md: "Subscribe to a group" with the per-API result and a recipe; what a deleted subscription does to a stream; the `Description` format in the field docs (design.md D4). Each statement cites L1 (or, with Q3 (c), the OAS and "not checked live")
- [x] 10e.3 (Q3, Q4) `notification2.DescriptionSource` and its re-export, if L1 confirms the format; offline tests for the two scenarios of the realtime-streams delta. Else the roadmap entry
- [x] 10e.4 `TestCompiledFunctionBudget` does not rise; the PR body gives the numbers

## CLI pin

- [x] 10e.5 go-c8y-cli PR (check only; go-c8y-cli PR #925, pinned to `e67e5327`): pin go-c8y to the head of `v2` after 10e, build `c8y-fakeserver` from the same commit, run the offline suites and the manual tests that need no tenant; no request, output, log text or exit code changes from v2.59.0

## 10z. Fresh-eyes usability test

- [x] 10z.1 Four new agents (no access to earlier apps, reports or rounds) build four new apps from the docs alone against the head of `v2` after 10e and `c8y-fakeserver` of the same commit (`--realtime-subscribe-delay 150ms`; the control endpoint for drops): a firmware and software repository sync, an alarm-to-ticket bridge on Notification 2.0, an operations dashboard backend with typed series options, and a bulk device onboarding tool (design.md D11). Each builds with `-race` and has offline tests
- [x] 10z.2 (re-checked by finding, not re-run: the sources of the nine apps were deleted; see design.md, Implementation note (10z)) One reviewer re-runs the four round 9 apps (device-agent, series-export, n2-microservice, tenant-migrator) and the five old ones (fleet-health, firmware-rollout, alarm-escalation, measurement-etl, tenant-as-code), with their workarounds for round 10 items replaced by the intended API
- [x] 10z.3 The reviewer checks every high and medium finding and a sample of the low ones against origin/v2 and the fake, and adjusts the scores for agent errors (same rubric as 8z and 9z)
- [x] 10z.4 (Q5) Score each app as Q5 says; target: 9 or 10 for every app and no confirmed high or medium finding, except findings that need C9 (typed identity bodies) or C10 (typed series reads), which are listed separately as deferred by decision
- [x] 10z.5 Record the table and the findings in prepare-v2-release task 4.4 (as for 8z and 9z); new items on docs/ROADMAP_AFTER_V2.md with before and after v2.0.0 marks; archive the three round 10 changes and update openspec/config.yaml
