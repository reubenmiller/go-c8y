# fake-server-fidelity Specification

## Purpose
What the in-memory fake server (`internal/pkg/fakeserver`, binary `c8y-fakeserver`) does like the platform, so that offline tests and new users see platform behavior: Notification 2.0 delivery, group sources, child reference names, stored memberships and roles, and collection validation. Applied by the archived change fake-server-fidelity (round 8, PR 8a).
## Requirements
### Requirement: Notification 2.0 messages are delivered
The fake server SHALL send a Notification 2.0 frame to every connected consumer whose subscription matches a created, updated or deleted alarm, event, measurement, operation or managed object: a subscription in the `tenant` context whose API filter holds the API or `*`, or a subscription in the `mo` context for the source of the item whose API filter matches. A message SHALL stay queued for the subscriber until it is acknowledged, and SHALL be sent again when the consumer connects again. Tokens SHALL be signed, and a second subscription with the same name, context and source SHALL fail with 409.

#### Scenario: An alarm reaches its subscriber
- **WHEN** a test creates a subscription `alarmsOfDevice` in the `mo` context for device 12 with the API filter `alarms`, streams it with `client.Notification2.SubscribeStream` and then creates an alarm for device 12 with `client.Alarms.Create`
- **THEN** `Items` yields one message with action `CREATE` whose payload has the alarm id

#### Scenario: Unacknowledged messages come again
- **WHEN** the handler of `microservice.SubscribeNotifications` returns an error for a message and the websocket is then dropped
- **THEN** the message is delivered again after the reconnect

#### Scenario: Another source gets nothing
- **WHEN** the same subscription is connected and an alarm is created for device 13
- **THEN** no frame is sent to the consumer of `alarmsOfDevice`

#### Scenario: Duplicate subscription
- **WHEN** a test creates the subscription `alarmsOfDevice` for device 12 twice with `client.Notification2.Create`
- **THEN** the second call fails with an error for which `errors.Is(err, api.ErrConflict)` is true, and `client.Notification2.List` returns one subscription

#### Scenario: Signed token
- **WHEN** a test decodes the token of `client.Notification2.CreateToken` with the HS256 key of the server
- **THEN** the signature is valid, and the client logs no "Token is invalid" line when it connects

### Requirement: Group sources include their children
On the alarm list, the alarm count and the event list, the fake server SHALL include the items of the child assets of `source` when `withSourceAssets=true`, and of its child devices when `withSourceDevices=true`, through all levels unless the live check of PR 8a shows that the platform follows one level. Without `source`, the flags SHALL be ignored.

#### Scenario: Count the alarms of a group
- **WHEN** group 1 has the child asset device 2, device 2 has one active MAJOR alarm, and a test calls `client.Alarms.Count(ctx, alarms.CountOptions{Source: "1", WithSourceAssets: true, WithSourceDevices: true})`
- **THEN** the count is 1, and `client.Alarms.List` with the same filters returns that alarm

#### Scenario: No flags
- **WHEN** the same test counts with `Source: "1"` only
- **THEN** the count is 0

### Requirement: Child references carry a name
The reference lists of `childAssets`, `childDevices` and `childAdditions` SHALL return each child as `{"managedObject":{"id","name","self"},"self"}`, with the name of the child when it has one.

#### Scenario: A child asset with a name
- **WHEN** device `pump-1` is a child asset of group 1 and a test reads `client.ManagedObjects.ChildAssets.ListAll(ctx, "1", childassets.ListOptions{})`
- **THEN** the item has `ID()` of the device, `Name()` `pump-1`, and no other fragment

### Requirement: Memberships and role assignments are stored
The fake server SHALL store user group memberships and the role assignments of users and groups, list only the stored references, remove a reference on `DELETE`, and answer a duplicate assignment with the status the platform gives (checked by the live test of PR 8a).

#### Scenario: Role of one user
- **WHEN** a test assigns `ROLE_ALARM_READ` to user `alice` with `client.UserRoles.Users.AssignRole(ctx, "alice", "ROLE_ALARM_READ", ...)` and lists the roles of `alice` and of `bob` with `client.UserRoles.Users.ListAll`
- **THEN** the list of `alice` holds `ROLE_ALARM_READ` and the list of `bob` does not

#### Scenario: Removal
- **WHEN** the test then calls `client.UserRoles.Users.UnassignRole(ctx, "alice", "ROLE_ALARM_READ", ...)`
- **THEN** the list of `alice` no longer holds it

