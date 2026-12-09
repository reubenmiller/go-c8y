## ADDED Requirements

### Requirement: Notification 2.0 errors are reachable from the service package
Package api/notification2 SHALL export `ErrSubscriptionRejected` and `ErrClientClosed` as the same values as the ones of pkg/c8y/notification2, and `Client` as an alias of `notification2.Client`. The names in pkg/c8y/notification2 SHALL stay.

#### Scenario: One import
- **WHEN** a stream from `client.Notification2.SubscribeStream` ends because the subscription was deleted
- **THEN** `errors.Is(err, notification2api.ErrSubscriptionRejected)` and `errors.Is(err, notification2.ErrSubscriptionRejected)` are both true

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
