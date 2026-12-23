# mqtt-connection Specification

## Purpose
Package `pkg/c8y/mqtt` connects a program to Core MQTT and to the MQTT Service of Cumulocity with one connection type. Applied by the archived change add-mqtt-and-smartrest.
## Requirements
### Requirement: One connection type for both endpoints
`mqtt.Connect` SHALL connect to Core MQTT (MQTT 3.1.1, port 8883, or a WebSocket) or to the MQTT Service (MQTT 5, port 9883) with the host, tenant, TLS, proxy and dial settings of the API client. The exported API SHALL have no type of a third-party MQTT library. `Options.ClientID` SHALL be required. `Connect` SHALL try once.

#### Scenario: Core and Service with the same code
- **WHEN** a test connects to the fake server with `Endpoint: mqtt.Core` and then with `Endpoint: mqtt.Service`, and publishes `211,25` on each
- **THEN** both succeed and two measurements are stored

#### Scenario: No client ID
- **WHEN** `Connect` is called without a client ID
- **THEN** it returns an error before it opens a connection

#### Scenario: Through a proxy
- **WHEN** the client uses an HTTP proxy that supports CONNECT
- **THEN** the MQTT connection goes through that proxy

#### Scenario: The api package stays light
- **WHEN** the offline test lists the dependencies of `pkg/c8y/api`
- **THEN** there is no `eclipse/paho` module, `pkg/c8y/mqtt` or `pkg/c8y/mqttmsg` in the list, and the budgets of `TestCompiledFunctionBudget` are not raised

### Requirement: Login with a password or a certificate only
`Connect` SHALL use `Options.Auth`, else the credentials of the context or client. It SHALL complete a username without a tenant to `<tenant>/<user>`, SHALL never send a password together with a certificate, and SHALL return `ErrNoCredentials` before any network traffic when there is only a token. No password, token or private key SHALL appear in an error, a log record or the text form of `Auth` and `Options`.

#### Scenario: Session with a token only
- **WHEN** the client is authenticated with a bearer token and `Options.Auth` is empty
- **THEN** `errors.Is(err, mqtt.ErrNoCredentials)` is true, and the text says that a device user or a certificate is needed

#### Scenario: Secrets stay out of logs
- **WHEN** a login with a known password fails and another succeeds, with the client logger at Debug
- **THEN** the password is in no log record, no error text and not in `fmt.Sprintf("%+v", opts)`

### Requirement: What an endpoint cannot do is an error before sending
`Connect`, `Publish` and `Subscribe` SHALL return an error for which `errors.Is(err, mqtt.ErrNotSupported)` is true, without sending anything, for: QoS 2 or a retained message on the MQTT Service, a WebSocket address for the MQTT Service, a certificate over a WebSocket, a message larger than the endpoint accepts, and a publish to a topic that Core MQTT would drop silently.

#### Scenario: A free topic on Core
- **WHEN** a message is published to `sensors/room1` on Core MQTT
- **THEN** the call fails with `ErrNotSupported`, the hint names the MQTT Service, and the connection still works

#### Scenario: Too large for Core
- **WHEN** a payload of 16185 bytes is published on Core MQTT
- **THEN** the call fails with `ErrNotSupported` and the connection still works

### Requirement: Publish waits for the acknowledgement and never sends twice
`Conn.Publish` SHALL be safe for concurrent use, use QoS 1 by default, return after the acknowledgement, treat PUBACK 0x10 as success, and never repeat a message. When the connection is lost before the acknowledgement it SHALL return `ErrConnectionLost` and say that the message may have arrived.

#### Scenario: Concurrent publish and subscribe
- **WHEN** 20 goroutines publish on one connection while a stream reads `s/ds`, under the race detector
- **THEN** every message is stored once and the stream gets every operation