#### Scenario: Membership
- **WHEN** a test adds `alice` to group `ops` with `client.UserGroups.Users.AssignUser(ctx, "ops", "alice", ...)`
- **THEN** `client.UserGroups.Users.ListAll` of `ops` holds `alice`, and the groups of `alice` hold `ops`

### Requirement: Invalid measurement collections fail like the platform
A measurement collection in which an item has no `source.id`, `type` or `time` SHALL fail with 422 and a `bulkRequest` object whose `failedIndex` is the position of the first such item, and SHALL write nothing.

#### Scenario: Missing type at position 2
- **WHEN** a test calls `client.Measurements.CreateMany` with three measurements and the third has no `type`
- **THEN** the error is a `*core.BatchError` with `Index` 2 and `Applied` `core.BatchAppliedNone`, and `client.Measurements.List` returns no new measurement

### Requirement: Realtime subscriptions are acknowledged like the platform
The fake server SHALL activate a realtime channel only when it sends the answer to its `/meta/subscribe`, after the delay set with `Realtime.SetSubscribeDelay` (0 by default) or the `--realtime-subscribe-delay` flag of c8y-fakeserver. A publication on the channel before the answer SHALL NOT be delivered to that subscriber. Unless `Realtime.RejectSubscriptions(false)` is set, a subscribe to `/alarms/`, `/alarmsWithChildren/`, `/events/`, `/managedobjects/`, `/measurements/` or `/operations/` with an id that is not `*` and not a stored managed object SHALL be answered with `successful: false`, without an error text and with empty data, as the platform answers; every other channel SHALL be accepted.

#### Scenario: Delay
- **WHEN** the delay is 150 ms, a client subscribes to `/operations/<agent id>`, and the test creates one operation 50 ms after the subscribe frame and one after the answer
- **THEN** the answer comes after at least 150 ms and only the second operation is delivered

#### Scenario: Rejection
- **WHEN** a client subscribes to `/operations/999999999999`, `/operations/not-an-id`, `/operations/*`, `/operations/<stored id>` and `/probe_nosuchchannel/1`
- **THEN** the first two answers have `successful: false` and no `error`, and the other three have `successful: true`

#### Scenario: Binary flag
- **WHEN** c8y-fakeserver starts with `--realtime-subscribe-delay 150ms`
- **THEN** a subscribe through the binary is answered after at least 150 ms

### Requirement: bygroupid lists the direct children
The fake server SHALL answer an inventory query `bygroupid(<id>)` with the managed objects that are direct children of `<id>`: its child assets, child additions and child devices, and not their children, as the platform does. The subtree of `withSourceAssets` of alarms SHALL stay unchanged.

#### Scenario: The tree of the live probe
- **WHEN** group G holds subgroup S, device d1 and addition addG, S holds device d2 and addition addS, d1 has the child device cd, and a test lists `bygroupid(G)`, `bygroupid(S)`, `bygroupid(d1)` and `bygroupid(G) and has(c8y_IsDevice)`
- **THEN** the results are {S, d1, addG}, {d2, addS}, {cd} and {d1}

### Requirement: Measurement series have the platform's shape
The fake server SHALL answer `GET /measurement/measurements/series` from the stored measurements of `source` in the date range with `values` keyed by time and one entry per series in the order of `series`, a `series` list with `name`, `type` and the `unit` of the measurements, and `truncated`. Without aggregation the keys SHALL be the measurement times with `min` and `max` equal to the value. With `aggregationInterval` (which SHALL win over `aggregationType`) or `aggregationType` the keys SHALL be the starts of the buckets in UTC, and the entries SHALL hold the functions of `aggregationFunction`, or `min` and `max` without it. A series without a value at a key SHALL be `null`. An `aggregationInterval` that is not an integer of 1 to 999 followed by `s`, `m`, `h`, `d`, `w`, `M`, `q` or `y` SHALL be answered with 422 and the message `Invalid aggregation interval: <value>`; an `aggregationType` other than `MINUTELY`, `HOURLY` and `DAILY` SHALL be answered with 400 and the platform's message.

#### Scenario: Raw values keyed by time
- **WHEN** a test stores `c8y_Temperature.T` values 20, 21, 22, 23 and 24 with unit `C` for device D at 2026-12-10T15:11:20Z to 15:15:20Z, one per minute (the data of the live probe), and calls `client.Measurements.ListSeries` for D over that range without aggregation
- **THEN** `values` has the five keys `2026-12-10T15:11:20.000Z` to `2026-12-10T15:15:20.000Z`, each `[{"min":v,"max":v}]` with the value of that time, `series` is `[{"name":"T","type":"c8y_Temperature","unit":"C"}]` and `GetValuesForSeriesByName` returns the five values

