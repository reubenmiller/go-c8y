## ADDED Requirements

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