#### Scenario: Refused by the Service
- **WHEN** a device user publishes to `free/topic` on the MQTT Service
- **THEN** `errors.Is(err, mqtt.ErrPublishRefused)` is true, `Code` is 0x87, and the hint names the device certificate

### Requirement: Subscriptions are streams
`Conn.Subscribe` SHALL return a `*stream.Stream[mqtt.Message]` after the broker acknowledged the topics. A failure SHALL be in `Err()` at once and be yielded once by `Items`. Several streams SHALL be able to use the same topic with one broker subscription, which ends with the last of them. A stream that is not read SHALL end with `ErrSlowConsumer` and SHALL not delay other streams or the connection.

#### Scenario: No device yet
- **WHEN** `s/ds` is subscribed on Core MQTT for a client ID without a device
- **THEN** `Err()` matches `ErrSubscriptionRefused`, and the hint says to send template 100 first

#### Scenario: Two readers of one topic
- **WHEN** two streams read `s/ds`, one is closed, and an operation is created
- **THEN** the other one gets the operation, and the broker saw one SUBSCRIBE and no UNSUBSCRIBE

#### Scenario: A reader that stops reading
- **WHEN** one stream is not read while 2000 messages arrive, and another stream reads them
- **THEN** the first ends with `ErrSlowConsumer`, the second gets all messages in order

### Requirement: A duplicate client ID does not start a fight
When the broker reports that another client took over (`0x98`), or closes the connection in an orderly way, the connection SHALL end without a reconnect. The streams SHALL end with `ErrReplaced` or `ErrConnectionLost`, and the hint SHALL name the other client with the same client ID as the probable reason.

#### Scenario: Two SDK clients with one client ID
- **WHEN** a second connection uses the client ID of the first one, on Core MQTT and on the MQTT Service
- **THEN** the first ends with an error, the second stays connected for the whole test, and the broker counted exactly two connects

#### Scenario: Both stay connected
- **WHEN** the fake broker is told to keep the older connection of Core MQTT
- **THEN** both can publish, only the newer one gets a new operation, and no connection is opened again

### Requirement: A network failure is repaired
After a timeout, a reset or a missing ping answer the connection SHALL reconnect with a growing pause (1 s to 30 s, with jitter) and subscribe again, and the streams SHALL go on. A refused login, a refused topic, or a loss within 30 s after a reconnect SHALL end it. `Options.OnStateChange` SHALL report the states in order. `Close` SHALL end the connection, streams without an error, and all goroutines, also during a reconnect.

#### Scenario: Reset and recover
- **WHEN** the fake broker resets the connection once
- **THEN** the states are connected, reconnecting, connected, and an operation created afterwards reaches the open stream

#### Scenario: Close during a reconnect
- **WHEN** `Close` is called while the broker is down
- **THEN** it returns within 3 s, `Err()` of the streams is nil, and no goroutine of the package is left

### Requirement: Errors say what to do
A failure SHALL be an `*mqtt.Error` with operation, endpoint, client ID, reason code, reason and hint, that matches one of the sentinels where one applies. A reason code between 0x01 and 0x7F in a CONNACK SHALL be a failure too.

#### Scenario: Certificate for another device
- **WHEN** a certificate with the common name `dev01` connects with the client ID `dev02`
- **THEN** the error matches `ErrNotAuthorized` and its text has both names

#### Scenario: Wrong password
- **WHEN** a wrong password is used on Core MQTT
- **THEN** the hint names both possible reasons, the credentials and a missing permission

### Requirement: A dry run does not connect
With a dry-run context `Connect` SHALL not open a connection and SHALL not need credentials, `Publish` SHALL check and log the message without its payload, and `Subscribe` SHALL return a stream that ends without an error.

#### Scenario: Dry run without a network
- **WHEN** `Connect`, `Publish` and `Subscribe` run with `api.WithDryRun(ctx, true)` and a host that does not exist
- **THEN** none of them fails, and one Debug record `DRY RUN` is written for the publish

