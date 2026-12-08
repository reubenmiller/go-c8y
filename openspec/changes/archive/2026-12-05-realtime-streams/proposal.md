## Why

The REST side of the SDK paginates lazily and reports every error. The realtime side has defects a user cannot work around, confirmed in the code on origin/v2 at 1118ad76:

1. `Stream.Close` can block for ever. `Hub.Run` (pkg/c8y/api/realtime/hub.go:51-88) sends to a subscriber with a blocking `client.out <- message` (hub.go:83) in the same `select` loop that serves `unregister` (hub.go:57). `Client.Unsubscribe` sends `c.hub.unregister <- pattern` (realtime_client.go:1143). A consumer that stops reading (a `break`, an error return) while messages arrive fills its 10-slot channel, the hub blocks, and the deferred `Close` blocks on the unregister send. The same stall holds every other subscription on the connection and the websocket reader.
2. `unregister` removes every subscription with the same pattern (hub.go:58-64), so closing one stream of `Alarms("*")` silently ends a second stream on the same pattern.
3. The library takes over Ctrl-C for the whole process: `signal.Notify(interrupt, os.Interrupt)` in `worker()` (realtime_client.go:741-742), the only signal call under `pkg/`, never stopped. A program without its own handler no longer ends on Ctrl-C, and each reconnect registers another channel.
4. A fatal failure ends a stream with no error. `Client.fail` closes every subscriber channel through `closeAll` (realtime_client.go:288-303, hub.go:65-79), and `Stream.Items` treats a closed channel as "Channel closed normally" (stream.go:244-247). After a rejected re-handshake, `for m, err := range stream.Items()` simply ends and `stream.Err()` is nil.
5. Reconnect cannot be stopped. `reconnect()` (realtime_client.go:656-) loops on `<-time.After(...)` with no `done` or context check, calls `c.ws.Close()` unguarded, and is started from two places (realtime_client.go:766 and 1267), so two loops can run at once.
6. Two copies of `Stream` (pkg/c8y/api/realtime/stream.go and pkg/c8y/notification2/stream.go) with three ways to read (`Items`, `Seq`, `Next`/`Value`). `Seq` drops the error. `WithOptions` (realtime/documents.go:43-47) mutates the stream and only `Documents` honours it, so `stream.WithOptions(opts).Items()` filters nothing.
7. The multi-pattern `realtime.Client.SubscribeStream` (documents.go:105-175) starts forwarder goroutines that stop on the caller's context, not on `Stream.Close`.

notification2 already has the right lifecycle (`done` and `closeOnce`, pkg/c8y/notification2/notification2.go:100-103; `Hub.Run(done)`, hub.go:35), which this change copies. Removing `Seq`, `Next`, `Value` and `WithOptions` is breaking, so it lands before v2.0.0. Source: the assessment of 2026-12-04 (dimension iteration-concurrency, grade C+; see docs/maintainers/assessment.md) and docs/maintainers/V2_STABILIZATION_REVIEW.md §4 item 6 (realtime helpers must stop with their context).

## What Changes

- Behaviour fix: no signal handling in the SDK. Cancellation is the caller's context or `Stream.Close`.
- Behaviour fix: the realtime hub never blocks `Close`. Each subscription has an id and its own `done` channel; every hub send, register and unregister selects on the subscription's `done` and the hub's `done`; unregister removes one subscription. The default delivery policy stays "wait for the consumer" (no message is dropped), but a closed stream releases the hub at once.
- **BREAKING** `realtime.Hub`, `realtime.NewHub`, `notification2.Hub` and `notification2.NewHub` are unexported.
- Behaviour fix: a stream ends with a cause. When the realtime client fails, `Items` yields the client's error once (for example `errors.Is(err, realtime.ErrHandshakeFailed)`) and `Err` returns it. A cancelled caller context yields `ctx.Err()` once; `Stream.Close` by the consumer ends `Items` with no error. `Close` is idempotent and safe from any goroutine.
- Behaviour fix: the realtime client starts its hub and write handler on the first connect and stops them on `Close`. Reconnect is single-flight, selects on `done`, and guards the websocket. The docs say that messages sent during a reconnect are lost.
- **BREAKING** One stream type: package `pkg/c8y/stream` declares `Stream[T]` (methods `Items`, `Err`, `Close`, `Documents`) and `Options` (`Actions`, `MaxMessages`). `realtime` uses it directly; `notification2.Stream[T]` embeds it and adds `AcknowledgeMessage`. `Seq`, `Next`, `Value` and `WithOptions` are removed. `StreamOptions.Timeout` is removed (use `context.WithTimeout`).
- **BREAKING** Options are given when subscribing: `SubscribeStream(ctx, device string, opt SubscribeStreamOptions)` on alarms, events, measurements, managed objects and operations; `realtime.Client.SubscribeStream(ctx, patterns []string, opt SubscribeStreamOptions)`; `notification2.SubscribeStream(ctx, opt SubscribeStreamOptions)` with the client options and the stream options in one struct. `Items` and `Documents` both apply `Actions` and `MaxMessages`.
- Behaviour fix: the forwarders of a multi-pattern subscription stop when the stream is closed.

