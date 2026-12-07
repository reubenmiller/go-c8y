# realtime-streams Specification

## Purpose
How realtime and Notification 2.0 streams start, deliver and end: no signal handling in the SDK, a hub that never blocks `Close`, removal of one subscription at a time, a terminal cause, a client that owns its goroutines, one `stream.Stream[T]` read with `Items`, and the options given when subscribing.
## Requirements
### Requirement: The SDK does not handle process signals
No non-test file under `pkg/` SHALL import `os/signal`. Ending a subscription SHALL be done by the caller's context or by `Close`.

#### Scenario: Import check
- **WHEN** `TestAPISurfaceRules` scans the non-test files under `pkg/`
- **THEN** it fails if one of them imports `os/signal`

### Requirement: Close never waits for the consumer
Closing a realtime or Notification 2.0 stream SHALL return without waiting for any consumer to read, and SHALL release the dispatcher if it is waiting to deliver to that stream.

#### Scenario: Consumer stopped reading
- **WHEN** a caller subscribes with `client.Alarms.SubscribeStream(ctx, "*", alarms.SubscribeStreamOptions{})`, reads no message, the fake server publishes 50 alarms, and the caller calls `Close`
- **THEN** `Close` returns within one second and a second stream on `events/*` receives the next published event

### Requirement: Closing a stream removes only that stream
Each subscription SHALL have its own identity. Closing one stream SHALL NOT end another stream on the same channel pattern, and the client SHALL send `/meta/unsubscribe` for a pattern only when no stream on it is left.

#### Scenario: Two streams on one pattern
- **WHEN** two streams subscribe to `/alarms/*` and the first is closed
- **THEN** the second receives the next published alarm, and the fake server receives `/meta/unsubscribe` for `/alarms/*` only after the second is closed

### Requirement: A stream ends with its cause
When the realtime or Notification 2.0 client fails for good, `Items` SHALL yield the client's error once and `Err` SHALL return it. When the caller's context ends, `Items` SHALL yield the context's error once. When the consumer calls `Close`, `Items` SHALL end without an error. `Close` SHALL be idempotent and safe to call from any goroutine. A `Close` SHALL win over the context cancel it causes: when the stream sees a cancelled context and `Close` has been called, `Items` SHALL end without an error.

#### Scenario: Handshake rejected after a reconnect
- **WHEN** the fake server drops the websocket and then rejects the new handshake
- **THEN** `Items` yields an error for which `errors.Is(err, realtime.ErrHandshakeFailed)` is true, and `stream.Err()` returns the same error

#### Scenario: Context cancelled
- **WHEN** the caller cancels the context of a running stream, in 200 runs
- **THEN** every run yields `context.Canceled` exactly once and then ends

#### Scenario: Close from another goroutine
- **WHEN** one goroutine ranges over `Items` and another calls `Close` twice
- **THEN** the range ends without an error, both calls return nil, and the race detector reports nothing

#### Scenario: Close between the two checks
- **WHEN** a stream's context is a test context whose `Err()` calls `Close` once before it returns `context.Canceled`, and the consumer ranges over `Items`
- **THEN** the range ends without an error, in every run, in both the start-up branch and the branch after the source reports a closed channel

### Requirement: The realtime client owns its goroutines
The realtime client SHALL start no goroutine before its first connect, SHALL run at most one reconnect loop at a time, and SHALL stop its goroutines, including a reconnect loop that is waiting, when it is closed.

#### Scenario: Two drops in a row
- **WHEN** the fake server drops the websocket twice within the first retry interval
- **THEN** only one reconnect loop runs (the fake server sees one handshake per retry interval)

#### Scenario: Close during the back-off
- **WHEN** the client is closed while a reconnect waits for its next try
- **THEN** `Close` returns within one second and the goroutines of this module return to the baseline

### Requirement: One stream type and one way to read it
Realtime and Notification 2.0 streams SHALL be `stream.Stream[T]` (Notification 2.0 embeds it and adds `AcknowledgeMessage`) with the methods `Items`, `Err`, `Close` and `Documents`. Streams SHALL NOT have `Seq`, `Next`, `Value` or `WithOptions`. `Hub` types SHALL NOT be exported.

#### Scenario: Removed methods
- **WHEN** user code calls `stream.Seq()` or `stream.WithOptions(...)`
- **THEN** it does not compile

### Requirement: Stream options are given when subscribing
Every `SubscribeStream` method SHALL take its options as the last parameter, of type `SubscribeStreamOptions` (an alias of `stream.Options`, or a struct that embeds it), and `Items` and `Documents` SHALL both apply `Actions` and `MaxMessages`.

#### Scenario: Filter and limit
- **WHEN** a caller subscribes with `alarms.SubscribeStreamOptions{Actions: []string{"CREATE"}, MaxMessages: 2}` and the fake server publishes an UPDATE and three CREATE messages
- **THEN** `Items` yields the first two CREATE messages and ends, and `Documents` yields the same two

### Requirement: Forwarders stop with the stream
The goroutines that merge several patterns into one stream SHALL stop when the stream is closed, even when the caller's context is still running.

#### Scenario: Multi-pattern stream closed
- **WHEN** a caller subscribes with `client.Realtime().SubscribeStream(ctx, []string{"/alarms/*", "/events/*"}, realtime.SubscribeStreamOptions{})` and closes the stream while `ctx` is still running
- **THEN** the goroutines of this module return to the baseline of the connected client

