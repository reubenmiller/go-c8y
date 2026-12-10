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