#### Scenario: Minute buckets three ways
- **WHEN** the same call is made with `AggregationType: types.MeasurementAggregationTypeMinutely`, with `AggregationInterval: "1m"` and with `AggregationInterval: "60s"`
- **THEN** the three answers are equal and have the keys `15:11:00.000Z` to `15:15:00.000Z`

#### Scenario: Larger intervals
- **WHEN** the call is made with `AggregationInterval: "5m"` and with `"1h"`
- **THEN** the first answer has the keys `15:10:00.000Z` with min 20 and max 23 and `15:15:00.000Z` with min 24 and max 24, and the second has the one key `15:00:00.000Z` with min 20 and max 24

#### Scenario: Interval wins over type
- **WHEN** the call is made with `AggregationType` HOURLY and `AggregationInterval: "1m"`
- **THEN** the answer has 1-minute buckets

#### Scenario: Functions
- **WHEN** the call is made with `AggregationInterval: "1h"` and `AggregationFunction` avg and count
- **THEN** the one entry is `{"avg":22,"count":5}` and has no `min` or `max`

#### Scenario: Wrong interval
- **WHEN** the call is made with `AggregationInterval: "MINUTELY"`
- **THEN** the result fails with status 422 and its error message is `Invalid aggregation interval: MINUTELY`

#### Scenario: Wrong type
- **WHEN** a raw request has `aggregationType=bogus`
- **THEN** the answer is 400 with the error `measurements/Bad Request` and the message `The aggregationType param value is incorrect. Possible values: [HOURLY, DAILY, MINUTELY]`

#### Scenario: Two series in a stable order
- **WHEN** a test stores `c8y_Temperature.T` at 15:11:20Z and 15:12:20Z and `c8y_Humidity.H` at 15:12:20Z only, and calls the endpoint twice with `series=c8y_Temperature.T&series=c8y_Humidity.H`
- **THEN** both answers list T before H, the key `15:11:20.000Z` is `[{"min":..,"max":..},null]`, and the two answers are equal

### Requirement: The Notification 2.0 token lifetime follows the request
The fake server SHALL sign a token of `/notification2/token` with the expiry `expiresInMinutes` of the request after the time of issue, 1440 minutes when the request has none, unless a test set another lifetime with `Notification2.SetTokenLifetime`. An upgrade with an expired or invalid token SHALL be answered as the platform answers an invalid token.

#### Scenario: One-minute token
- **WHEN** a test calls `client.Notification2.CreateToken` with `ExpiresIn` of one minute and decodes the token with the key of the server
- **THEN** `exp` is 60 seconds after `iat`

#### Scenario: Default lifetime
- **WHEN** the token request has no `expiresInMinutes`
- **THEN** `exp` is 1440 minutes after `iat`

### Requirement: A refused Notification 2.0 upgrade looks like the platform's
The fake server SHALL answer a refused upgrade of `/notification2/consumer/` because of its token with an HTML error page (`Content-Type: text/html;charset=iso-8859-1`) whose `<title>` is `Error <status> <message>`: 401 for a token it cannot verify or that has expired, 400 with the message `Invalid query params: JWT String argument cannot be null or empty.` for an empty token.

#### Scenario: Malformed token
- **WHEN** a raw upgrade request has `token=invalidtoken`
- **THEN** the answer is 401 with an HTML body whose title starts with `Error 401 Failed to create producer/consumer:`

#### Scenario: Empty token
- **WHEN** a raw upgrade request has an empty `token`
- **THEN** the answer is 400 with an HTML body whose title is `Error 400 Invalid query params: JWT String argument cannot be null or empty.`

### Requirement: Notification 2.0 subscriptions apply their type filter and child APIs
The fake server SHALL deliver a notification only when the `typeFilter` of the subscription, if any, matches the `type` of the item: a single type, quoted or not, or an `or` expression of quoted types. A subscription in the `mo` context with `alarmsWithChildren` or `eventsWithChildren` SHALL deliver the alarms or events of its source and of every descendant of the source (child assets, child devices and child additions, through every level). The other APIs of the `mo` context SHALL deliver only the items of the source.

