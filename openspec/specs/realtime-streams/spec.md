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

### Requirement: A rejected Notification 2.0 subscription ends the stream
The Notification 2.0 client SHALL stop reconnecting when the platform rejects the subscription: a websocket upgrade answered with a 4xx status other than 408 and 429, or a token renewal that fails with such a status. It SHALL then store an error that wraps `notification2.ErrSubscriptionRejected`, stop its goroutines, return the error from `Client.Err()` and close `Client.Done()`. Every other connect error (a network error, a timeout, a 5xx, a certificate error) SHALL keep the reconnect loop with its back-off. A stream built on the client SHALL yield the error once from `Items` and return it from `Err`. After a `Close` by the caller, `Client.Err()` SHALL return nil.

#### Scenario: Subscription deleted while streaming
- **WHEN** the fake server drops the websocket of a running `SubscribeStream` and then answers the token renewal with 404
- **THEN** `Items` yields an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true, once, and the goroutines of this module return to the baseline

#### Scenario: Upgrade rejected on reconnect
- **WHEN** the fake server drops the websocket and then answers the upgrade with 403
- **THEN** the stream ends with an error that wraps `ErrSubscriptionRejected` and names the status 403

#### Scenario: Platform restart
- **WHEN** the fake server drops the websocket and answers the next two upgrades with 503
- **THEN** the client keeps retrying, connects on the third try and the stream goes on without an error

### Requirement: A connected client can be streamed
Package `api/notification2` SHALL have `StreamClient(ctx, client *notification2.Client, opt stream.Options) *MessageStream`, which streams the messages of a client the caller created and connected, stops forwarding when the stream is closed, the context ends or the client stops, and unsubscribes and closes the client on `Close`. `SubscribeStream` SHALL use it. `StreamClient` SHALL send no request itself.

#### Scenario: A client connected by the caller
- **WHEN** a caller creates a client with `client.Notification2.CreateClient`, sets its own connector, connects it and calls `notification2.StreamClient(ctx, nc, stream.Options{Actions: []string{stream.ActionCreate}})`
- **THEN** `Items` yields the CREATE messages of the fake server, and `Close` sends the unsubscribe message and closes the client

#### Scenario: SubscribeStream unchanged
- **WHEN** a caller uses `client.Notification2.SubscribeStream` with `api.WithDryRun(ctx, true)`
- **THEN** the result is the skipped dry-run result of today, with the token request and the redacted URL

### Requirement: Notification 2.0 errors are reachable from the service package
Package api/notification2 SHALL export `ErrSubscriptionRejected` and `ErrClientClosed` as the same values as the ones of pkg/c8y/notification2, `Client` as an alias of `notification2.Client`, and `State` with `StateConnected`, `StateReconnecting`, `StateRejected` and `StateClosed` as the same type and values as the ones of pkg/c8y/notification2. The names in pkg/c8y/notification2 SHALL stay.

#### Scenario: One import
- **WHEN** a stream from `client.Notification2.SubscribeStream` ends because the subscription was deleted
- **THEN** `errors.Is(err, notification2api.ErrSubscriptionRejected)` and `errors.Is(err, notification2.ErrSubscriptionRejected)` are both true

#### Scenario: State without a second import
- **WHEN** a microservice imports only pkg/c8y/api/notification2 and pkg/microservice and sets `NotificationOptions.OnStateChange` to a function that compares the state with `notification2api.StateConnected` and `notification2api.StateRejected`
- **THEN** the code compiles and the comparisons see the states the helper reports

### Requirement: The Notification 2.0 client reports its connection state
`notification2.ConnectionOptions.OnStateChange`, when set, SHALL be called with `StateConnected` after each successful upgrade, `StateReconnecting` and the cause when the connection drops and the client will try again, `StateRejected` and the terminal error when the subscription is rejected, and `StateClosed` after `Close`.

#### Scenario: Drop and reconnect
- **WHEN** a client with `OnStateChange` is connected to the fake server and the fake server drops the websocket once
- **THEN** the callback gets `StateConnected`, `StateReconnecting` and `StateConnected`, in that order

#### Scenario: Rejection
- **WHEN** the subscription is deleted and the fake server drops the websocket
- **THEN** the callback gets `StateReconnecting` and then `StateRejected` with an error that wraps `ErrSubscriptionRejected`

#### Scenario: Close during a reconnect
- **WHEN** the caller calls `Close` while the client waits to reconnect, under `go test -race`
- **THEN** the callback gets `StateClosed`, no data race is reported and the goroutines of the client return to the baseline

