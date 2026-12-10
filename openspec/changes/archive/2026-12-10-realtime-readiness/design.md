## Context

- Checked on go-c8y origin/v2 at 5fee4e23, go-c8y-cli origin/v3 at 5b6ecb86e and go-c8y-cli tag v2.59.0 (go-c8y v0.38.0).
- Live probe (go-c8y PR #312, closed unmerged; runs 48428772312 and 48430149920, test-live job), with an agent device on the CI tenant:
  - `realtime.Client.Subscribe` and `Operations.SubscribeStream` return about 0 ms after the `/meta/subscribe` frame is queued.
  - The platform answers `/meta/subscribe` 120 to 135 ms after the send.
  - The SDK ack channel fires at about 200 ms (the poll of `WaitForMessage`).
  - 10 operations created right after the return, or right after the ack: 10 of 10 reached the stream. 10 operations started 100 ms before `Subscribe`: 9 of 10. The window is real and is about the time until the platform processed the subscribe, plus HTTP latency.
  - A subscribe to `/operations/999999999999` or `/operations/not-an-id` gets a reply without `successful: true`, with empty data and no error text, in 120 to 131 ms. The SDK reports it as a success. `/probe_nosuchchannel/<id>` and `/notification/<id>` get `successful: true`. A channel without permission was not probed (the test user is an admin).
- Round 4 (realtime-streams) defined the stream lifecycle; round 8 (streams-and-microservice) added `OnStateChange` to the Notification 2.0 client and decided that the realtime callback comes later. The maintainer moved it into round 9 (goal item 1, 2026-12-10).
- The CLI pins the v2.59.0 behavior and log text of the realtime commands with tests/offline/realtime/subscribe_parity.yaml and pkg/cmdutil/wslog_test.go. It maps the SDK records to the v2.59.0 texts in pkg/cmdutil/wslog.go and logs the Debug records of the realtime client at Info (`debugAsInfo`, wslog.go:33-36, :53-54).

## Goals / Non-Goals

**Goals:**
- An event created after `SubscribeStream` returned reaches the stream.
- A channel the platform rejects is an error, on the first subscribe and after a reconnect.
- A caller can see the state of the realtime connection and catch up after a reconnect.
- One state type for both websocket clients, reachable from the service packages.
- go-c8y-cli keeps the v2.59.0 requests, output, log text and exit codes of its subscribe commands.

**Non-Goals:**
- Delivering the events which the platform published while the client reconnected (the platform does not replay them; the state callback lets a caller catch up).
- Per-subscription queues or overflow policies (docs/ROADMAP_AFTER_V2.md "Realtime").
- Back-off settings as fields of `ClientOptions` (roadmap "Realtime back-off settings").
- A ready signal for Notification 2.0: its stream reads a durable subscription, so events are kept while no consumer is connected.

## Decisions

### D1 The acknowledgement completes on the reply

- A pending request gets a waiter channel. The read loop completes it when it reads the reply with that id (realtime_client.go:981-985 today removes the entry only). `WaitForMessage` and `WaitForMessages` wait on that channel, the 10 s timeout, the end of the lifecycle and (new) nothing else. The 200 ms ticker goes.
- `Message` gets `Error string` (`json:"error,omitempty"`), the error text of a Bayeux reply.
- A `/meta/subscribe` reply without `successful: true` completes its waiter with `*SubscribeError{Channel, Message}`. `SubscribeError` wraps the new sentinel `realtime.ErrSubscriptionRejected` (`errors.Is`), and its text is `realtime: subscription to <channel> rejected` plus `: <message>` when the reply has one. The platform sends no text for an unknown id, so the channel is the useful part.
- The log records of today stay, with their texts and levels: "Waiting for message" (Debug), "Received message" with `id` when the waiter completes (Debug), "Successfully subscribed to channel" and "Failed to subscribe to channel" (Debug), "Removing message from pending requests" and "Pending messages". The CLI parity test checks the first two. A rejected subscribe is not logged at Warn: the caller gets the error.
- `Client.Subscribe` (the low-level call) keeps its signature; its channel now delivers the `*SubscribeError` of a rejection.

### D2 SubscribeStream returns when the stream is active (Q1)

- `subscribePatterns` (the non-generic part of `NewPatternStream`) waits for the acknowledgement of every pattern before it returns: `joinAcks` (stream.go:155-178) is read once, with the caller's context. On an error it releases and unsubscribes the patterns that were acknowledged, stops the forwarders and returns the error.
- `NewPatternStream` returns `(*stream.Stream[T], error)`. The six `SubscribeStream` methods return `op.Failed(err, retryable)` with that error (see below). `Retryable` follows the cause. A rejected channel (`*SubscribeError`) is `Retryable` false: it will be rejected again. A subscribe that gets no platform answer within the timeout is `Retryable` true: the subscription was not made, so a resend is safe (Round 7 Q1: `Retryable` means a safe resend). A context error is the caller's and is `Retryable` false.
- The stream gets no `Ack` any more (`stream.Config.Ack` stays for `NewStream`, which callers use with their own channel).
- A dry run (`DryRunStream`, api/realtime/dryrun.go:41) is unchanged: it does not connect, so it does not wait.
- The timeout is the 10 s wait of D1 or the caller's context, whichever ends first. The error of a timeout names the channel: `realtime: no answer to the subscription to <channel> within 10s`.
- Alternative not taken (Q1 was answered (a) on 2026-12-10): with (b), D2 is replaced by `Stream.Ready() <-chan error` (closed after the acks, with the error of a rejection), `SubscribeStream` returns at once as today, and D3 is unchanged. With (c), D4 is left out.

### D2b The platform reason of a rejected reconnect (answered 2026-12-10, task 9b.8)

- When the platform rejects the websocket upgrade of a reconnect (the realtime client, the microservice notification client and the Notification 2.0 client), the error carries the HTTP status and the message of the response body (the platform error `message`, or the first 200 bytes of a body that is not JSON), not only `websocket: bad handshake`. `ErrHandshakeFailed` stays reachable with `errors.Is`; the status and message are in the error text and in a typed field of the error. The response body is read once and closed.
- Retryable follows the status: 401, 403 and 404 end the client (`StateRejected`); 5xx and a dropped connection keep the reconnect loop.

### D3 Resubscribe after a reconnect

- `reactivateSubscriptions` (realtime_client.go:1265-1286) sends the active channels again and waits for their acknowledgements (D1). A channel that is rejected now ends every stream of that pattern with the `*SubscribeError`: the hub closes the subscribers of the pattern and records the error on the subscription, and the `Cause` of the stream (today the client's error, api/realtime/stream.go:69) returns the error of its subscription first, so `Items` yields it once (the requirement "A stream ends with its cause").
- `StateConnected` (D4) is reported after these acknowledgements, so a caller that runs a catch-up list on `StateConnected` does not miss events created after it.

### D4 Connection state of the realtime client

- `realtime.ClientOptions.OnStateChange func(state State, err error)` and `(*Client).SetOnStateChange(fn)` for the client that `api.Client.Realtime()` creates (as `SetLogger`). Set it before the first connect; a later set applies to the next event.
- `StateConnected`: after the handshake of the first connect, and after a reconnect once the channels were acknowledged again (D3). `StateReconnecting` with the cause: the connection dropped and the client will try again. `StateRejected` with the error: the client stopped for good (`ErrHandshakeFailed`, `ErrServerNoReconnect`). `StateClosed`: after `Close`.
- The calls are serialized and in order, as in the Notification 2.0 client (`emit`, notification2/notification2.go:175-199): the same queue, so a callback may call the client.
- `SubscribeStream` does not report a state: it returns its error.

### D5 One state type

- `stream.State` in pkg/c8y/stream with `StateConnected`, `StateReconnecting`, `StateRejected`, `StateClosed` and `String()` (moved from notification2/notification2.go:76-100).
- `notification2.State = stream.State` and `realtime.State = stream.State` (aliases), with the four constants declared as `StateConnected = stream.StateConnected` and so on. `api/notification2` re-exports `State` and the four values in reexport.go, as round 8 did for the errors. `microservice.NotificationOptions.OnStateChange` (pkg/microservice/notifications.go:45) keeps compiling, because the alias is the same type.
- The doc of `stream.State` says what each value means for each client (for Notification 2.0, `StateRejected` is the rejected subscription; for realtime, the rejected handshake or the advice not to reconnect).

### D6 Fake server

- `FakeServer.Realtime.SetSubscribeDelay(d)`: the answer to `/meta/subscribe` is sent after `d`, and the channel is added to the connection (handler_websocket.go:210-214) only then, so a publication during the delay is not delivered, as on the platform. The read loop of the connection does not block: the answer is sent from a timer under the write lock.
- `FakeServer.Realtime.RejectSubscriptions(reject bool)` (default true, the platform rule): a subscribe to a standard channel (`/alarms/`, `/alarmsWithChildren/`, `/events/`, `/managedobjects/`, `/measurements/`, `/operations/`) whose id is not `*` and not the id of a stored managed object gets `successful: false`, no `error` text and an empty `data`, like the platform. Any other channel is accepted, as on the platform. `false` accepts everything, for tests that subscribe before they create the object.
- `cmd/c8y-fakeserver` gets `--realtime-subscribe-delay` (default 0). The fresh-eyes test (9z) and the CLI tests run the binary with 150ms.
- The CLI tests that subscribe to an id the fake does not know must create the object first. Today the realtime tests create a device first (subscribe_parity.yaml:58), so no test is expected to change; 9a checks the CLI suite against the new fake.

### D7 go-c8y-cli keeps v2.59.0

- Rejected channel (9b CLI, extended in 9c CLI): `subscribeStream` (pkg/c8ystream/realtime.go:117-189) turns an error for which `errors.Is(err, realtime.ErrSubscriptionRejected)` is true into an empty stream that ends at `--duration`, `--count` or Ctrl-C with exit code 0 and the log lines of v2.59.0 ("Failed to subscribe to channel <channel>" with `--verbose`, from the existing Debug record). It must land with the 9b pin: in 9b the acknowledgement already carries the `*SubscribeError` (D1), and the stream yields it from `Items` (`consumeAck`), which the CLI would print as an error today. In 9c the same mapping covers the error that `SubscribeStream` returns (D2) and a rejection after a reconnect (D3). A new entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md proposes to fail at once (exit code 100, as the other terminal realtime errors).
- Ctrl-C window (9c CLI): the CLI sets `SetOnStateChange` on its realtime client (`Factory.ConfigureRealtime`) and marks the stream as connected on `StateConnected`. A Ctrl-C after the handshake prints "Stopping realtime client" and exits 0, also while `SubscribeStream` waits for the answer. Marking is not enough: the Ctrl-C then cancels the context of `SubscribeStream`, which returns `context.Canceled`, and `subscribeStream` maps that error to exit code 130 today (`interruptedConnect`, pkg/c8ystream/realtime.go:107-115). When the connection was marked, it ends the command as a normal stop instead (no output, exit code 0).
- `--dry`: unchanged (no connection).
- Log: the parity test of today passes unchanged; the `drop` list of `NewRealtimeLogHandler` (wslog.go:53) needs no new entry because a rejection is not logged at Warn (D1).

## Risks / Trade-offs

- [A caller subscribed to many channels waits longer] -> one round trip (about 130 ms on the platform) per `SubscribeStream`, the acks of several patterns are awaited together.
- [A channel accepted by the platform today becomes an error] -> only replies without `successful: true` fail, which the platform sends for ids that do not exist; unknown channel names are still accepted. The error names the channel.
- [A stream ends after a reconnect where it used to stay open] -> the old stream was silent forever; the error says why. The CLI keeps the silent stream (D7).
- [Unpermitted channels were not probed] -> the rule of D1 is the reply, whatever the reason; 9c adds a live test that subscribes to an unknown id and to a valid id, in the PR's test-live job.

## Compile cost

`subscribePatterns` is not generic; the wait goes there. `NewPatternStream` gets one error return; each of its six instantiations (five typed services and `Realtime().SubscribeStream`) grows by a few bytes and no function is added. `stream.State` and the callback are not generic. `TestCompiledFunctionBudget` stays at or under 2,093 functions and under 330,000 bytes (arm64); each PR body gives both numbers.

## Test strategy

Offline, against the fake server of 9a, with `-race`: one test per scenario of the spec deltas. A subscribe delay of 150 ms: an operation created right after `SubscribeStream` returns is delivered (it is lost today); `SubscribeStream` takes at least the delay; a rejected id fails with `ErrSubscriptionRejected` and leaves no goroutine; a multi-pattern stream with one rejected pattern fails and unsubscribes the other; a drop and reconnect reports `StateConnected`, `StateReconnecting`, `StateConnected` and the second `StateConnected` comes after the resubscribe answers; a resubscribe that the fake rejects (the object was deleted) ends the stream with the `*SubscribeError`; `Close` during a reconnect reports `StateClosed`; the poll is gone (the ack completes in less than 50 ms with no delay). The live test of 9c subscribes to an agent and to an unknown id in the PR's test-live job.

## Implementation notes

### 9b

- The waiter is a `*call` registered in `pendingRequests` before the message is sent (`sendCall`), not after the write handler took it. A reply that the read loop reads before the caller starts to wait is then not lost, and the caller keeps the result through the handle. `WaitForMessage(id)` looks the call up; an id that is not pending gives the error of the client (as the poll did).
- A reconnect completes every pending call with nil (the poll saw the removed entries as done). A subscription that was pending is sent again after the reconnect, and a rejection then is the business of 9c (D3).
- A rejected subscribe removes its subscription from the hub, so the next reconnect does not send it again.
- The state callback of the realtime client runs in a goroutine of its own (`statequeue.Queue` with async delivery), not in the goroutine of the read loop or of the reconnect loop: a callback that calls `Close` would wait for that goroutine. Notification 2.0 keeps its synchronous delivery and shares the queue (`pkg/c8y/internal/statequeue`). `StateClosed` is not reported after `StateRejected`, as in the Notification 2.0 client. One lock (`stateMu`) makes the check that the client still runs and the report one step, and `Close` reports `StateClosed` under it: no state follows `StateClosed`, and a client that stops and is closed at the same time reports exactly one of `StateRejected` and `StateClosed`.
- D2b: the realtime client stops on a refused reconnect upgrade for 401, 403 and 404 only (the design list). The Notification 2.0 client keeps its rule (a 4xx other than 408 and 429), which is older. The text of the error of a first connect is unchanged (the CLI keeps its v2.59.0 text); only the typed fields `ConnectError.StatusCode` and `ConnectError.Message` are new there. `wsdial.UpgradeFailure` reads the status and the message once for both clients.

### 9c

- `subscribePatterns` waits through the acknowledgement channels that `subscribe` already returns (they carry the `*SubscribeError`, the reply timeout and the end of the client), with the caller's context. The call failed by timeout has the typed error `noAnswerError` (text `realtime: no answer to the subscription to <channel> within 10s`); `realtime.SubscribeRetryable(err)` is true for it and only for it. It is a function, not a field of the error, so the six `SubscribeStream` methods share one non-generic call and add no generic function (compile budget unchanged: 2101 functions).
- The reply timeout is a field of the client (`replyTimeout`, 10 s) instead of a package variable, so a test can shorten it without a data race.
- A rejection after a reconnect is delivered by `hub.reject` to the goroutine of `run`, the only one that sends to the channels of the subscriptions: it records the error on the subscription, removes it and closes its channel. The channel of a caller (`Client.Subscribe`) is only removed, never closed, because a caller may share it between subscriptions. The stream reads the error through its `Cause`. For a stream of several patterns, a forwarder that ends stops the others (`stopForwarding`), so the whole stream ends with the error of the rejected pattern.
- `reactivateSubscriptions` sends every subscribe and starts the wait of each answer before it reads them, so `StateConnected` still comes after the last answer, and a platform which answers none of them delays the reconnect by one reply timeout, not one per channel (review fix, test `TestReconnect_UnansweredResubscribesWaitOneTimeout`).