## Breaking list

| Old | New |
|---|---|
| `realtime.Hub`, `NewHub`, `(*Hub).Run`, `notification2.Hub`, `NewHub` | unexported |
| `realtime.Stream[T]`, `notification2.Stream[T]` (two implementations) | `stream.Stream[T]`; `notification2.Stream[T]` embeds it |
| `Stream.Seq()`, `Next()`, `Value()` | `Items()` |
| `Stream.WithOptions(realtime.StreamOptions{...})` | options passed to `SubscribeStream` |
| `realtime.StreamOptions{Actions, MaxMessages, Timeout}` | `stream.Options{Actions, MaxMessages}`; timeout through the context |
| `client.Alarms.SubscribeStream(ctx, device)` (and events, measurements, managed objects, operations) | `SubscribeStream(ctx, device, alarms.SubscribeStreamOptions{})` |
| `client.Realtime().SubscribeStream(ctx, patterns...)` | `SubscribeStream(ctx, patterns, realtime.SubscribeStreamOptions{})` |
| `client.Notification2.SubscribeStream(ctx, notification2.ClientOptions{...})` | `SubscribeStream(ctx, notification2.SubscribeStreamOptions{ClientOptions: ..., Options: ...})` |
| `Items` after a fatal client error ends without an error | yields the error |
| the SDK handles SIGINT after a realtime connect | the application does |

`AlarmStream`, `EventStream`, `MeasurementStream`, `ManagedObjectStream`, `OperationStream` and `MessageStream` keep their names (aliases of the new types).

## Capabilities

### New Capabilities
- `realtime-streams`: lifecycle and delivery of realtime and Notification 2.0 streams: no signal handling, a hub that never blocks `Close`, per-subscription removal, a terminal cause, single-flight reconnect, one stream type and one way to read it, options at subscribe time.

### Modified Capabilities
<!-- none: microservice-tenant-lifecycle "Legacy realtime helper does not leak" keeps its scenario; this change makes it hold for the client too -->

## Impact

- SDK: pkg/c8y/api/realtime (hub.go, realtime_client.go, stream.go, documents.go, dryrun.go), pkg/c8y/notification2 (hub.go, stream.go), new pkg/c8y/stream, the `SubscribeStream` methods of alarms, events, measurements, inventory/managedobjects, operations and api/notification2, examples/realtime-client-simple and examples/issue2-realtime, README (Realtime), docs/API_DESIGN.md.
- go-c8y-cli v3: PR 2a needs no change (the CLI already installs its own Ctrl-C handler in pkg/c8ystream/realtime.go:104-105 and treats a cancelled context as a normal end at :157). PR 2b changes about 2 files: pkg/c8ystream/realtime.go (`StreamOptions`, `Subscribed` and its `WithOptions` call at :49, the function types of the `Subscribe` and `SubscribePatterns` helpers, the duration that `Timeout` carried) and pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go (:121, :168). The 8 subscribe commands under pkg/cmd keep their lines, because the helpers pass the options and turn the patterns into a slice.
- No CLI request change. One visible difference: a subscribe command whose realtime connection fails for good after it was established now reports that error instead of ending with exit code 0. v2.59.0 had no such end at all: go-c8y v1 reconnected without limit, so the command waited until `--duration` or Ctrl-C. CLI PR 2a pins the SDK, runs `test-cli-realtime` to confirm that no expectation depends on the silent end, and design.md D3 lists the exit-code choice as an open question.
