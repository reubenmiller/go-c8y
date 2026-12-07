## MODIFIED Requirements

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
