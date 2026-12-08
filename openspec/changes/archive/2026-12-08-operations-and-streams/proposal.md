## Why

The main device-management flows are: create an operation and wait for the device, count things, get or create a group by name, and receive Notification 2.0 messages until the subscription ends. Today each one needs a hand-written loop, a `pageSize=1` request, a lookup and a create, or a stream that never ends when the platform rejects the subscription. go-c8y-cli had to write its own `c8ywait` package and copy the SDK's Notification 2.0 wiring. The round 7 assessment of origin/v2 at 6d290d0f (2026-12-08, the iteration-realtime and testability-ops dimensions) found these gaps; docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover them, and docs/ROADMAP_AFTER_V2.md lists the first three as after v2.0.0 ("Waiting for an operation", "Count", "Small helpers"). This change pulls them into v2.0.0 as the maintainer answered Q4 with (a) on 2026-12-08. Every item is additive except one behavior fix (item 4), which is marked as breaking because a stream that ran forever now ends.

1. **No way to wait for an operation.** `operations.Service` has `Create`, `Get`, `Update` and `SubscribeStream` (operations/api.go:142-435) and no `Wait`. A caller writes a poll loop with its own back-off and its own idea of a terminal status. The CLI has one in pkg/c8ywait.
2. **Count exists for two resources only.** `alarms.Count` (alarms/api_manual.go:15, `GET /alarm/alarms/count`) and `managedobjects.Count` (inventory/managedobjects/service.go:455) exist. Events, measurements and operations have no count endpoint in the OAS (docs/c8y-oas.yml has only `/alarm/alarms/count`), so a caller sends `pageSize=1&withTotalPages=true` and reads `statistics.totalPages`. The four `c8y ... assert count` commands of the CLI do exactly that (pkg/c8ywait/checks.go:250).
3. **GetOrCreate stops at devices.** `managedobjects.GetOrCreate` (get_or_create.go:46) and `devices.GetOrCreate` (devices/api.go:241, which adds `c8y_IsDevice`) exist. `agents`, `devicegroups`, `deviceprofiles` and `smartgroups` have `Create`, `Get` and a scoped resolver, but no `GetOrCreate`. docs/API_DESIGN.md:585 says the whole inventory family has get-or-create and upsert, which is not true.
4. **A rejected Notification 2.0 subscription hangs.** After a drop, `notification2.Client.reconnect` (notification2.go:412-438) loops until the client is closed, whatever the error: a deleted subscription (the token renewal fails with a 4xx) or a rejected websocket upgrade retries forever with a back-off. The stream of `SubscribeStream` (api/notification2/api.go:548-600) has no `Cause` (stream.go:86-103), so `Items` never yields an error. The realtime client has a terminal state (`Err()`, realtime_client.go:315); Notification 2.0 has only `ErrMissingDialer` and `ErrClientClosed`. go-c8y v0.38.0, used by go-c8y-cli v2.59.0, had the same endless loop.
5. **The CLI copies the stream wiring.** go-c8y-cli connects the Notification 2.0 client with its own connector (TLS, proxy, handshake timeout) and then copies the forwarder of `SubscribeStream` (subscribe.manual.go:269-304, about 35 lines), because `SubscribeStream` creates and connects the client itself.

### Corrections to the assessment

- The synthesis asked for `GetOrCreate` and `Upsert` on the four services, "wrapping managedobjects". `managedobjects` and `devices` have no `Upsert` (checked: the only `Upsert` methods are in alarms, the repository services, smartresttemplates, the certificate authority and dtm). This change adds `GetOrCreate` only; an inventory `Upsert` is after v2.0.0, and docs/API_DESIGN.md:585 is corrected.
- Wrapping `managedobjects.GetOrCreate` would look a name up across the whole inventory (it filters by name and `opt.Type` only, get_or_create.go:66-69): `agents.GetOrCreate(ctx, "name:dev01", ...)` would return a device group named dev01. The four services use their own scoped resolver for the lookup instead (`lookup.Scoped`, which adds the marker fragment of the family) and `Create` with the family defaults.
- The synthesis said the CLI dry run does not connect and that `StreamClient` must honor that. It does connect: subscribe.manual.go:224-226 and docs/proposals/BREAKING_CHANGE_CANDIDATES.md (websocket commands) say that `--dry` shows the token requests and then connects, as v2.59.0 did. So `StreamClient` takes a client the caller has created and connected, and has no dry-run logic of its own.
- The synthesis proposed a terminal state after "N failed renewals or connects over 10 minutes". A counter would still end a stream during a long platform restart, and it is a second knob. This change ends the stream only on a definite rejection: a websocket upgrade answered with a 4xx status, or a token renewal that fails with a 4xx response other than 408 and 429 (the subscription or the user is gone). A network error, a certificate error, a timeout or a 5xx keeps retrying as today; `core.IsTemporary` is not used for this, because it calls a certificate error permanent and that should not end a stream that ran before.
- `Count` takes `CountOptions`, an alias of `ListOptions` (R1: `<Method>Options`), not `ListOptions` itself. `managedobjects.Count(ctx, ListOptions)` stays as it is (renaming it is listed as not taken).

