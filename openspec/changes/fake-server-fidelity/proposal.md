## Why

On 2026-12-09 five agents new to the SDK built realistic apps (fleet-health, firmware-rollout, alarm-escalation, measurement-etl, tenant-as-code) against the local fake server, and a reviewer verified their friction (the round 8 usability test; the source of all four round 8 changes). The fake server hid SDK bugs and blocked realistic tests in five places. docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover the fake server. This change fixes those gaps first, so the SDK fixes of the other round 8 changes and the re-run of the five apps can be tested offline. The order of the time series (the gap that hid the keyset bug) is fixed in paging-and-composite-correctness, in the same PR as the keyset fix, because the old keyset fails against the new order.

Verified on origin/v2 at bb8bc46b with throwaway offline probes (deleted afterwards):

1. **Notification 2.0 never delivers.** The fake accepts the subscription, the token and the websocket upgrade, but a created alarm sends no frame. Only the test helper `Notification2Connection.PushMessage` (internal/pkg/fakeserver/handler_websocket.go:262) writes a frame. Tokens are signed with the literal `dummy-sig` (handler_misc.go:47), so every connect logs "Token is invalid". A second subscription with the same name answers 201 (handler_misc.go:287-288), so alarm-escalation ended with five identical subscriptions.
2. **withSourceAssets and withSourceDevices are ignored.** A probe with a group, one child device and one MAJOR alarm on the device: `Alarms.Count` and `Alarms.List` with the group as source and both flags gave 0. fleet-health and alarm-escalation logged the mismatch.
3. **Child references carry no name.** `ChildAssets.ListAll` items are `{"id":"10114","self":"..."}` (probe). The platform adds the name. The items are references on the platform too, so the conclusion of fleet-health holds, but the fake differs in detail.
4. **User group memberships and roles are not stored.** `GET /user/{tenant}/users/{id}/roles` and `/groups/{id}/roles` return every role (handler_user.go:207-216, 407-414), and an assignment is not stored. tenant-as-code could not test its assignments, and its prune would have deleted 88 role assignments.
5. **Measurement collections are never rejected.** The fake accepts every body, also an empty list, with 201. measurement-etl wrote a 100-line middleware to get a `core.BatchError`. The CreateMany docs of names-types-and-docs need an offline test of the batch error.

### Corrections to the report

- "Realtime operations channel silent" (firmware-rollout) was not reproduced. In-process, `Operations.SubscribeStream(ctx, "*", ...)` followed by `Operations.Create` yields a CREATE message on `/operations/<id>` (probe). The c8y-fakeserver binary runs the same package (cmd/c8y-fakeserver/main.go:32). The app's probe likely created no operation in its window. No fix; the re-run of firmware-rollout (task 8z.1 in names-types-and-docs) checks it against the binary.
- "Groups byName path differs" is a guessed curl path, not an SDK gap. Dropped.
- Measurement indexing for large lists and aggregated series values are test infrastructure with no SDK bug behind them. They move to docs/ROADMAP_AFTER_V2.md.

## What Changes

All of it is test infrastructure in internal/pkg/fakeserver (and so in the c8y-fakeserver binary). No exported Go API changes.

- Notification 2.0: deliver a frame to every connected consumer whose subscription matches a created, updated or deleted alarm, event, measurement, operation or managed object; keep unacknowledged messages for the subscriber and deliver them on the next connect; sign tokens with HS256 and a key per server; answer 409 to a second subscription with the same name, context and source.
- Alarms and events: `withSourceAssets` and `withSourceDevices` include the items of the child assets and child devices of the source, on list and count.
- Child references (`childAssets`, `childDevices`, `childAdditions`) carry `id`, `name` and `self`.
- Users and groups: memberships and role assignments are stored, the reference lists return only what is assigned, a duplicate assignment answers as the platform does (checked by a live test first), and a removal deletes the assignment.
- Measurement collections: an item without `source.id`, `type` or `time` fails the request with 422 and `{"error":"undefined/validationError","message":...,"bulkRequest":{"failedIndex":n}}`; nothing is written.
- docs/maintainers/FAKESERVER_COVERAGE.md lists each behavior.

## Capabilities

### New Capabilities

- `fake-server-fidelity`: what the fake server does like the platform, so offline tests of the SDK, the CLI and user apps see the platform's behavior.

### Modified Capabilities

<!-- none -->

## Impact

- go-c8y: internal/pkg/fakeserver only (handler_websocket.go, handler_misc.go, handler_alarm.go, handler_event.go, handler_inventory.go, handler_user.go, handler_measurement.go, store.go), its tests, docs/maintainers/FAKESERVER_COVERAGE.md. One live test (the depth of withSourceAssets and the answer to a duplicate assignment) runs in the PR's test-live job.
- Compile cost: none (internal package, not reachable from `api.Client`).
- go-c8y-cli v3: its offline suite runs the c8y-fakeserver binary of the pinned SDK (tests/run-offline.sh:39). A CLI test which relied on a gap above (all roles for every user, a child reference without a name, 201 for a duplicate subscription) changes its expectation when the CLI pins a later SDK. That is a test change, not a CLI behavior change. If one breaks, it gets a test-only CLI PR (8a CLI).
- Lands first in round 8 (PR 8a).
