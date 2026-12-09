## Context

- Checked on go-c8y origin/v2 at bb8bc46b and go-c8y-cli origin/v3 at 6a2680022.
- The fake server is internal/pkg/fakeserver. cmd/c8y-fakeserver runs the same package as a process (main.go:32). The SDK's offline tests use it in-process (test/c8y_api_test/testcore/client.go:71), the CLI's offline suite uses the binary of the pinned SDK (go-c8y-cli tests/run-offline.sh:39), and the five usability apps used the binary.
- The fake already has a Notification 2.0 websocket with test hooks (`PushMessage`, `FailUpgrades`, `FailTokens`, handler_websocket.go:244-362) and a realtime (CometD) publisher for REST writes (realtime_publish.go:10-21). It has no link from a REST write to Notification 2.0.
- This change has no public API. The order of the time series is not here: it lands with the keyset fix in paging-and-composite-correctness (PR 8b), because the keyset of today fails against the platform order and the SDK tests would go red in between.

## Goals / Non-Goals

**Goals:**
- A user app (or SDK test) which subscribes with Notification 2.0, writes data and reads it back sees the messages, as on the platform.
- Group-level alarm and event filters, child references, user memberships and roles, and measurement batch errors behave as on the platform, so the round 8 SDK fixes have offline tests.

**Non-Goals:**
- A full Notification 2.0 filter language (`typeFilter`, `fragmentsToCopy`, shared subscriptions). Only the API filter and the source.
- Speed for very large collections and aggregated series values (docs/ROADMAP_AFTER_V2.md).
- A public test package (`c8ytest`, after v2.0.0, decided 2026-12-05).

## Decisions

### D1 Notification 2.0 delivery

- The REST handlers that already call the realtime publisher (realtime_publish.go) also call `fs.notification2.publish(api, sourceID, action, doc)`. `api` is `alarms`, `events`, `measurements`, `operations` or `managedobjects`; `action` is CREATE, UPDATE or DELETE.
- A subscription matches when its `context` is `tenant` and `subscriptionFilter.apis` holds the API or `*`, or its `context` is `mo`, `source.id` is the source of the item (the device id of an operation, the id of a managed object) and the API filter matches as before (an empty filter matches every API).
- Each subscriber (the `subscriber` claim of the token, per subscription) has a queue. A message is appended to the queue of every matching subscriber, also when it is not connected, and is written to the websocket of a connected consumer as `<identifier>\n<description>\n<action>\n\n<payload>`, the frame `PushMessage` writes today. The identifier is unique per message; the description is `/<tenant>/<api>/<source id>`.
- A message stays in the queue until the consumer acknowledges its identifier. On connect, the queue is sent again in order, so a message that the handler did not acknowledge is delivered again, as on the platform.
- `PushMessage` and the other test hooks stay.

### D2 Signed tokens and duplicate subscriptions

- `/notification2/token` signs with HS256 and a random key per server. The SDK parses tokens without verifying them (api/notification2/api.go:434), so only the log noise goes away. The websocket upgrade checks the signature with the same key and answers 401 to a token of another server.
- `POST /notification2/subscriptions` answers 409 with `{"error":"notification2/conflict",...}` when a subscription with the same `subscription` name, `context` and `source.id` exists. The body of the existing one is not returned (the platform returns the error only).

### D3 withSourceAssets and withSourceDevices

- On `GET /alarm/alarms`, `/alarm/alarms/count` and `/event/events`, when `source` is set and `withSourceAssets=true`, the source set is the source and its child assets; with `withSourceDevices=true` it also has the child devices. Children are followed through all levels (a group, its sub-groups and their devices).
- The depth is an assumption. A live test of 8a (`TestLive_AlarmCountWithSourceAssets`: group, sub-group, device with one alarm; count with the group as source) runs in the PR's test-live job. If the platform counts only direct children, the fake follows one level instead, in the same PR.
- Without `source`, the flags are ignored, as the platform documents ("When this parameter is provided a source must be specified").

