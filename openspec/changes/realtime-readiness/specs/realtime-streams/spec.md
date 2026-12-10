## ADDED Requirements

### Requirement: A realtime subscription is active when SubscribeStream returns
Every realtime `SubscribeStream` (alarms, events, inventory, measurements, operations and `Realtime().SubscribeStream`) and `realtime.NewPatternStream` SHALL return only after the platform acknowledged the subscription of every channel of the stream, or after the caller's context or the 10 s wait for the answer ended. A dry run SHALL NOT wait. On a failure the call SHALL release and unsubscribe the channels it subscribed, leave no goroutine running and return the error; `NewPatternStream` SHALL return `(*stream.Stream[T], error)`.

#### Scenario: An event right after the return
- **WHEN** the fake server answers subscribes after 150 ms, a caller calls `client.Operations.SubscribeStream(ctx, agentID, operations.SubscribeStreamOptions{})` and creates an operation for the agent as soon as it returns
- **THEN** the call took at least 150 ms and `Items` yields the operation

#### Scenario: Several channels
- **WHEN** a caller subscribes to `realtime.Alarms("*")` and `realtime.Events("*")` with one `Realtime().SubscribeStream` call and the fake server delays both answers
- **THEN** the call returns after both answers, and an alarm and an event created right after the return are both yielded

#### Scenario: Context ends while waiting
- **WHEN** the caller's context is canceled while the fake server holds the answer
- **THEN** the call fails with `context.Canceled`, the fake server receives the unsubscribe of the channel and the goroutines of this module return to the baseline

#### Scenario: No answer within the timeout
- **WHEN** the fake server never answers the subscribe and the caller's context has no deadline
- **THEN** the call fails after 10 s with an error that names the channel, `Retryable` is true, and the fake server receives the unsubscribe

#### Scenario: Rejected channel is not retryable
- **WHEN** a caller subscribes to an unknown device id
- **THEN** `Retryable` is false

#### Scenario: Dry run
- **WHEN** a caller subscribes with `api.WithDryRun(ctx, true)`
- **THEN** the result is the dry-run stream of today and no frame is sent

### Requirement: A rejected realtime subscription is an error
A `/meta/subscribe` reply without `successful: true` SHALL be reported as a `*realtime.SubscribeError` with the channel and the error text of the reply, for which `errors.Is(err, realtime.ErrSubscriptionRejected)` is true. `SubscribeStream` SHALL fail with it (`Retryable` false), `Client.Subscribe` and `WaitForMessage` SHALL deliver it, and it SHALL NOT be logged at Warn. After a reconnect, a channel that is rejected when the client subscribes again SHALL end every stream of that channel with the error: `Items` yields it once and `Err` returns it. The answer SHALL complete the wait as soon as it is read.

#### Scenario: Unknown device id
- **WHEN** a caller calls `client.Operations.SubscribeStream(ctx, "999999999999", operations.SubscribeStreamOptions{})` against the fake server
- **THEN** the result fails, `errors.Is(result.Err, realtime.ErrSubscriptionRejected)` is true, `errors.As` gives a `*realtime.SubscribeError` whose `Channel` is `/operations/999999999999`, and the log has no Warn record

#### Scenario: Low-level subscribe
- **WHEN** a caller calls `client.Realtime().Subscribe(ctx, "/operations/not-an-id", out)`
- **THEN** the returned channel delivers an error for which `errors.Is(err, realtime.ErrSubscriptionRejected)` is true

#### Scenario: Rejected after a reconnect
- **WHEN** a stream of the operations of a device is running, the device is deleted and the fake server drops the websocket
- **THEN** after the reconnect `Items` yields one error for which `errors.Is(err, realtime.ErrSubscriptionRejected)` is true, and then ends

#### Scenario: No poll
- **WHEN** the fake server answers a subscribe at once
- **THEN** `SubscribeStream` returns in less than 50 ms after the handshake

