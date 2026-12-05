## Context

- Checked on origin/v2 at 1118ad76; go-c8y-cli origin/v3 at 546df1ac; v2.59.0 at its tag.
- Realtime (CometD/Bayeux) lives in pkg/c8y/api/realtime: `Client` (realtime_client.go), `Hub` (hub.go), `Stream[T]` (stream.go), `SubscribeStream` for patterns and `StreamOptions` (documents.go). The typed services (alarms, events, measurements, inventory/managedobjects, operations) wrap `Client.Subscribe` and return `*realtime.Stream[realtime.StreamData[T]]` under the alias names `AlarmStream`, ...
- Notification 2.0 lives in pkg/c8y/notification2 (client, `Hub`, `Stream[T]` with `AcknowledgeMessage`) and pkg/c8y/api/notification2 (`Service.SubscribeStream(ctx, ClientOptions)`). Its client already has `done`, `closeOnce` and `Hub.Run(done)`, and its reconnect selects on `done`.
- The fake server (internal/pkg/fakeserver/handler_websocket.go, realtime_publish.go) serves the CometD handshake, subscribe, connect and publish over a websocket, so every scenario below runs offline.
- client-lifecycle PR 1a makes the realtime client lazy in `api.Client` and adds `api.Client.Close`. This change makes the realtime client itself start on first connect and stop on `Close`. PR 1a and PR 2a touch different files and can run in parallel.

## Goals / Non-Goals

**Goals:**
- `Close` never blocks, whatever the consumer does.
- A stream ends with a reason: the consumer closed it (no error), the context ended (`ctx.Err()`), or the connection failed for good (that error).
- No goroutine outlives `Close`; tests prove it under `-race`.
- One stream type and one way to read it.

**Non-Goals:**
- Overflow policies other than the default (drop oldest, fail with `ErrSlowConsumer`): additive, after v2.0.0.
- `OnReconnect` callbacks or in-band reconnect events: additive, after v2.0.0. This change documents that messages sent during a reconnect are lost.
- A `Subscribe(ctx, handler)` convenience.

## Decisions

### D1 No signal handling in the library

Delete `interrupt` and `signal.Notify` from `worker()` (realtime_client.go:741-742) and the `case <-interrupt` branch. A go/ast rule in `TestAPISurfaceRules` fails when a non-test file under `pkg/` imports `os/signal`. The examples already use `signal.NotifyContext`. The CLI has its own handler (pkg/c8ystream/realtime.go:104-105), and Go delivers a signal to every registered channel, so the CLI loses nothing.

### D2 A hub that cannot block Close

Copy the notification2 pattern and add a per-subscription `done`:

```go
type subscription struct {
	id   uint64          // unique per Subscribe call
	glob *matcher.Glob
	out  chan<- *Message
	done chan struct{}   // closed by the stream's Close, before it talks to the hub
}
```

- `hub.run(done <-chan struct{})` (unexported). Delivery: `select { case sub.out <- msg: case <-sub.done: case <-h.done: }`. A consumer that stops reading still slows the connection (the default policy keeps every message), but closing its stream releases the hub at once.
- `register` and `unregister` are sends in a `select` with `h.done`; `unregister` takes the id and removes only that subscription. `h.channels` keeps a count per pattern, and the client sends `/meta/unsubscribe` only when the count of a pattern reaches zero.
- `Stream.Close` closes `sub.done` first, then unregisters. So the order "hub blocked on this subscriber, then Close" cannot deadlock.
- `Hub`, `NewHub` and `Run` become unexported in realtime and in notification2 (0 uses in the CLI and in examples/).

Alternatives considered:
- *A goroutine and a queue per subscription.* Rejected for the default: more goroutines and an unbounded or lossy queue; a later overflow option can add it.
- *Drop messages for a full subscriber by default.* Rejected: silent loss is worse than back pressure for the CLI's use (`--count`), and it changes what today's users see.

### D3 A stream ends with a cause

