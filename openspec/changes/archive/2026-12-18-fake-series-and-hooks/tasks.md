This change is first in round 10 (openspec/config.yaml), because the tests of scoped-lists-and-connect-errors (the HTML rejection page) and of docs-before-v2 (the examples and recipes) use it. It has one SDK PR into `v2` (10a, size M) and a go-c8y-cli check. The platform facts come from the live probe of go-c8y PR #324 (closed), so no live check comes first; what that probe could not see (a deleted subscription, an expired token) is left to L1 in docs-before-v2. Tasks marked (Q2) follow the answer to Q2 in proposal.md.

## 10a. Fake server fidelity and hooks (SDK PR 10a, size M)

- [x] 10a.1 Series values: keys by time, series order and filter, unit, `truncated`, `aggregationInterval` and `aggregationType` buckets (interval wins), functions, `null` for a series without a value; 422 for a wrong interval, 400 for a wrong type, with the probe's error bodies (design.md D1)
- [x] 10a.2 Token lifetime from `expiresInMinutes` (default 1440), `SetTokenLifetime` wins when set (design.md D2)
- [x] 10a.3 The HTML error page for a refused Notification 2.0 upgrade: 401 for a token the fake cannot verify or that expired, 400 for an empty token; `FailUpgrades` keeps JSON (design.md D3)
- [x] 10a.4 `typeFilter` and `alarmsWithChildren` / `eventsWithChildren` in the Notification 2.0 delivery; an unsupported `typeFilter` expression fails the subscription create with 422 (design.md D4)
- [x] 10a.5 (Q2) `Notification2.DropConnections(subscription string)`, a message for the realtime upgrade refusals and a message and a body format for the Notification 2.0 ones (the two-argument `FailUpgrades` keeps its body), and the control endpoint under `/_fake/` routed before the authorization check (design.md D5)
- [x] 10a.6 (Q2) `c8y-fakeserver` usage text: flags, tenant, credentials, seed data, control endpoint, pointer to docs/OFFLINE_TESTING.md (design.md D6)
- [x] 10a.7 Offline tests, one per scenario of the delta spec, with the times and values of the live probe for the series scenarios; the series tests go through `client.Measurements.ListSeries` and `jsonmodels.MeasurementSeries` so the SDK's reader is covered too; the control endpoint tests (Q2) run the binary from `cmd/c8y-fakeserver` (main_test.go)
- [x] 10a.8 Docs: docs/OFFLINE_TESTING.md (series support, token lifetime, filters, the control endpoint with curl examples, "do not expose the binary"), docs/maintainers/FAKESERVER_COVERAGE.md (which facts come from the probe and which are conventions of the fake: series order without `series`, `w`/`M`/`q`/`y` alignment, an unknown function, an unsupported `typeFilter`), the package comment of cmd/c8y-fakeserver
- [x] 10a.9 `TestCompiledFunctionBudget` unchanged (no public package is touched); the PR body says so

## 10a (CLI). Check (no CLI PR unless a test needs one)

- [x] 10a.10 Build `c8y-fakeserver` from the 10a head and run go-c8y-cli tests/run-offline.sh with `C8Y_OFFLINE_SUITE` auto, offline and go against it; no CLI request, output or exit code changes. A CLI PR (test setup only) only if a test relied on the empty series answer, the fixed token lifetime or the JSON body of a refused token; the PR body of 10a records the result

## Close

- [x] 10a.11 10a merged (PR #327); this change is archived by the 10z PR with the other two
