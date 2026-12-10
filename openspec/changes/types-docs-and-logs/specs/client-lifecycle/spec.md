## ADDED Requirements

### Requirement: Log records are structured
Every log record of the realtime client, the Notification 2.0 client, pkg/microservice and pkg/remoteaccess SHALL have a constant message, with the values in attributes. An attribute of an SDK log record that holds a duration SHALL be written as duration text (`time.Duration.String`), so a JSON handler writes `"retryIn":"1s"`.

#### Scenario: JSON handler
- **WHEN** `microservice.SubscribeNotifications` backs off for one second after a failed subscription, with a `slog.NewJSONHandler` logger
- **THEN** the record has `"retryIn":"1s"`

#### Scenario: Retry message
- **WHEN** the realtime client loses its connection and waits one second before it connects again
- **THEN** the record has the message `Retrying` and the attribute `retryIn` with `1s`

### Requirement: A normal close is quiet
Closing a realtime stream, the realtime client, a Notification 2.0 stream or a Notification 2.0 client, or cancelling the context of a stream, SHALL log nothing above Debug. A lost connection SHALL still be logged at Info or above.

#### Scenario: Close a realtime client
- **WHEN** a caller with an Info logger subscribes with `client.Operations.SubscribeStream`, reads one message and calls `Close` on the stream and then `client.Close`
- **THEN** the log has no record at Info or above after the `Close` calls

#### Scenario: Close a Notification 2.0 stream
- **WHEN** the same is done with `client.Notification2.SubscribeStream`
- **THEN** the log has no record at Info or above after the `Close` calls

#### Scenario: Lost connection
- **WHEN** the fake server drops the realtime websocket
- **THEN** the log has an Info record for the lost connection