- `stream.Stream[T]` holds a `cause func() error`. The realtime client passes `Client.Err`. When the message channel closes, `Items` yields `cause()` once if it is not nil, and `Err` returns it. `errors.Is(err, realtime.ErrHandshakeFailed)` and `ErrServerNoReconnect` work.
- `Items` checks the context before the channel in each step, so a cancelled caller context always yields `ctx.Err()` once (today the outcome depends on which `select` case Go picks).
- `Stream.Close` by the consumer ends `Items` without an error. `Close` uses `sync.Once`; the fields read by `Items` and written by `Close` are atomics or behind the once, so `Close` from another goroutine is race free.

CLI parity: v2.59.0 (pkg/c8ysubscribe/c8ysubscribe.go) waited on its message channel until `--duration` or Ctrl-C, and go-c8y v1 reconnected without limit, so a permanent failure never ended the command. Today's v3 ends at once with exit code 0. After this change v3 ends with the error. The CLI's runner prints it like any other command error. Open question for the user: keep the default exit code of an unknown error, or map a terminal realtime error to the exit code 100 that `realtimeConnectError` (pkg/c8ystream/realtime.go:81-92) gives a failed connect. The design proposes the mapping to 100, which needs one `errors.Is` in that function and no SDK change.

### D4 Start on connect, stop on Close, single-flight reconnect

- `realtime.NewClient` starts nothing. The first `Connect` starts `hub.run(done)` and `writeHandler`. `Close` closes `done` once and waits for both (with the existing disconnect timeout).
- `reconnect` runs under an `atomic.Bool` guard (a second caller returns at once), waits in `select { case <-time.After(...): case <-c.done: return }`, and closes the old websocket under the client mutex with a nil check.
- The README and the `SubscribeStream` godoc say that messages published during a reconnect are not delivered.

### D5 One stream type, options at subscribe time

New package `pkg/c8y/stream` (no dependency on realtime or notification2):

```go
type Options struct {
	Actions     []string // keep only these realtime actions (case-insensitive); empty keeps all
	MaxMessages int64    // end the stream after this many messages; 0 is unlimited
}

type Stream[T any] struct{ /* unexported */ }

func (s *Stream[T]) Items() iter.Seq2[T, error]
func (s *Stream[T]) Err() error
func (s *Stream[T]) Close() error
func (s *Stream[T]) Documents() iter.Seq2[jsondoc.JSONDoc, error] // op.DocumentSource
```

- `Items` and `Documents` apply the same options (today only `Documents` does).
- realtime uses `stream.Stream[realtime.StreamData[T]]`; the aliases `AlarmStream`, ... point at it. `notification2.Stream[T]` is `struct{ *stream.Stream[T]; ... }` and adds `AcknowledgeMessage`, so `MessageStream` keeps its methods. `StreamData` stays per package (the payloads differ).
- `Seq`, `Next`, `Value`, `WithOptions` and `StreamOptions.Timeout` are removed (0 uses in the CLI except `WithOptions` in pkg/c8ystream/realtime.go:49, and the CLI keeps the duration itself).
- Signatures:

  ```go
  // alarms, events, measurements, inventory/managedobjects, operations
  func (s *Service) SubscribeStream(ctx context.Context, device string, opt SubscribeStreamOptions) op.Result[*AlarmStream]
  type SubscribeStreamOptions = stream.Options

  // realtime
  func (c *Client) SubscribeStream(ctx context.Context, patterns []string, opt SubscribeStreamOptions) op.Result[*stream.Stream[StreamData[jsondoc.JSONDoc]]]

  // api/notification2
  type SubscribeStreamOptions struct {
  	ClientOptions
  	stream.Options
  }
  func (s *Service) SubscribeStream(ctx context.Context, opt SubscribeStreamOptions) op.Result[*MessageStream]
  ```

  The options type follows the `<Method>Options` name of rule R1. `TestServiceShape` keeps `Subscribe*` out of the general shape (the pattern slice is not a string identity), and a new check in it requires the last parameter of every `SubscribeStream` to be a `SubscribeStreamOptions`.
