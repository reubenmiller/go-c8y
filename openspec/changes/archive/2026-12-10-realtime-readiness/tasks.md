This change is first in round 9 (openspec/config.yaml). It has three SDK PRs into `v2` (9a, 9b, 9c) and two go-c8y-cli PRs into `v3` (9b CLI, 9c CLI), each pinned to the head of its SDK PR. 9b CLI is not a check only: from 9b on, a rejected channel ends the stream with an error, which the CLI maps to the silent stream of v2.59.0. The live facts come from the probe of go-c8y PR #312 (closed), so no live check has to come first. Tasks marked (Q1) follow the answer to Q1 in proposal.md.

## 9a. Fake server: realtime acknowledgement (SDK PR 9a, size S)

- [x] 9a.1 `Realtime.SetSubscribeDelay(d)`: the answer and the activation of the channel come after `d`; a publication during the delay is not delivered (design.md D6)
- [x] 9a.2 `Realtime.RejectSubscriptions(bool)`, default on: a standard channel with an id that is not `*` and not a stored managed object gets `successful: false`, no error text, empty data; other channels are accepted (design.md D6)
- [x] 9a.3 `c8y-fakeserver --realtime-subscribe-delay` (default 0); its usage text and docs/TESTING.md say what it is for
- [x] 9a.4 Offline tests of the fake: the delay (a publication before the answer is not delivered, one after it is), the rejection rule for each standard channel, `*`, a stored id and an unknown channel name
- [x] 9a.5 Run the existing SDK realtime tests and the go-c8y-cli offline realtime suite (tests/offline/realtime) against the new fake; fix only test setup that subscribed to an id it never created. No CLI PR unless a test needs it

## 9b. Acknowledgement, state callback and one state type (SDK PR 9b, size M)

- [x] 9b.1 Waiter per pending request, completed by the read loop; no 200 ms poll; `Message.Error`; `*SubscribeError` and `ErrSubscriptionRejected`; `Client.Subscribe` and `WaitForMessage` deliver it; the log records keep their texts and levels (design.md D1)
- [x] 9b.2 `stream.State` and its four values; aliases and constants in notification2 and realtime; `api/notification2` re-exports `State` and the four values (design.md D5)
- [x] 9b.3 (Q1) `realtime.ClientOptions.OnStateChange`, `Client.SetOnStateChange`, serialized calls; `StateConnected` after the handshake and after the resubscribe answers, `StateReconnecting`, `StateRejected`, `StateClosed` (design.md D3, D4)
- [x] 9b.4 Docs: godoc of the realtime client, `ClientOptions`, `SetOnStateChange`, `stream.State`; the package docs of api/realtime and api/notification2 (one import, the state); docs/OBSERVABILITY.md (state callbacks)
- [x] 9b.5 Offline tests, with `-race`: the scenarios of "A rejected realtime subscription is an error" for `Client.Subscribe`, "The realtime client reports its connection state", "One connection state type" and "Notification 2.0 errors are reachable from the service package"; the ack completes without the poll
- [x] 9b.8 A rejected upgrade during a reconnect of the realtime, microservice notification and Notification 2.0 clients surfaces the platform status and message, not only `websocket: bad handshake`; `ErrHandshakeFailed` stays reachable (design.md D2b). Offline test: the fake server drops the websocket and answers the next upgrade with 403 and a message; the error text has both and the state is `StateRejected`; one test per client
- [x] 9b.6 `TestCompiledFunctionBudget` does not rise; the PR body gives the numbers

## 9b (CLI). Rejected channel as v2.59.0 (CLI PR 9b, size S)

- [x] 9b.7 Pin go-c8y to the 9b head; run the offline realtime and notification2 suites and wslog_test.go. `SubscribeStream` still returns at once in 9b, but the stream now yields the `*SubscribeError` of a rejected channel from `Items`, so the CLI maps it in this PR: an error for which `errors.Is(err, realtime.ErrSubscriptionRejected)` is true becomes an empty stream that ends at `--duration`, `--count` or Ctrl-C with exit code 0 (design.md D7). Offline test against the fake of 9a: `c8y operations subscribe --device <unknown id> --duration 1s` prints nothing and exits 0. docs/proposals/BREAKING_CHANGE_CANDIDATES.md: new entry "A rejected realtime channel" (today: nothing printed, exit 0 at `--duration`, as v2.59.0; proposed: fail at once with exit code 100; ways to ship: 1 and 3). The PR body says so

## 9c. SubscribeStream waits; resubscribe errors (SDK PR 9c, size M)

- [x] 9c.1 (Q1) `subscribePatterns` waits for the acks with the caller's context and the 10 s timeout, releases on error; `NewPatternStream` returns `(*stream.Stream[T], error)`; the six `SubscribeStream` methods return `op.Failed(err, retryable)` (a rejected channel false, no answer within the timeout true, a context error false); dry run unchanged (design.md D2)
- [x] 9c.2 After a reconnect, a rejected channel ends the streams of its pattern with the `*SubscribeError` through the stream cause (design.md D3)
- [x] 9c.3 Docs: godoc of every realtime `SubscribeStream` and of `NewPatternStream` (returns when active, the rejection error, the timeout); the device agent recipe in docs (subscribe, then list what is pending once, then stream; on `StateConnected` after `StateReconnecting`, list again); CHANGELOG with a migration row for `NewPatternStream`
- [x] 9c.4 Offline tests with a 150 ms subscribe delay, `-race`: the scenarios of "A realtime subscription is active when SubscribeStream returns" and the resubscribe scenario; the no-answer scenario (fake server that never answers: `Retryable` true after 10 s, or with a shortened test timeout) and the rejected-channel scenario (`Retryable` false); a live test `TestLive_RealtimeSubscribeReady` (an agent channel and an unknown id) in test/c8y_api_test that runs in the PR's test-live job
- [x] 9c.5 `TestCompiledFunctionBudget` does not rise; the PR body gives the numbers

## 9c (CLI). Keep v2.59.0 (CLI PR 9c, size S-M)

- [x] 9c.6 (go-c8y-cli#915) Pin go-c8y to the 9c head. The mapping of 9b.7 also covers the error that `SubscribeStream` returns and a rejection after a reconnect: the command streams nothing until `--duration`, `--count` or Ctrl-C and exits 0, with the v2.59.0 `--verbose` lines (design.md D7)
- [x] 9c.7 (Q1) Mark the stream as connected on `StateConnected` through `SetOnStateChange` in `Factory.ConfigureRealtime`, and end the command as a normal stop (exit 0, not the 130 of `interruptedConnect`) when `SubscribeStream` returns `context.Canceled` after a Ctrl-C on a marked connection; a Ctrl-C after the handshake prints "Stopping realtime client" and exits 0 (design.md D7)
- [x] 9c.8 Offline tests against `c8y-fakeserver --realtime-subscribe-delay 150ms`: `c8y operations subscribe --device <unknown id> --duration 1s` still prints nothing and exits 0; Ctrl-C between the handshake and the answer prints "Stopping realtime client" and exits 0; subscribe_parity.yaml passes unchanged; `--dry` unchanged
- [x] 9c.9 docs/proposals/BREAKING_CHANGE_CANDIDATES.md: the entry "A rejected realtime channel" of 9b.7 also names a rejection after a reconnect

## Close

- [x] 9c.10 All PRs above merged; archive this change
