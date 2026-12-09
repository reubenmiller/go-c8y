## Why

The round 8 usability test (2026-12-09) found that a microservice built on the SDK cannot tell when its Notification 2.0 subscription is gone, and that the stream errors are hard to reach. alarm-escalation (agent 7, adjusted 6) spent most of its friction here. Each item was checked again on origin/v2 at bb8bc46b. docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover these items; the usability test is their source.

1. **`microservice.SubscribeNotifications` hides every stream error and never ends.** The loop breaks on a stream error without logging it (pkg/microservice/notifications.go:60-63), reconnects with back-off, and returns nil in every case (:69-82). After the subscription is deleted, the token request fails with 404 on every try, the warning repeats, and the call never returns. The helper does not create the subscription; `SubscribeStream` only creates a token (api/notification2/api.go:595-610). The main spec "Per-tenant Notification 2.0 subscription" says the helper "SHALL create the Notification 2.0 subscription and token". The code does not; this change makes them agree.
2. **The terminal error is in another package.** `ErrSubscriptionRejected` and `ErrClientClosed` live in pkg/c8y/notification2 (notification2.go:120, :134), but the service, its options and `StreamClient` are in pkg/c8y/api/notification2. alarm-escalation had to import both packages with an alias to check one error. go-c8y-cli does the same (pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go:25, :201).
3. **A caller cannot see the connection state.** The client reconnects on its own (`reconnect`, notification2.go:477) and reports nothing; alarm-escalation polled `Client.Err()` in a goroutine to show "reconnecting" on its health endpoint.
4. **The microservice health endpoint is always UP.** `HealthHandler` writes `{"status":"UP"}` with 200 (pkg/microservice/monitoring.go:41-47) and has no hook, so a service whose subscription is gone still reports UP.
5. **The two `StreamData` types look unrelated.** `realtime.StreamData` and `notification2.StreamData` both have `RealtimeAction()` and `GetJSONDoc()` (api/realtime/documents.go:14, :26; notification2/stream.go:27, :31), but no doc says so, so alarm-escalation wrote two handlers.

### Corrections to the report

- "Merge the two StreamData types" stays dropped (round 7, docs/ROADMAP_AFTER_V2.md "Renaming realtime.StreamData or notification2.StreamData"). Both already satisfy one small interface; the docs show it (item 5).
- "Close during reconnect races" was not run with `-race` by the agent. This change adds the test; no fix is planned unless it fails.
- The first-connect error text of Notification 2.0 is not changed: go-c8y-cli pins it to v2.59.0 (exit code 100 for terminal errors, round 5).
- The realtime (CometD) client gets no state callback in this change; it stays on docs/ROADMAP_AFTER_V2.md ("Realtime OnReconnect"). The Notification 2.0 callback is pulled forward because the test showed a microservice needs it for its health, which is a before-v2 shape question for `SubscribeNotifications`.

## What Changes

- pkg/c8y/api/notification2 re-exports `ErrSubscriptionRejected`, `ErrClientClosed` (as `var X = notification2.X`, so `errors.Is` matches either name) and `type Client = notification2.Client`. Additive.
- `notification2.ConnectionOptions.OnStateChange func(State, error)` with the states `StateConnected`, `StateReconnecting`, `StateRejected` and `StateClosed`. Additive.
- **BREAKING** (before v2.0.0): `Microservice.SubscribeNotifications(ctx, tenant, opts NotificationOptions, handler)`. `NotificationOptions` holds the `ClientOptions` of today, an optional `Subscription *notification2api.CreateOptions` (created as the tenant's service user before the first connect and again after a rejection, with `IgnoreConflict`) and `OnStateChange`. The helper logs every stream error, and returns an error that wraps `ErrSubscriptionRejected` when the subscription is rejected and `Subscription` is nil. It returns nil only when `ctx` ends.
- `Microservice.AddHealthCheck(name string, check func(context.Context) error)`. `HealthHandler` runs the checks and answers 503 with `{"status":"DOWN","details":{name: error}}` when one fails. Additive.
- Docs: the package doc of api/notification2 and api/realtime shows the shared message interface; docs/MICROSERVICE_TENANT_CONTEXT.md and the microservice package doc shows a health check fed by `OnStateChange`, with the warning that a platform liveness probe restarts a service whose `/health` is DOWN.

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `realtime-streams`: the Notification 2.0 errors and client type are reachable from api/notification2; the client reports its connection state.
- `microservice-tenant-lifecycle`: the per-tenant subscription helper creates the subscription when asked, reports a rejection and logs stream errors; health checks.

## Impact

- go-c8y: pkg/c8y/notification2 (state callback), pkg/c8y/api/notification2 (re-exports, docs), pkg/microservice (SubscribeNotifications, NotificationOptions, AddHealthCheck, HealthHandler), the realtime package doc, tests.
- Compile cost: no generic instantiation. Four exported names, a callback field and one method; pkg/microservice is not reachable from `api.Client`, so `TestCompiledFunctionBudget` should not move.
- go-c8y-cli v3: does not import pkg/microservice. Its one use of `notification2.ErrSubscriptionRejected` keeps compiling (the old name stays). No CLI request or output changes. A CLI check only (8f CLI): pin, build, run the offline notification2 tests; no PR unless something breaks. No entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md.
- Microservice authors: one call site of `SubscribeNotifications` changes (`opts` becomes `NotificationOptions{ClientOptions: opts}`). Release note.
