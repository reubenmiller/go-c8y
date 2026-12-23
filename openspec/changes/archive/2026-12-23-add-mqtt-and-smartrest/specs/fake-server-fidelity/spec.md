## ADDED Requirements

### Requirement: The fake server answers MQTT like the platform
The fake server SHALL offer Core MQTT (TCP or TLS, and a WebSocket at `/mqtt`) and the MQTT Service (TCP or TLS), and SHALL enforce the rules in the design for protocol versions, login, client certificates, QoS, topics, message size and clean session, with the reason codes and texts that were recorded live. What it does not support SHALL be an explicit error on `s/e` or in its log, never silence without a trace.

#### Scenario: MQTT 5 on Core
- **WHEN** a client connects to the Core address with MQTT 5
- **THEN** it gets a CONNACK with reason code 0x01

#### Scenario: Subscribe before the device exists
- **WHEN** a client without a device subscribes to `s/ds` on Core, sends `100,Test,c8y_Test` and subscribes again
- **THEN** the first subscription is refused with 0x80 and the second is granted

#### Scenario: Isolation on the MQTT Service
- **WHEN** a certificate device publishes to `probe/a` while it and another device subscribe to `#`
- **THEN** the PUBACK has reason code 0x10 and nobody receives the message

### Requirement: A second connection with the same client ID replaces the first
The fake broker SHALL close the older of two connections with one client ID on one endpoint (Core without a reason, the MQTT Service with DISCONNECT 0x98 for MQTT 5), SHALL keep connections of the same client ID on the two endpoints apart, and SHALL be able to keep both Core connections open on request, where only the newer one gets operations.

#### Scenario: Replace
- **WHEN** a second client connects to Core with the client ID of the first
- **THEN** the first connection is closed within one second and the second one works

#### Scenario: Keep both
- **WHEN** a script sends `POST /_fake/mqtt/keepOlder?count=1` first
- **THEN** both connections stay open and a new operation reaches only the newer one

### Requirement: Static templates change the stored data
The fake broker SHALL process the static templates in the design through the REST handlers, create the device on the first message, deliver each operation once to `s/ds`, answer 105, 123, 500, 600 and 602, and report bad rows on `s/e` with the recorded texts, one message for each bad row.

#### Scenario: A measurement and an error in one message
- **WHEN** `211,25`, `999,abc` and `211` are published as one message
- **THEN** one measurement is stored, and `s/e` gets `40,999,No static template for this message id` and `41,211,requires '1' value: temperature`

#### Scenario: An operation from REST to the device and back
- **WHEN** a c8y_Command operation is created through REST, and the subscribed client answers with `501,c8y_Command` and `503,c8y_Command,done`
- **THEN** the client got one 511 row, and the operation is SUCCESSFUL with the result `done`

#### Scenario: Pending operations
- **WHEN** two operations wait for a device that subscribes to `s/ds` and then sends `500`
- **THEN** both are delivered after the subscription, and again as two rows of one message after `500`

### Requirement: The binary offers MQTT and a second tenant
`c8y-fakeserver` SHALL print the addresses as `MQTT_CORE_URL=` and `MQTT_SERVICE_URL=`, accept `--mqtt-core-addr`, `--mqtt-service-addr`, `--tenant` and `--domain`, and have controls under `/_fake/mqtt/` that drop connections, refuse logins and list the open connections.

#### Scenario: Two tenants
- **WHEN** two servers run, the second with `--tenant t67890 --domain other.example.com`
- **THEN** `GET /tenant/currentTenant` returns different names and domain names, and the login `t67890/admin` works on the second only