### D4 Child references with a name

- The reference lists of `childAssets`, `childDevices` and `childAdditions` return `{"managedObject":{"id","name","self"},"self"}`, with the name of the child when it has one. The single reference read (`GET .../childAssets/{child}`) is unchanged.
- The SDK docs that say the items are references (names-types-and-docs) are tested against this shape.

### D5 User memberships and role assignments

- `POST /user/{tenant}/groups/{group}/users`, `POST /user/{tenant}/users/{user}/roles` and `POST /user/{tenant}/groups/{group}/roles` store the reference; `DELETE` of the reference removes it; the matching `GET` lists return only stored references; `GET /user/{tenant}/users/{user}/groups` returns the groups of the user.
- A duplicate assignment answers as the platform does. The live test of 8a (`TestLive_DuplicateAssignments`: assign the same role to a test user twice, add the user to a group twice, then clean up) records the status. The fake then answers the same (409 if the platform does, otherwise 201 with the existing reference). tenant-as-code used `IgnoreConflict` on these calls, which only works with a 409.
- A user created through the fake has no groups and no roles. Tests that relied on "every role for every user" are updated.

### D6 Measurement collection errors

- `POST /measurement/measurements` with the collection content type checks each item for `source.id`, `type` and `time`. The first item that lacks one fails the request with 422 and `{"error":"undefined/validationError","message":"...","bulkRequest":{"failedIndex":n}}`. Nothing is written.
- `core.NewBatchError` maps a 422 to `BatchAppliedNone` (core/batch.go:129), which matches "nothing written". Single creates keep their current validation.

## Implementation notes

- D5: the live check (run 48227870098) showed that the platform answers 201 to a role that is assigned twice (the role is kept once), and 409 to a user added twice to a group. The fake does the same. D3: the platform counts all levels (the live test passed).
- D2: the consumer endpoint accepts a token up to 5 seconds past its expiry, the leeway of the SDK, which reuses such a token. The old fake never verified tokens, so TestNotification2Offline_RejectedRenewalEndsStream relied on the invalid signature to force a renewal; it waits until the token expired now.
- D1: an alarm upsert and the delete of a single item are delivered too. A bulk request (alarm bulk update or delete, measurement delete by filter) is not. The test hooks `Notification2.Pending` and `SigningKey` are new.
- D1: a subscription name can have one subscription per source (409 only for the same name, context and source), so a queue matches a message when any subscription of its name matches. Before, only the last subscription of a name counted (found in review; test `TestFakeFidelity_Notification2_OneNameForTwoSources`).
- D5: the seeded admin has no groups either; two SDK tests that listed the groups of the current user add it to a group first (`ensureCurrentUserInGroup`).

## Risks / Trade-offs

- [The fake encodes an assumption about the platform] -> D3 and D5 are checked by a live test in the same PR; D1 follows the documented frame format the SDK parses today.
- [CLI offline tests that relied on a gap change] -> the CLI suite runs against the 8a fake before the CLI pins it; only expectations change (8a CLI).
- [Queued messages grow without a consumer] -> the queue is per subscriber and is dropped when the subscription is deleted; tests are short-lived.

## Test strategy

All in internal/pkg/fakeserver or test/c8y_api_test, offline: a Notification 2.0 subscription for alarms of a device gets a frame for an alarm created through REST, an unacknowledged message comes again after a reconnect, a subscription for another device gets nothing; a token from another server is rejected; a duplicate subscription answers 409; alarm count and list with a group source and the flags count the alarms of the child devices; a child asset reference has a name; a role assigned to a user is listed for that user only and is gone after the removal; a measurement collection with a missing `type` at position 2 gives a `*core.BatchError` with `Index` 2 and `Applied` none, and nothing is stored. The two live tests run in the PR's test-live job.
