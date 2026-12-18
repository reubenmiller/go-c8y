## Why

Round 10 closes the confirmed findings of the round 9 fresh-eyes test (task 9z, 2026-12-10) that are not deferred by decision, so the SDK is ready for v2.0.0. The fake server is the first part, because the tests of the other two changes need it. Two apps lost points to it alone: series-export (7) could not test its series export at all, and n2-microservice (7) could not test token renewal or a deleted subscription. device-agent and alarm-escalation each wrote their own proxy to drop or refuse a websocket. docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover these items; the 9z report and the live probe of round 10 are their source.

Each item was checked on origin/v2 at 105cd531, and the platform facts come from the live probe of go-c8y PR #324 (closed unmerged; run https://github.com/reubenmiller/go-c8y/actions/runs/48578162585, test-live job).

1. **C1 (high): the series endpoint has no values.** `handleMeasurementSeries` (internal/pkg/fakeserver/handler_measurement.go:103-166) keys `values` by series (`c8y_Temperature.T`), leaves every list empty, sets the unit to the series key, and builds the series list from a map, so its order changes between calls. The live probe got `{"values":{"<time>":[{"min":..,"max":..}]},"series":[{"unit":"C","name":"T","type":"c8y_Temperature"}],"truncated":false}`: values keyed by time, one object per series, the unit of the measurement (the probe had one series, so the order of several series is a convention of the fake: the order of `series`). Without aggregation the keys are the measurement times; `aggregationType=MINUTELY`, `aggregationInterval=1m` and `aggregationInterval=60s` give the same minute-start keys; for measurements at 15:11:20Z to 15:15:20Z, `5m` gives `15:10:00Z` and `15:15:00Z` and `1h` gives `15:00:00Z`. `aggregationInterval=MINUTELY` and `=bogus` get 422 `measurements/Invalid Data` "Invalid aggregation interval: <value>"; `aggregationType=bogus` gets 400 `measurements/Bad Request` "The aggregationType param value is incorrect. Possible values: [HOURLY, DAILY, MINUTELY]". With both, `aggregationInterval` wins. `aggregationFunction=avg` with `aggregationType=MINUTELY` gave `[{"avg":20.0}]`. The SDK reads this shape already (`jsonmodels.MeasurementSeries.GetValuesForSeries`, pkg/c8y/jsonmodels/measurement_series.go:249-276).
2. **C8: the token lifetime is fixed.** `/notification2/token` signs every token with the server's lifetime (`fs.Notification2.lifetime()`, handler_misc.go:231; default 1 hour, handler_websocket.go:441-448) and ignores `expiresInMinutes`, which the SDK sends and the OAS documents (`NotificationTokenClaims.expiresInMinutes`, default 1440, docs/c8y-oas.yml:32309-32312).
3. **C8: no on-demand drop or rejection for a separate process.** The in-process hooks exist (`Realtime.DropConnections`, handler_websocket.go:205; `Notification2.FailUpgrades` and `FailTokens`, :454-468), but `internal/pkg/fakeserver` cannot be imported by an app, and `c8y-fakeserver` has only `-addr`, `-tls` and `-realtime-subscribe-delay` (cmd/c8y-fakeserver/main.go:39-41). Notification 2.0 has no drop at all.
4. **C8: the subscription filter is half applied.** `notification2Matches` (notification2_delivery.go:215-243) reads only `context`, `source.id` and `apis`. It ignores `typeFilter`, and an `mo` subscription with `alarmsWithChildren` or `eventsWithChildren` delivers nothing, although the OAS lists both APIs and says they cover "all of its descendant managed objects" (docs/c8y-oas.yml:32396-32397).
5. **A rejected Notification 2.0 upgrade does not look like the platform's.** The fake answers an invalid token with a JSON error (`answerInvalidToken`, notification2_delivery.go:274-277). The live probe got an HTML Jetty error page (`Content-Type: text/html;charset=iso-8859-1`) with the message in `<title>` and `<h2>`: 401 "Error 401 Failed to create producer/consumer: Exception when verifying claims of Notifications 2.0 token ending ..." for a malformed token, 400 "Error 400 Invalid query params: JWT String argument cannot be null or empty." for an empty one. The SDK fix of the next change (C11) must parse this page, so the fake has to send it.
6. **`c8y-fakeserver -help` says nothing about the data.** The usage is the default flag list. The seed data and the credentials are in docs/OFFLINE_TESTING.md:188-200 and in the package comment of main.go, which `-help` does not print.

