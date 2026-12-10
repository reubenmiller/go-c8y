## MODIFIED Requirements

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
