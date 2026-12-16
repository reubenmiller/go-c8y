## Context

- Checked on go-c8y origin/v2 at 105cd531 and go-c8y-cli origin/v3 at b9481849. go-c8y-cli pins go-c8y `v2.0.0-20261210114155-105cd531fcc0` (go.mod:31).
- Live probe (go-c8y PR #324, closed unmerged; run 48578162585, test-live job). Series facts: a device with `c8y_Temperature.T` values 20 to 24 (unit `C`), one per minute from 15:11:20Z to 15:15:20Z on 2026-12-10. The rejected-upgrade facts: three tokens (`invalidtoken`, `aaa.bbb.ccc`, empty) against `/notification2/consumer/`. The CI user has no Notification 2.0 role, so nothing about a real subscription or token was observed.
- The 9z apps ran `c8y-fakeserver` as a separate process (`r9-apps/bin/c8y-fakeserver`), so every hook they need must work over HTTP or a flag.

## Goals / Non-Goals

**Goals:**
- A series export, a raw-vs-series check and an interval mistake can be tested offline, with the platform's answers.
- Token renewal, a dropped websocket and a refused upgrade can be tested against the binary without a proxy.
- The fake answers a refused Notification 2.0 upgrade with the page the platform sends, so the C11 parsing of the next change is tested offline.
- `-help` is enough to start using the binary.

**Non-Goals:**
- The behavior of the platform after a subscription is deleted, and its answer to an expired token. They wait for the live check L1 (docs-before-v2, Q3); this change keeps today's behavior for them.
- Legacy versus time series persistence. The fake behaves like the probe tenant (time series persistence: any interval of the OAS works).
- A public test package (`c8ytest` stays after v2.0.0, decision of 2026-12-05).

## Decisions

### D1 Series values (C1)

- Input: the stored measurements of `source` between `dateFrom` and `dateTo` (both inclusive, as the list), with the existing filter code (`FilterItems`).
- A series is a fragment key and a series key whose value is an object with a numeric `value`. `series` (repeatable) selects them; the `series` list of the answer has them in the order of the parameter, and without the parameter sorted by `type`, then `name` (the probe had one series; the order without the parameter is a convention of the fake, documented as such). `unit` is the `unit` of the first measurement of that series in the range, or empty.
- Without `aggregationInterval` and `aggregationType`: one key per distinct measurement time (RFC 3339 with milliseconds, `Z`, as `2026-12-10T15:11:20.000Z`), each with an array of one entry per series in series order: `{"min": v, "max": v}` for a series with a value at that time, `null` for one without. At most 5,000 keys (OAS "a maximum of 5,000 values"), then `truncated: true`. The probe showed ascending keys also with `revert=true`, so `revert` does not change the answer.
- With `aggregationInterval`: the value must match `^[1-9][0-9]{0,2}[smhdwMqy]$` (OAS: a positive integer of up to three digits without a leading zero, and a unit), else 422 with `{"error":"measurements/Invalid Data","message":"Invalid aggregation interval: <value>"}` (probe, for `MINUTELY` and `bogus`). Buckets of `s`, `m`, `h` and `d` start at multiples of the interval since the Unix epoch in UTC (probe, measurements at 15:11:20Z to 15:15:20Z: `5m` gave 15:10 and 15:15, `1h` gave 15:00, `1m` and `60s` the same minute starts). `w`, `M`, `q` and `y` start at the Monday, the first day of the month, of the quarter and of the year in UTC; these four are a convention of the fake (not probed).
- With only `aggregationType`: `MINUTELY`, `HOURLY` and `DAILY` are `1m`, `1h` and `1d`; any other value is 400 with `{"error":"measurements/Bad Request","message":"The aggregationType param value is incorrect. Possible values: [HOURLY, DAILY, MINUTELY]"}` (probe). With both, `aggregationInterval` wins (probe: `HOURLY` with `1m` gave 1-minute buckets).
- Functions: `aggregationFunction` (repeatable) picks the keys of each entry among `min`, `max`, `avg`, `sum`, `count`, `stdDevPop` and `stdDevSamp` (OAS list); without it `min` and `max`. They apply with either aggregation parameter (probe: `avg` with `MINUTELY` gave `[{"avg":20.0}]`; the OAS says 400 without `aggregationInterval`, the platform did not). Without aggregation they are ignored. An unknown function is 422 with `Invalid aggregation function: <value>` (a convention of the fake, not probed).
- Values are JSON numbers; a bucket with no value of a series is `null`. `count` is an integer.

### D2 Token lifetime (C8)

- `newToken` reads `expiresInMinutes` from the request body (OAS default 1440). `Notification2.SetTokenLifetime(d)` stays and wins when it is set, so existing tests keep their short lifetimes.
- An invalid or expired token is answered like the platform's invalid token (D3), with status 401. That an expired token gets the same answer as a malformed one is not probed; L1 checks it, and 10e changes the fake if it differs.

### D3 Rejected upgrade page

- `answerInvalidToken` writes `Content-Type: text/html;charset=iso-8859-1` and a Jetty error page whose `<title>` is `Error <status> <message>` and whose body has `<h2>HTTP ERROR <status> <message></h2>`, as in the probe. Messages: a token the fake cannot parse gets "Failed to create producer/consumer: Exception when verifying claims of Notifications 2.0 token ending <last 10 characters> : <cause>" (401); an empty token gets "Invalid query params: JWT String argument cannot be null or empty." (400, probe).
- `FailUpgrades` keeps its JSON body: existing tests assert it (the "Access denied" scenario of "A rejected reconnect names the platform reason"). The control endpoint (D5) uses the HTML page unless `format=json` is given.

### D4 Subscription filters (C8)

- `typeFilter`: a single type (`c8y_X` or `'c8y_X'`) or an `or` expression of quoted types (`'a' or 'b'`), matched against `type` of the payload (OAS text of `typeFilter`). Any other expression is rejected at subscription create with 422 (a convention of the fake; the platform's answer is not probed). A filter on a subscription without a payload `type` (managed objects without type) does not match.
- `alarmsWithChildren` and `eventsWithChildren` in the `mo` context match an alarm or event whose source is the subscription's source or one of its descendants: child assets, child devices and child additions, through every level, using the stored references (the same relation as `withSourceAssets` and `withSourceDevices`, requirement "Group sources include their children"). The OAS says "descendant managed objects" without naming the relations; L1 checks it with a group, a subgroup and a device.
- `alarms`, `events`, `measurements`, `operations` and `managedobjects` in the `mo` context stay the source only, as today and as the OAS lists them.

### D5 Control endpoint (Q2)

- Routed before the authorization check, under `/_fake/`, `POST` only, answers 204 or 400 with a JSON error for a bad parameter:
  - `/_fake/realtime/drop`: `Realtime.DropConnections()`.
  - `/_fake/realtime/rejectUpgrades?status=&count=&message=`: `Realtime.FailUpgrades` with a message (the JSON body the fake sends today, with that `message`). The scenarios "Realtime first connect" and "The microservice helper creates the subscription again" of scoped-lists-and-connect-errors need a refusal with the message `Access Denied`.
  - `/_fake/notification2/drop[?subscription=]`: new `Notification2.DropConnections(subscription string)`; empty means every consumer. The socket is closed without a close frame (the client sees an abnormal close, as with a network drop).
  - `/_fake/notification2/rejectUpgrades?status=&count=&message=&format=html|json`: `Notification2.FailUpgrades` with a message and a body format.
  - `/_fake/notification2/failTokens?status=&count=`: `Notification2.FailTokens`.
- `count` below 0 means every request, 0 clears, as the Go methods.
- In process, the existing two-argument `FailUpgrades(status, count)` of both states keeps its JSON body (`injected upgrade failure`), so the existing tests do not change. A message and a body format are set with one more method of each state (the name is the implementer's choice), which the control endpoint calls.

### D6 Help text

- `flag.Usage` prints: what the binary is, the flags, the default tenant `t12345`, the user `admin` with the password `admin-pass` (any non-empty basic auth works on normal endpoints), the seed data (the list of docs/OFFLINE_TESTING.md "Seed Data"), the control endpoint, and a pointer to docs/OFFLINE_TESTING.md. A test checks that the usage names the seed devices and the credentials.

## Risks / Trade-offs

- The fake now answers wrong interval values with 422 and wrong types with 400. A test that sent `aggregationInterval=MINUTELY` and got 200 fails now; that is the point (series-export would have caught its mistake). No test in go-c8y or go-c8y-cli sends one (grep on 105cd531 and b9481849).
- HTML for refused tokens: a test that matched the JSON text of the fake's 401 would fail. No test in go-c8y or go-c8y-cli asserts it (grep on 105cd531 and b9481849; the SDK's own "Token is invalid" record is a log line of api/notification2/api.go:441, not the fake's answer).
- The control endpoint is reachable without credentials. The binary listens on 127.0.0.1 by default; the docs say not to expose it.

## Migration Plan

- 10a lands first in round 10. The CLI check runs the offline suites (tests/run-offline.sh with `C8Y_OFFLINE_SUITE` auto, offline and go) against the new binary before the SDK PR merges.

## Decisions (answered 2026-12-16)

- Q2 (proposal.md): the control endpoint.
- The deleted subscription and the expired token wait for L1 (docs-before-v2, Q3).

Answer (2026-12-16): (a) Recommended. Every fake server has the always-on `/_fake/` control endpoint, with no flag.

## Implementation note (10a)

- A series named by `series` which has no value in the range is left out of `series` and of `values`, so the position of an entry is the position in the answer's `series` list. The platform's answer for such a series was not probed; this is a convention of the fake (FAKESERVER_COVERAGE.md).
- `Notification2Connection.Closed()` is exported (it was the private `isClosed`), so a test can check that a drop closed a socket.
- The in-process methods are `Realtime.FailUpgradesWithMessage(status, count, message)` and `Notification2.FailUpgradesWithMessage(status, count, message, format)`. The control endpoint of the realtime state has no `format`: its refusal is always JSON.
- Found while testing, not changed here: `measurements.ListSeriesOptions` has `url:"dateFrom,omitzero"` without `omitempty`, so an unset `DateFrom` and `DateTo` are sent as `0001-01-01T00:00:00Z` and the answer is empty. Other option structs use `omitempty,omitzero`. It belongs to the docs-before-v2 PR (10d), which edits the same options.