- Forwarders of the multi-pattern subscription watch the stream's own context, which `Close` cancels.

Alternatives considered:
- *Keep `WithOptions` and apply it in `Items`.* Rejected: a method that mutates a stream after it started is easy to call too late; the options belong to the subscription.
- *One exported type with `AcknowledgeMessage` for both.* Rejected: realtime has nothing to acknowledge.
- *Keep `Next`/`Value` as a secondary shape.* Rejected: three shapes today is the problem; `iter.Pull2` gives a pull form when needed.

## Risks / Trade-offs

- [Concurrency changes can add new races or leaks] -> Every scenario runs with `-race` and the goroutine leak helper of client-lifecycle PR 1a; the stalled-consumer test fails on today's code (regression proof).
- [Per-pattern unsubscribe counting changes what the server sees] -> A test checks that `/meta/unsubscribe` is sent once when the last stream on a pattern closes and not before.
- [The terminal error is new output for a CLI command] -> Open question in D3; the offline realtime suite pins the result.
- [notification2 wraps the shared type, so its stream and the realtime stream are different types] -> Same method set; the CLI handles both through `op.DocumentSource`.

## Test strategy

All offline against the fake server's CometD websocket (and a minimal `httptest` websocket where a fault is easier to inject), with `go test -race`:

- Stalled consumer: subscribe with a stream nobody reads, publish 50 messages, `Close` returns within 1 s; a second stream on another pattern keeps receiving during the stall once the first is closed.
- Same pattern twice: close one of two streams on `alarms/*`; the other still receives the next message; `/meta/unsubscribe` is sent only after the second closes.
- Terminal cause: the fake server rejects the re-handshake after a dropped connection; `Items` yields an error with `errors.Is(err, realtime.ErrHandshakeFailed)` and `Err` returns it.
- Context versus Close: 200 iterations of cancel-the-context (always `context.Canceled` once) and of `Close` from another goroutine (always a clean end).
- Reconnect: drop the websocket twice in a row, one reconnect loop runs (counted handshakes); `Close` during the back-off returns at once.
- Leaks: 50 subscribe and close cycles, then `Close` of the client, return to the goroutine baseline.
- No signal: the go/ast rule; a unit test that `worker` registers no signal channel is not needed once the import is banned.
- Options: `Items` and `Documents` with `Actions: []string{"CREATE"}` and `MaxMessages: 2` give the same sequence.
- CLI: PR 2a: pin and run `test-cli-realtime` and `test-go-offline` with no expectation change. PR 2b: the same suites after the signature change.

## Implementation notes

### PR 2a

