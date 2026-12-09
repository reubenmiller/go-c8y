## Context

- Checked on go-c8y origin/v2 at bb8bc46b and go-c8y-cli origin/v3 at 6a2680022.
- Round 7 added the terminal Notification 2.0 error (`ErrSubscriptionRejected`, realtime-streams "A rejected Notification 2.0 subscription ends the stream") and `StreamClient`. Round 5 decided that go-c8y-cli exits with 100 on a terminal realtime error.
- The fake server delivers Notification 2.0 messages after fake-server-fidelity (PR 8a), which the tests of this change need.

## Goals / Non-Goals

**Goals:**
- One import for the Notification 2.0 service, its client type and its errors.
- A microservice can create its subscription, see when it is lost, and report it on `/health`.

**Non-Goals:**
- A state callback for the realtime (CometD) client (after v2.0.0).
- Merging `realtime.StreamData` and `notification2.StreamData` (dropped in round 7).
- Changing the error text of the first connect (CLI parity).

## Decisions

### D1 Re-exports in api/notification2

- `var ErrSubscriptionRejected = notification2.ErrSubscriptionRejected`, `var ErrClientClosed = notification2.ErrClientClosed`, `type Client = notification2.Client`, each with a doc comment that names the original.
- They are the same values, so `errors.Is(err, notification2api.ErrSubscriptionRejected)` and the old name both match. The old names stay (the CLI uses them).
- This is not a shim: the low-level package keeps its own API, and api/notification2 is the package most callers use.
- Confirmed by the maintainer (2026-12-09): the re-exports are accepted as one import path, not a shim.

### D2 Connection state

- `type State int` with `StateConnected`, `StateReconnecting`, `StateRejected`, `StateClosed` and a `String` method, in pkg/c8y/notification2.
- `ConnectionOptions.OnStateChange func(state State, err error)` is called from the client's own goroutine: `StateConnected` after each successful upgrade, `StateReconnecting` with the cause when the connection drops and the client will try again, `StateRejected` with the error that wraps `ErrSubscriptionRejected`, `StateClosed` after `Close`. The doc says to return quickly; a slow callback delays the reconnect, not the messages already read.
- A nil callback costs nothing.

### D3 SubscribeNotifications

```go
type NotificationOptions struct {
    notification2api.ClientOptions
    // Subscription, when set, is created as the tenant's service user before
    // the first connect and again after a rejection. A 409 is not an error.
    Subscription *notification2api.CreateOptions
    // OnStateChange gets the state of the connection of this tenant.
    OnStateChange func(tenant string, state notification2.State, err error)
}
```

- The loop logs every stream error at Warn with the tenant.
- A rejection (an error that wraps `ErrSubscriptionRejected` from the stream, or a token request that fails with 404) ends the call with that error when `Subscription` is nil. When `Subscription` is set, the helper creates it again (with `IgnoreConflict`) and reconnects; a failed create ends the call with that error.
- A cancelled `ctx` ends the call with nil, as today. No goroutine stays (goleak check).
- `OnStateChange` is wired to the client's callback and also gets `StateRejected` before the call returns.
- The spec requirement "Per-tenant Notification 2.0 subscription" is restated to match: the helper creates the token always and the subscription only when `Subscription` is set.

### D4 Health checks

- `func (m *Microservice) AddHealthCheck(name string, check func(ctx context.Context) error)`. Checks run in the order added, each with the request context and a 5 s timeout.
- `HealthHandler` answers 200 `{"status":"UP"}` when all pass (the body of today), and 503 `{"status":"DOWN","details":{"<name>":"<error text>"}}` when one fails.
- The doc warns: the platform restarts a microservice whose liveness probe fails, so a check that fails while the platform is down can cause restarts. The example uses a check that fails only on `StateRejected`.

### D5 Shared message interface (docs)

- The package docs of api/notification2 and api/realtime show `type message interface { RealtimeAction() string; GetJSONDoc() jsondoc.JSONDoc }` and one handler for both streams. No new exported type.

## Risks / Trade-offs

- [Callers of `SubscribeNotifications` must change] -> one call site each; before v2.0.0; release note.
- [A health check makes the platform restart the service] -> the doc says when to use it; no check is added by default.
- [Callback on the client goroutine] -> documented; the test checks that a slow callback does not lose messages.

## Implementation note (PR 8f)

- The callback of the client is serialized with a queue (`Client.emit`): the goroutine that finds no emitter running delivers the events in order. Callbacks never run at the same time, and a callback may call `Close` without a deadlock. The test strategy asked for no more; this is the smallest way to keep the order when the reader, the reconnect loop and `Close` all report.
- `StateClosed` is not reported after a rejection (the client closes itself then and has reported `StateRejected`), only after a `Close` by the caller.
- `NotificationOptions.Options.Subscription` defaults to `Subscription.Subscription`, so one name is enough when the helper creates the subscription.
- The fake server does not refuse a token or an upgrade for a deleted subscription. The tests delete the subscription through the REST API and refuse the consumer with `FailUpgrades` (403) or `FailTokens` (404), which is what the platform answers.
- The helper reports `StateRejected` itself when the failure came before a client existed (a token request refused with 404, or a first upgrade refused); when the client reported it, the helper does not report it twice.
- After a rejection with `Subscription` set, the helper waits its reconnect back-off before creating the subscription again, so a platform that keeps refusing is not hit in a tight loop.
- Review fix: the client reports `StateRejected` before it closes itself, not after. Before, the stream (and the helper) could end before the callback ran, so the helper reported `StateRejected` a second time, at the same time as the client, or returned before the callback had run (D3 says it gets the state before the call returns). The helper now sends its own report and the reports of the client through one mutex, which also keeps `StateRejected` to one call per round. The offline tests use a slow callback and fail without the fix.

## Test strategy

Offline against the fake server of PR 8a: `errors.Is` with both names; the state sequence connected, reconnecting, connected after a dropped websocket, and rejected after the subscription is deleted; `SubscribeNotifications` with `Subscription` creates it once (409 ignored on the second run), delivers a message from a created alarm, recreates it after a delete; without `Subscription` it returns an error that wraps `ErrSubscriptionRejected`; a cancel returns nil with no goroutine left; `HealthHandler` with a failing check gives 503 and the details. `Close` during a reconnect under `go test -race`.