Not in this change: what the platform does with the sockets of a deleted subscription, and how it answers an expired token. The probe could not create a subscription or a token (403 for the CI user, who has no `ROLE_NOTIFICATION_2_*`). Those wait for the live check L1 (docs-before-v2, Q3).

## What Changes

- The fake series endpoint computes the platform's shape from the stored measurements: values keyed by time, aggregation by `aggregationInterval` (wins) or `aggregationType`, the functions of `aggregationFunction` (min and max by default), the series filter and its order, the unit, `truncated`, and the 400 and 422 answers of the probe.
- `/notification2/token` honors `expiresInMinutes` (default 1440 as in the OAS). An expired or invalid token is answered like the platform: an HTML error page with the status in its title.
- Notification 2.0 delivery applies `typeFilter` (a type, or an `or` list of types, as in the OAS) and the `alarmsWithChildren` and `eventsWithChildren` APIs (the source and its descendants).
- A control endpoint under `/_fake/` for a separate process: drop every realtime or Notification 2.0 websocket, refuse the next upgrades with a status and a message, and fail the next token requests (Q2). The in-process hooks get a Notification 2.0 drop.
- `c8y-fakeserver -help` lists the seed data, the default tenant and credentials, the flags and the control endpoint.
- No public API changes: the fake is internal and the binary is a test tool.

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `fake-server-fidelity`: series values, token lifetime, subscription filters, rejected upgrades, control endpoint and help text.

## Impact

- go-c8y: internal/pkg/fakeserver (handler_measurement.go, handler_misc.go, handler_websocket.go, notification2_delivery.go, a new control handler), cmd/c8y-fakeserver, docs/OFFLINE_TESTING.md, docs/maintainers/FAKESERVER_COVERAGE.md. One SDK PR (10a, size M).
- Public API: none. Compile cost: none (internal and a command; `TestCompiledFunctionBudget` measures a package that uses `api.Client`: 2,101 of 2,150 functions, 318,128 of 330,000 bytes on arm64 at 105cd531).
- go-c8y-cli v3 (origin/v3 at b9481849) builds `c8y-fakeserver` from the pinned go-c8y for its offline suites (tests/run-offline.sh:40-43). Its series test is a dry run (tests/auto/measurements/tests/measurements_getSeries.yaml), so it does not read the fake's answer. Its Notification 2.0 tests use Python stubs for rejections (tests/offline/notification2/reject_reconnect_stub.py), not the fake's token answer. The CLI PR is a check: run the offline suites against the new binary; a CLI PR only if a test needs a change, and no CLI request or output changes.

## Decisions (answered 2026-12-16)

### Q2. How does a separate process drive the fake's websocket hooks?

- (a) Recommended: an HTTP control endpoint under the reserved prefix `/_fake/` on every fake server (no flag), next to the existing Go methods: `POST /_fake/realtime/drop`, `POST /_fake/notification2/drop`, `POST /_fake/notification2/rejectUpgrades?status=403&count=1&message=...`, `POST /_fake/notification2/failTokens?status=404&count=1`. A shell script or a Go test of an app calls it with curl or `http.Post`; no app needs its own proxy. The prefix is not a Cumulocity path (no `/_` path in docs/c8y-oas.yml), so it cannot hide a platform route. Documented in docs/OFFLINE_TESTING.md and `-help`.
- (b) Alternative not taken: Flags only, for example `--notification2-reject-after 2`. Cheap, but not on demand: a test cannot drop the socket at the moment it needs, which is what device-agent and alarm-escalation did with their proxies.
- (c) Alternative not taken: As (a), but only with a `--control` flag. Safer if the fake were ever exposed, but it is a test tool on loopback by default (`-addr 127.0.0.1:0`), and one more flag to find.

Tasks 10a.5 and 10a.6 depend on Q2. With (b) they become flags of `c8y-fakeserver`; with (c) 10a.6 adds the flag.

Answer (2026-12-16): (a) Recommended. Every fake server has the always-on `/_fake/` control endpoint, with no flag.