### Requirement: The realtime client reports its connection state
`realtime.ClientOptions.OnStateChange` and `(*realtime.Client).SetOnStateChange`, when set, SHALL be called with `StateConnected` after the handshake of the first connect and, after a reconnect, once the channels that were active have been answered again; with `StateReconnecting` and the cause when the connection drops and the client will try again; with `StateRejected` and the error when the client stops for good (`ErrHandshakeFailed`, `ErrServerNoReconnect`); and with `StateClosed` after `Close`. The calls SHALL be serialized and in order, and a callback MAY call methods of the client.

#### Scenario: Drop and reconnect
- **WHEN** a client with a stream of `/alarms/*` and `OnStateChange` is connected to the fake server, which delays subscribe answers by 150 ms, and the fake server drops the websocket once
- **THEN** the callback gets `StateConnected`, `StateReconnecting` and `StateConnected`, in that order, and the second `StateConnected` comes after the fake server answered the new subscribe

#### Scenario: Handshake rejected after a reconnect
- **WHEN** the fake server drops the websocket and then rejects the new handshake
- **THEN** the callback gets `StateReconnecting` and then `StateRejected` with an error for which `errors.Is(err, realtime.ErrHandshakeFailed)` is true

#### Scenario: Close during a reconnect
- **WHEN** the caller calls `Close` while the client waits to reconnect, under `go test -race`
- **THEN** the callback gets `StateClosed`, no data race is reported and the goroutines of the client return to the baseline

### Requirement: One connection state type
Package pkg/c8y/stream SHALL define `State` with the values `StateConnected`, `StateReconnecting`, `StateRejected` and `StateClosed` and a `String` method. `notification2.State` and `realtime.State` SHALL be aliases of `stream.State`, and pkg/c8y/notification2, pkg/c8y/api/notification2 and pkg/c8y/api/realtime SHALL export the four values.

#### Scenario: One handler for both clients
- **WHEN** a caller writes one function `func(s stream.State, err error)` and passes it as the `OnStateChange` of a Notification 2.0 client and of the realtime client
- **THEN** the code compiles, and `s == notification2api.StateConnected` and `s == realtime.StateConnected` compare the same value

## MODIFIED Requirements

### Requirement: Notification 2.0 errors are reachable from the service package
Package api/notification2 SHALL export `ErrSubscriptionRejected` and `ErrClientClosed` as the same values as the ones of pkg/c8y/notification2, `Client` as an alias of `notification2.Client`, and `State` with `StateConnected`, `StateReconnecting`, `StateRejected` and `StateClosed` as the same type and values as the ones of pkg/c8y/notification2. The names in pkg/c8y/notification2 SHALL stay.

#### Scenario: One import
- **WHEN** a stream from `client.Notification2.SubscribeStream` ends because the subscription was deleted
- **THEN** `errors.Is(err, notification2api.ErrSubscriptionRejected)` and `errors.Is(err, notification2.ErrSubscriptionRejected)` are both true

#### Scenario: State without a second import
- **WHEN** a microservice imports only pkg/c8y/api/notification2 and pkg/microservice and sets `NotificationOptions.OnStateChange` to a function that compares the state with `notification2api.StateConnected` and `notification2api.StateRejected`
- **THEN** the code compiles and the comparisons see the states the helper reports

### Requirement: A rejected reconnect names the platform reason
When the platform rejects the websocket upgrade of a reconnect of the realtime client, the microservice notification client or the Notification 2.0 client, the error SHALL carry the HTTP status and the message of the response, and `errors.Is(err, realtime.ErrHandshakeFailed)` SHALL stay true.

#### Scenario: 403 with a message on reconnect
- **WHEN** the fake server drops the websocket and answers the next upgrade with 403 and the body `{"error":"general/internalError","message":"Access denied"}`
- **THEN** the error text has `403` and `Access denied`, not only `websocket: bad handshake`, and the state is `StateRejected`