### Requirement: The two stream message types share one interface
The package docs of api/notification2 and api/realtime SHALL show that `notification2.StreamData` and `realtime.StreamData` both have `RealtimeAction() string` and `GetJSONDoc() jsondoc.JSONDoc`, with an example handler that takes a message of either stream through a local interface. The example SHALL compile under the package doc snippet check.

#### Scenario: One handler
- **WHEN** the doc snippet check compiles the example of the api/notification2 package doc
- **THEN** it compiles, and its handler is called with a value from each stream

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

### Requirement: A rejected reconnect names the platform reason
When the platform rejects the websocket upgrade of a reconnect of the realtime client, the microservice notification client or the Notification 2.0 client, the error SHALL carry the HTTP status and the message of the response, and `errors.Is(err, realtime.ErrHandshakeFailed)` SHALL stay true for the realtime client. The first connect of a Notification 2.0 client (`ConnectContext`, `SubscribeStream`, and the create-again path of `microservice.SubscribeNotifications`) that the platform answers with a 4xx status other than 408 and 429 SHALL return the same error as a refused reconnect: it wraps `notification2.ErrSubscriptionRejected`, names the status and the message, and `errors.As` finds the `*notification2.UpgradeError`. `SubscribeStream` SHALL mark such a failure `Retryable` false, and a failed connect with a 5xx, 408 or 429 answer or without an HTTP answer `Retryable` true. The text of a realtime `*ConnectError` SHALL name the status and the message when the server answered the upgrade, once also when a reconnect wraps it. The message SHALL be the `message` of a JSON body, or the text of the `<title>` (else of the first `<h2>`) of an HTML body without a leading `Error <status> ` or `HTTP ERROR <status> `, or the start of any other body, at most 300 bytes. The log record "Failed to establish connection" of the Notification 2.0 client SHALL keep the dial error as its `err`.

#### Scenario: 403 with a message on reconnect
- **WHEN** the fake server drops the websocket and answers the next upgrade with 403 and the body `{"error":"general/internalError","message":"Access denied"}`
- **THEN** the error text has `403` and `Access denied`, not only `websocket: bad handshake`, and the state is `StateRejected`

#### Scenario: Refused first connect with the platform's HTML page
- **WHEN** a Notification 2.0 client connects with the token `invalidtoken` to the fake server, which answers 401 with the HTML page of the platform
- **THEN** `ConnectContext` returns an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true, whose text has `status 401` and `Failed to create producer/consumer:` and no `<`, and `errors.As` finds a `*notification2.UpgradeError` with `Status` 401

#### Scenario: Retryable of a failed first connect
- **WHEN** `client.Notification2.SubscribeStream` meets an upgrade answered with 403, and then one answered with 503
- **THEN** the first result has `Retryable` false and the second `Retryable` true

#### Scenario: The microservice helper creates the subscription again
- **WHEN** `microservice.SubscribeNotifications` with a `Subscription` meets a first connect that the fake server refuses with 403 and the message `Access Denied`
- **THEN** the record "Notification subscription rejected, creating it again" and the error passed to `OnStateChange` have `status 403` and `Access Denied`

#### Scenario: Realtime first connect
- **WHEN** the realtime client connects to the fake server, which refuses the upgrade with 403 and the message `Access Denied`
- **THEN** the error is a `*realtime.ConnectError` with `StatusCode` 403, its text has `status 403` and `Access Denied` once, and `ConnectError.Err` is the dial error

#### Scenario: The log record keeps the dial error
- **WHEN** a refused first connect of a Notification 2.0 client is logged
- **THEN** the record "Failed to establish connection" has `err` `websocket: bad handshake`

### Requirement: The source of a Notification 2.0 message can be read
After the live check L1 confirms that the second header line of a message names the tenant, the API and the source id (docs-before-v2, design.md D9), `notification2.DescriptionSource(description string) (api, sourceID string, ok bool)` SHALL return the API and the source id of a `Description`, and `ok` false for any other text. `api/notification2` SHALL re-export it. The godoc of `StreamData.Description` and `Message.Description` SHALL show the format L1 recorded. Without that confirmation the function SHALL NOT be added, and docs/ROADMAP_AFTER_V2.md SHALL list it.

#### Scenario: An alarm of a device
- **WHEN** a test calls `DescriptionSource` with the description that L1 recorded for an alarm of device 12345
- **THEN** it returns `"alarms"`, `"12345"` and `true`

#### Scenario: Other text
- **WHEN** a test calls `DescriptionSource("")` and `DescriptionSource("not a path")`
- **THEN** both return `ok` false