#### Scenario: Type filter
- **WHEN** a subscription in the `tenant` context has the API `events` and `typeFilter` `'app_Input' or 'app_Other'`, and a test creates events of the types `app_Input`, `app_Summary` and `app_Other`
- **THEN** the consumer gets the first and the third event only

#### Scenario: Alarms of a group's devices
- **WHEN** group G has subgroup S, S has device D, a subscription in the `mo` context for G has the APIs `alarmsWithChildren` and `measurements`, and a test creates an alarm and a measurement for D
- **THEN** the consumer gets the alarm and not the measurement

### Requirement: Tests can drop and refuse websockets on demand
The fake server SHALL accept, without authorization, `POST` requests under `/_fake/` that drop every realtime websocket, drop the Notification 2.0 websockets of every subscription or of one, refuse the next upgrades of either endpoint with a status, a message and a body format, and fail the next token requests with a status; a `count` below 0 SHALL apply to every later request and 0 SHALL clear the fault. The same actions SHALL be methods of the in-process server (`Realtime.DropConnections`, `Realtime.FailUpgrades`, `Notification2.DropConnections`, `Notification2.FailUpgrades`, `Notification2.FailTokens`).

#### Scenario: Drop a realtime connection from another process
- **WHEN** a client of the binary streams `/operations/<agent id>` and a script sends `POST /_fake/realtime/drop`
- **THEN** the realtime client reports `StateReconnecting` and then `StateConnected`, and an operation created after that reaches the stream

#### Scenario: Refuse a Notification 2.0 reconnect
- **WHEN** a Notification 2.0 stream is connected, a script sends `POST /_fake/notification2/rejectUpgrades?status=403&count=-1&message=Access%20Denied&format=json` and then `POST /_fake/notification2/drop`
- **THEN** the stream ends with an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true, and the error text has `403` and `Access Denied`

#### Scenario: Fail the token request
- **WHEN** a script sends `POST /_fake/notification2/failTokens?status=404&count=1` and a client renews its token
- **THEN** the token request gets 404 once and the next one succeeds

### Requirement: The binary's help says what the fake holds
`c8y-fakeserver -help` SHALL print the flags, the default tenant `t12345`, the user `admin` and the password `admin-pass`, the seed data (the devices `TestDevice001` and the three thin-edge.io devices, the applications, the user groups and the alarms), the control endpoint and a pointer to docs/OFFLINE_TESTING.md.

#### Scenario: Help
- **WHEN** a test runs the `main` of c8y-fakeserver with `-help`
- **THEN** the output contains `admin-pass`, `TestDevice001`, `/_fake/` and `OFFLINE_TESTING.md`

### Requirement: A deleted Notification 2.0 subscription treats its consumers as on the platform
The fake server SHALL treat a consumer of a deleted Notification 2.0 subscription, an upgrade with a token of a deleted subscription, a token request for a deleted subscription and an expired token as the live check L1 recorded on the platform (run 50282116952, docs-before-v2 design.md D9 and its Implementation note (10e)). docs/maintainers/FAKESERVER_COVERAGE.md SHALL cite the run of L1 for each.

#### Scenario: Subscription deleted while connected
- **WHEN** a Notification 2.0 client is connected to the fake server and the test deletes its subscription with `DELETE /notification2/subscriptions/{id}`
- **THEN** the socket stays open and no more messages arrive, as L1 recorded, and a token request for the subscription name still answers 200

#### Scenario: Expired token
- **WHEN** a test creates a token with `expiresInMinutes=1` and connects with it after the fake server's clock passes its `exp`
- **THEN** the upgrade is answered with 401 and the platform's HTML page (`JWT expired at ...`, no clock skew)

### Requirement: Repository patches and binaries are stored as on the platform
The fake server SHALL store a firmware or software version and a patch created through `POST /inventory/managedObjects/{id}/childAdditions` as a child addition of the item, with the body as sent. Under `bygroupid(<item>)` it SHALL answer `type eq 'c8y_FirmwareBinary'`, `not(has(c8y_Patch))`, `has(c8y_Patch)`, `c8y_Patch.dependency eq '<version>'` and `c8y_Firmware.version eq '<version>'` with the sets that the live probe of go-c8y PR #336 (run 50333381792) recorded. An uploaded binary SHALL NOT be a child addition of the version or patch that links it by `url`, and a delete of the item with `forceCascade=true` SHALL leave the binary, as on the platform. docs/maintainers/FAKESERVER_COVERAGE.md SHALL cite the run.