- **The hub keeps its subscriptions behind a mutex, not behind `register` and `unregister` channels (D2).** The goroutine of `run` only delivers and closes. `add` and `remove` never wait for a delivery, so they cannot deadlock with a blocked hub, and `remove` reports whether it was the last subscription of its pattern, which is what decides the `/meta/unsubscribe`. The rest of D2 holds: each subscription has an id and a `done`, delivery selects on `sub.done` and the hub's `done`, `Stream.Close` releases the subscription before it talks to the client, and the default policy stays "wait for the consumer".
- **The shared stream core lives in `pkg/c8y/internal/streamcore` in 2a, and 2b moves it to `pkg/c8y/stream`.** Both `realtime.Stream[T]` (an alias) and `notification2.Stream[T]` (embeds it) use it, so the lifecycle fixes are written once instead of twice. Until 2b the core still has `Seq`, `Next`, `Value`, `WithOptions` and `Timeout`.
- **The core checks the caller's context itself, not only its own child context.** A sender (the forwarders of a multi-pattern stream) can close the messages because the caller's context ended before the child context of the stream knows, which made "context cancelled yields `context.Canceled` once" flaky in about one run of twenty.
- **The realtime client can be started again after `Close`.** `Close` is not terminal: the aborted connect of `ConnectContext` (a cancelled context closes the client, as before) must not leave the shared `api.Client.Realtime()` unusable. The goroutines belong to a lifecycle that the first connect starts and `Close` ends; the reconnect loop belongs to it and checks it before every connect.
- **`/meta/unsubscribe` and `Close` of the client.** `Close` closes the channels of the SDK's own streams (they end without an error) but not the channel a caller gave to `Subscribe` (v2.59.0 and the pre-release left it open, and callers close it themselves; the client closes it only when it fails for good, as before). `Close` waits for the hub, the write handler, the worker and a reconnect loop.
- **Notification 2.0 has no terminal client error.** Its client reconnects without limit until `Close`, so its stream has no cause to report; it gets the context and `Close` semantics only. `notification2.StreamData` gets `GetJSONDoc` so that the `Documents` method of the shared core yields its payloads.
- **Extra fixes in the code that was rewritten:** `WaitForMessages` could block for ever on an error, the write deadline set by a ping stayed in force for the following writes, and a reconnect left the websocket of an earlier attempt open.
- **Fake server.** `fakeserver` counts handshakes, can reject them, drops the connections and lists the `/meta/unsubscribe` patterns (`Handshakes`, `RejectHandshakes`, `DropConnections`, `Unsubscribes`). The leak helper is `internal/pkg/goroutines` of client-lifecycle PR 1a, which was merged first.

### PR 2b

- **`stream.Stream[T]` has one type parameter, and the non-generic core stays.** The 2a core was `Stream[M, T]` (raw message and value). In 2b the raw message type disappears from the public type: `stream.Config[T]` takes a `stream.Source` made by `stream.Chan(messages, transform)`, which converts each raw message to `T` before it reaches the stream. The lifecycle logic remains in an unexported non-generic `core` (the compile-cost reason of 2a), so `Stream[T]` has three one-line methods and `Items`. `pkg/c8y/stream` has no dependency on realtime or notification2.
- **The options are fields of the stream, set at construction (`Config.Options`).** `Items` and `Documents` share one `next` that applies `Actions` and counts `MaxMessages`; a stream which reaches `MaxMessages` ends without an error and is closed (the same as the end of a `Documents` loop), so reading it again yields nothing. The count belongs to the stream, not to one call.
- **`Actions` also filters Notification 2.0 streams.** `notification2.StreamData` gets `RealtimeAction()` (its `Action` field is the same notion), because the filter is on the `RealtimeAction() string` method, as for `realtime.StreamData`. Implementation note (review): the stream drops such a message before the consumer sees it, so it is never acknowledged and the server delivers it again on the next connection. The godoc of `notification2.SubscribeStreamOptions` and `notification2.NewStream` and the CHANGELOG say so; go-c8y-cli keeps its own filter in the loop and acknowledges every message.
- **`SubscribeStreamOptions` is an alias in the services, so the shape check compares types, not names.** Reflection reports the name of the aliased type (`Options`), so `TestServiceShape` accepts `stream.Options` or a struct that embeds it as the last parameter of every `SubscribeStream`. For `Notification2` the struct embeds `ClientOptions` (which has a field `Options`) and `stream.Options`; the embedded `stream.Options` is the shallower `Options`, so `SubscribeStreamOptions{ClientOptions: ..., Options: ...}` is the literal of the design, and `Actions` and `MaxMessages` are promoted.
- **`realtime.NewStream`, `notification2.NewStream` and `realtime.NewPatternStream` take the options too** (last parameter, or before the patterns), so that streams built by hand have the same options as the ones from `SubscribeStream`.
- **Removed methods are checked by reflection, not by a failing build.** `TestAPISurfaceRules_StreamsHaveNoRemovedMethods` asserts that `Seq`, `Next`, `Value` and `WithOptions` are not in the method sets of `stream.Stream`, `alarms.AlarmStream` and `notification2.MessageStream`; a build that calls one of them fails by the compiler.
