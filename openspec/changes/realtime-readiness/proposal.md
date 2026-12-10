## Why

Round 9 closes the gap between the round 8 re-run (task 8z, 2026-12-09: five apps, 8/10 each) and 10/10. The first gap in the re-run verdict is the realtime subscription: firmware-rollout lost 3 of 10 operations on its first realtime run, because they were created after `Operations.SubscribeStream` returned but before the subscription was active. The app now needs a catch-up poll that still has a gap. alarm-escalation keeps an `IsConnected` probe because the realtime client reports no state, and still imports pkg/c8y/notification2 for the `State` values. docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover these items; the re-run and a live probe are their source.

Each item was checked on origin/v2 at 5fee4e23, and the platform behavior with a live probe (go-c8y PR #312, closed unmerged; runs https://github.com/reubenmiller/go-c8y/actions/runs/48428772312 and https://github.com/reubenmiller/go-c8y/actions/runs/48430149920).

1. **SubscribeStream returns before the subscription is active.** `subscribePatterns` sends `/meta/subscribe` and returns (api/realtime/stream.go:84-131). The acknowledgement is read only when the consumer calls `Items` (`consumeAck`, stream/stream.go:189-209). `Operations.SubscribeStream` connects, builds the stream and returns `op.OK` (operations/api.go:433-460); the other typed services and `Realtime().SubscribeStream` (api/realtime/documents.go:45-53) do the same. Live probe: `SubscribeStream` returns at about 0 ms, the platform answers `/meta/subscribe` 120 to 135 ms after the send, and events created 100 ms before the subscribe was processed were lost (9 of 10 delivered). Events created after the answer were all delivered (10 of 10).
2. **The acknowledgement is polled.** `WaitForMessage` checks every 200 ms whether the request id is gone (realtime_client.go:1389-1424, ticker at :1398), so the SDK sees the answer about 200 ms after the send even when it arrived at 130 ms.
3. **A rejected subscription is reported as a success.** The read loop logs the result of `/meta/subscribe` at Debug only (realtime_client.go:949-955) and removes the pending request whatever `successful` says (:981-985); `WaitForMessage` then delivers `c.Err()`, which is nil (:1409-1411). `Message` has no field for the `error` of a reply (:153-162). Live probe: `/operations/999999999999` and `/operations/not-an-id` got a reply without `successful: true`, and the SDK logged "Subscription acknowledged successfully". The platform accepts unknown channel names (`/probe_nosuchchannel/<id>` got `successful: true`).
4. **A resubscribe after a reconnect is not checked.** `reconnect` (realtime_client.go:805-853) calls `reactivateSubscriptions` (:1265-1286), which sends the subscriptions again and ignores the results. A stream whose channel is rejected on the new connection stays open and silent.
5. **The realtime client reports no state.** There is no callback on `realtime.ClientOptions` (realtime_client.go:346-367). The reconnect loop only logs.
6. **The Notification 2.0 `State` needs a second import.** `api/notification2` re-exports `ErrSubscriptionRejected`, `ErrClientClosed` and `Client` (api/notification2/reexport.go:9-20), not `State` and its values (notification2/notification2.go:76-89), although its package doc says it is the only import a caller needs (api/notification2/doc.go:24-27).
7. **The fake server cannot show the window.** It answers `/meta/subscribe` at once with `successful: true` and activates the channel before it answers (internal/pkg/fakeserver/handler_websocket.go:210-214), and it never rejects a channel. No offline test can see items 1 to 4.

### Corrections to the report

- The re-run asked for "a `Ready` channel on the stream, or a `SubscribeStream` that waits". The probe shows that waiting is cheap (the answer comes in about 130 ms), and that a ready channel alone would keep the silent success of item 3. This change waits (Q1).
- The roadmap said the ready signal is additive. Waiting changes when `SubscribeStream` returns and turns a rejected channel into an error, so it is a behavior change before v2.0.0.

## What Changes

- **BREAKING** (behavior, before v2.0.0): every realtime `SubscribeStream` (alarms, events, inventory, measurements, operations and `Realtime().SubscribeStream`) returns after the platform acknowledged every channel of the stream. A channel that the platform rejects makes the call fail with an error that wraps `realtime.ErrSubscriptionRejected` (a `*realtime.SubscribeError` with the channel and the error text of the reply). A dry run is unchanged. (Q1)
- **BREAKING** (signature, before v2.0.0): `realtime.NewPatternStream` returns `(*stream.Stream[T], error)` and waits like `SubscribeStream`. go-c8y-cli does not call it.
- The acknowledgement completes when the reply is read, not on a 200 ms poll; `Client.Subscribe` and `WaitForMessage` deliver the `*SubscribeError` of a rejected channel instead of nil (fix).
- After a reconnect the client waits for the acknowledgements of the channels it sends again. A stream whose channel is rejected then ends with the `*SubscribeError`.
- `realtime.ClientOptions.OnStateChange` and `Client.SetOnStateChange` report `StateConnected` (after the handshake, and after a reconnect once the channels are acknowledged again), `StateReconnecting`, `StateRejected` (the client stopped for good) and `StateClosed`. Additive.
- One state type: `stream.State` with the four values. `notification2.State`, `realtime.State` and `api/notification2.State` are aliases of it, and the three packages export the four values. Additive for callers: `notification2.State` keeps compiling.
- Fake server: a subscribe delay (the channel is active only when the answer is sent), platform-like rejection of a standard channel with an id that is not `*` and not a managed object, and a `--realtime-subscribe-delay` flag of `c8y-fakeserver`.

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `realtime-streams`: a realtime stream is active when `SubscribeStream` returns; a rejected channel is an error, also after a reconnect; the realtime client reports its state; one state type shared with Notification 2.0, reachable from api/notification2.
- `fake-server-fidelity`: realtime subscriptions are acknowledged like the platform.

## Impact

- go-c8y: pkg/c8y/api/realtime (subscribe, ack, reconnect, state), pkg/c8y/stream (`State`), pkg/c8y/notification2 and pkg/c8y/api/notification2 (aliases), the six realtime `SubscribeStream` methods, internal/pkg/fakeserver and cmd/c8y-fakeserver, docs.
- Compile cost: `NewPatternStream` gains one error return and a wait on a channel; the wait goes into the non-generic `subscribePatterns`, so each instantiation grows by a few bytes. The state callback and `stream.State` are not generic. `TestCompiledFunctionBudget` (2,093 of 2,150 functions, 317,376 of 330,000 bytes on arm64 at 5fee4e23) must not gain a function.
- go-c8y-cli v3 (origin/v3 at 5b6ecb86e) must keep the v2.59.0 behavior of `c8y alarms|events|inventory|measurements|operations subscribe`, `c8y realtime subscribe` and `subscribeAll`:
  - v2.59.0 subscribed without waiting for the answer and never read the result (pkg/c8ysubscribe/c8ysubscribe.go:39-52 at tag v2.59.0). A rejected channel printed nothing and the command ended at `--duration` with exit code 0. The CLI keeps that: it streams nothing until `--duration`, `--count` or Ctrl-C and exits 0. Failing at once would be better; it goes into docs/proposals/BREAKING_CHANGE_CANDIDATES.md as a new entry (no change now).
  - v2.59.0 installed its Ctrl-C handler right after the handshake (c8ysubscribe.go:39-48), so a Ctrl-C while the subscribe was pending printed "Stopping realtime client" and exited 0. v3 marks the stream as connected when `SubscribeStream` returns (pkg/c8ystream/realtime.go:152-158), which is now about 130 ms later; a Ctrl-C in that window would exit 130 without a message. The CLI marks the connection on `StateConnected` instead.
  - The `--verbose` log keeps the v2.59.0 lines (tests/offline/realtime/subscribe_parity.yaml:54-80): "Waiting for message: id=1" and "Received message 1" are still logged when the answer is read.
  - Requests do not change: the same frames are sent.
  - Two CLI PRs (9b CLI, 9c CLI), each pinned to its SDK PR head. The rejection mapping lands in 9b CLI: from 9b on, the acknowledgement of a rejected channel is an error, and the stream yields it from `Items` (`consumeAck`, stream/stream.go:189-209) before 9c moves it into `SubscribeStream`.

## Decisions (answered 2026-12-10)

### Q1. How does a caller know that a realtime subscription is active?

- (a) Recommended: `SubscribeStream` returns after the platform acknowledged every channel, and fails with `ErrSubscriptionRejected` for a rejected one (D2). The realtime client also gets `OnStateChange` (D4), which a caller uses to catch up after a reconnect. The common code (subscribe, then create) is right without a new call; the probe shows the wait costs about 130 ms.
- (b) `SubscribeStream` returns at once as today, and the stream gets `Ready() <-chan error`, closed after the acknowledgements with the error of a rejection. Additive, but a caller who does not read `Ready` keeps the race, and the doc has to tell every caller to wait.
- (c) As (a) without the state callback. A caller cannot tell when to catch up after a reconnect, which alarm-escalation needed.

Answer (2026-12-10): (a) Recommended. Extra: a subscribe that gets no platform answer within the timeout is `Retryable` true (a resend is safe, the subscription was not made); a rejected channel is `Retryable` false (design.md D2).

Tasks marked (Q1) follow answer (a); the options (b) and (c) are the alternatives that were not taken. With (b), task 9c.1 builds `Ready` instead of the wait, and 9c.7 (CLI) is left out, because `SubscribeStream` still returns at once; the rejection mapping of 9b.7 and 9c.6 stays. With (c), task 9b.3 is left out, and 9c.7 keeps the CLI's current `connected` marker with an explicit `ConnectContext` before `SubscribeStream`.