#### Scenario: The probe's queries
- **WHEN** a test builds the probe tree on the fake server (firmware F, versions 1.0.0 with a file and 2.0.0 with a url, patch 1.0.1 with dependency 1.0.0 and a file) and lists `GET /inventory/managedObjects` with the query `$filter=bygroupid(<F>) and type eq 'c8y_FirmwareBinary'`, then with `and not(has(c8y_Patch))`, with `and has(c8y_Patch)`, with `and has(c8y_Patch) and c8y_Patch.dependency eq '9.9.9'`, and with `and c8y_Firmware.version eq '1.0.1' and not(has(c8y_Patch))`
- **THEN** the answers hold {patch, 1.0.0, 2.0.0}, {1.0.0, 2.0.0}, {patch}, {} and {}

#### Scenario: Binaries stay after a cascade delete
- **WHEN** the same test deletes F with `forceCascade=true`
- **THEN** the versions and the patch are gone, the two uploaded binaries are still listed by `client.Binaries.List`, and the child additions of the version 1.0.0 and of the patch were empty before the delete

### Requirement: The fake server answers MQTT like the platform
The fake server SHALL offer Core MQTT (TCP or TLS, and a WebSocket at `/mqtt`) and the MQTT Service (TCP or TLS), and SHALL enforce the rules in the design for protocol versions, login, client certificates, QoS, topics, message size and clean session, with the reason codes and texts that were recorded live. What it does not support SHALL be an explicit error on `s/e` or in its log, never silence without a trace.

#### Scenario: MQTT 5 on Core
- **WHEN** a client connects to the Core address with MQTT 5
- **THEN** it gets a CONNACK with reason code 0x01

#### Scenario: Subscribe before the device exists
- **WHEN** a client without a device subscribes to `s/ds` on Core, sends `100,Test,c8y_Test` and subscribes again
- **THEN** the first subscription is refused with 0x80 and the second is granted

#### Scenario: Isolation on the MQTT Service
- **WHEN** a certificate device publishes to `probe/a` while it and another device subscribe to `#`
- **THEN** the PUBACK has reason code 0x10 and nobody receives the message

### Requirement: A second connection with the same client ID replaces the first
The fake broker SHALL close the older of two connections with one client ID on one endpoint (Core without a reason, the MQTT Service with DISCONNECT 0x98 for MQTT 5), SHALL keep connections of the same client ID on the two endpoints apart, and SHALL be able to keep both Core connections open on request, where only the newer one gets operations.

#### Scenario: Replace
- **WHEN** a second client connects to Core with the client ID of the first
- **THEN** the first connection is closed within one second and the second one works

#### Scenario: Keep both
- **WHEN** a script sends `POST /_fake/mqtt/keepOlder?count=1` first
- **THEN** both connections stay open and a new operation reaches only the newer one

### Requirement: Static templates change the stored data
The fake broker SHALL process the static templates in the design through the REST handlers, create the device on the first message, deliver each operation once to `s/ds`, answer 105, 123, 500, 600 and 602, and report bad rows on `s/e` with the recorded texts, one message for each bad row.

#### Scenario: A measurement and an error in one message
- **WHEN** `211,25`, `999,abc` and `211` are published as one message
- **THEN** one measurement is stored, and `s/e` gets `40,999,No static template for this message id` and `41,211,requires '1' value: temperature`

#### Scenario: An operation from REST to the device and back
- **WHEN** a c8y_Command operation is created through REST, and the subscribed client answers with `501,c8y_Command` and `503,c8y_Command,done`
- **THEN** the client got one 511 row, and the operation is SUCCESSFUL with the result `done`

#### Scenario: Pending operations
- **WHEN** two operations wait for a device that subscribes to `s/ds` and then sends `500`
- **THEN** both are delivered after the subscription, and again as two rows of one message after `500`

### Requirement: The binary offers MQTT and a second tenant
`c8y-fakeserver` SHALL print the addresses as `MQTT_CORE_URL=` and `MQTT_SERVICE_URL=`, accept `--mqtt-core-addr`, `--mqtt-service-addr`, `--tenant` and `--domain`, and have controls under `/_fake/mqtt/` that drop connections, refuse logins and list the open connections.

#### Scenario: Two tenants
- **WHEN** two servers run, the second with `--tenant t67890 --domain other.example.com`
- **THEN** `GET /tenant/currentTenant` returns different names and domain names, and the login `t67890/admin` works on the second only