## What Changes

- `operations.Service.Wait(ctx, id string, opt WaitOptions) op.Result[jsonmodels.Operation]`, with `WaitOptions{Status []types.OperationStatus, Interval, MaxInterval time.Duration}`, `*operations.WaitError` and `operations.ErrFailed`; `types.OperationStatus.IsTerminal()`. (Q4)
- `Count(ctx, opt CountOptions) op.Result[int64]` for events, measurements and operations, with `type CountOptions = ListOptions`, sent as `pageSize=1&withTotalPages=true`. A response without `statistics.totalPages` is an error. (Q4)
- `GetOrCreate(ctx, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject]` for agents, devicegroups, deviceprofiles and smartgroups, with the scoped lookup and the defaults of `Create`. docs/API_DESIGN.md:585 says which services have get-or-create and that none of the inventory family has `Upsert` yet. (Q4)
- **BREAKING** (behavior, before v2.0.0): notification2: `Client.Err()` and `Client.Done()`; a definite rejection sets `ErrSubscriptionRejected` (wrapping the status or the renewal error), stops the reconnect loop and closes the client's goroutines. `SubscribeStream` passes `Cause: client.Err` and stops forwarding when the client is done, so `Items` yields the error once. This is a behavior fix: a stream that hung forever now ends with an error. (Q4)
- `api/notification2.StreamClient(ctx, client *notification2.Client, opt stream.Options) *MessageStream`, a package function that streams a client the caller has connected; `SubscribeStream` uses it. (Q4)
- Docs: a "device agent" section in the operations package doc (subscribe first, then list PENDING, dedupe by id, report the result with a context that outlives the cancel, `Wait` for the caller side), and examples/device-agent follows it. (Q4)
- go-c8y-cli: `notification2 subscriptions subscribe` uses `StreamClient` and maps `ErrSubscriptionRejected` to exit code 100 (the round 5 answer for terminal realtime errors). The other commands keep their requests; adopting `Wait` and `Count` in pkg/c8ywait is optional and only if the dry-run output stays the same.

## Capabilities

### New Capabilities

- `operation-wait`: waiting for an operation to reach a status.

### Modified Capabilities

- `service-shape`: `Count` for events, measurements and operations; `GetOrCreate` for the four inventory services.
- `realtime-streams`: a rejected Notification 2.0 subscription ends the stream with an error; a connected client can be streamed.

## Impact

- go-c8y: operations (Wait, Count), events and measurements (Count), types (`IsTerminal`), agents, devicegroups, deviceprofiles, smartgroups and internal/lookup (`Family.GetOrCreate`), pkg/c8y/notification2 (terminal state) and api/notification2 (`StreamClient`). No method or type is renamed or removed.
- Compile cost: `Wait` and `Count` return `op.Result[jsonmodels.Operation]` and `op.Result[int64]`, which exist; the poll loop is a non-generic internal function. `GetOrCreate` returns `op.Result[jsonmodels.ManagedObject]`, which the four services already use. `StreamClient` returns the existing `MessageStream`. `TestCompiledFunctionBudget` must not change.
- go-c8y-cli v3: one PR (7f) in subscribe.manual.go, about 35 lines removed and 5 added; no other forced change.
- Behavior: Notification 2.0 streams end with an error after a definite rejection. v2.59.0 retried forever; the CLI change is recorded in docs/proposals/BREAKING_CHANGE_CANDIDATES.md.

## Open questions for the maintainer

### Q4. Which additive items go into v2.0.0?

The items of this change and of docs-testing-and-auth are additive. They can ship in v2.0.0 or in a v2 minor release.

- (a) Recommended: pull in `Operations.Wait`, `Count` for events, measurements and operations, `GetOrCreate` for the four inventory services, the Notification 2.0 terminal error with `StreamClient`, the auth constructors with their examples, docs/TESTING.md, docs/OBSERVABILITY.md with `RequestTemplateFromContext`, and the loopback log change. Leave for v2.x: realtime overflow policies and `OnReconnect`, `MaxPages` and `First`, the missing query parameters, the `ListAll` twins, `ErrNotJSON`, generated accessors, `Upsert` for the inventory family and the public `c8ytest` package (already decided). These items decide the first impression and the main device-management flow, none adds a generic instantiation, and the CLI needs no forced change except the 7f wiring.
- (b) As (a), plus realtime overflow policies, `OnReconnect` and the paging controls. Each is size M; the round 7 check found them of low impact for single-stream users and for the CLI, and they can ship in a minor release.
- (c) Docs only in v2.0.0 (TESTING.md and the auth examples); every feature, including the Notification 2.0 terminal error, after v2.0.0.

Answer (2026-12-08): (a) Recommended. Tasks marked (Q4) in this change and in docs-testing-and-auth follow this answer. With (b) a further change is written for the extra items. With (c) the tasks marked (Q4) move to docs/ROADMAP_AFTER_V2.md; what stays is said at the top of each tasks.md (here: the device-agent docs of 7e.5 without the `Wait` Example; in docs-testing-and-auth: TESTING.md and the two example programs).
