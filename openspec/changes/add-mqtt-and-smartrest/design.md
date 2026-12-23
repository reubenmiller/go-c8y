## Context

The proposal is accepted (see proposal.md). This document fixes the API and the behavior, so that the implementers of SDK-A (smartrest) and SDK-B (mqtt and fake broker) do not have to decide anything that shows in the exported surface. "Core" is Core MQTT (port 8883), "Service" is the MQTT Service (port 9883). Statements about the platform are live facts of 2026-12-23 unless they say "documented".

## Goals / Non-Goals

Goals: a small, stable API for both endpoints; no library type in it; correct quoting in both directions; no fight between two clients with one client ID; a fake broker that is strict where the platform is strict.

Non-goals: template collections, the Messaging Service, persistent sessions, a will message, JSON via MQTT helpers, sharing one connection between processes (this is in go-c8y-cli), a typed function for each of the templates.

## Decisions

### D1. Packages and imports

| Package | Imports | Imported by |
|---|---|---|
| `pkg/c8y/mqttmsg` | standard library only | smartrest, mqtt |
| `pkg/c8y/smartrest` | mqttmsg, `api/types` (ProcessingMode) | internal/pkg/fakeserver, users |
| `pkg/c8y/mqtt` | api, authentication, stream, mqttmsg, both paho libraries | users |

`api` SHALL NOT import any of the three (a test in the api package holds it). `mqtt` does not import `smartrest`.

```go
package mqttmsg

// Message is one MQTT message.
type Message struct {
	Topic   string
	Payload []byte
	// QoS to publish with. 0 is the default, QoS 1. A negative value (mqtt.AtMostOnce) is QoS 0.
	// A received message has the QoS it was delivered with.
	QoS    int
	Retain bool
	// Time the message was received. It is ignored when publishing.
	Time time.Time
}

// MarshalJSON writes topic, payload (text) or payloadBase64 (when the payload is not valid UTF-8), qos, retain (only when true) and time (RFC 3339 with milliseconds, only when set).
func (m Message) MarshalJSON() ([]byte, error)
```

Why a package of its own: `conn.Publish(ctx, smartrest.Message(...))` needs one type in both packages, and an alias to a type of an internal package has no readable godoc.

QoS 0 as "default" follows the round 7 decision (0 = default, a named constant for "none").

### D2. smartrest: rows and quoting

```go
package smartrest

const (
	TopicUpstream   = "s/us"
	TopicDownstream = "s/ds"
	TopicErrors     = "s/e"
)

// Record is one SmartREST row.
type Record struct {
	ID     string   // template ID
	Name   string   // name in the catalog, empty for an unknown template
	Fields []string // the values after the template ID
}

func Row(id string, values ...any) Record
func Encode(records ...Record) []byte
func Parse(payload []byte) ([]Record, error)
func Message(records ...Record) mqttmsg.Message // topic s/us
func Topic(childID string, mode types.ProcessingMode) string

func (r Record) Field(name string) string
func (r Record) String() string // the encoded row
func (r Record) MarshalJSON() ([]byte, error)
func (r Record) Check() error
```

`Row` accepts the number or the catalog name of a template, and writes values like this: string as it is, integers in base 10, floats with `strconv.FormatFloat(v, 'f', -1, 64)`, bool `true`/`false`, `time.Time` as RFC 3339 with milliseconds and offset, nil and empty strings as an empty field, `[]string` as several fields, anything else with `fmt.Sprint`. `Encode` drops trailing empty fields of a row and joins rows with `\n`. A row without fields is only its ID.

`Topic`: `s/us` for the default and PERSISTENT, `t/us` TRANSIENT, `q/us` QUIESCENT, `c/us` CEP, and `/<childID>` when a child is given. The child ID must not have `/`, `+` or `#`; `Topic` does not check it (the CLI does), and the godoc says so.

**Direction.** The template decides the quoting. IDs in the catalog have a direction. An unknown ID is written as upstream and read as downstream, because own templates arrive on `s/dc` and are sent on `s/uc`.

Writing, upstream (`s/us`): RFC 4180. A field is quoted when it has a quote, a comma, CR or LF, or when it starts or ends with a space. A quote is written as `""`. A backslash is an ordinary character. A row whose only field is empty needs no quotes.

Writing, downstream (`s/ds`, needed by the fake broker and by the CLI's `encode`): quoted when the value has a quote, a comma, CR or LF. A quote is written as `\"`. A backslash is not escaped, as on the platform.

Reading, upstream: outside of quotes a comma ends the field and LF or CRLF ends the row. A quote toggles the quoted state and is dropped; inside quotes `""` is one quote. Spaces are kept. Input that ends inside quotes is an error (`ErrUnclosedQuote`), as on the platform.

Reading, downstream: a field that starts with a quote is quoted. Inside, `\"` is a quote, with one exception: if the quote is the last character of the payload, or is followed by a line break and then by three or more digits and a comma or the end of a line, it closes the field and the backslash is a literal one. `""` is one quote too, except after a backslash when more text of the field follows (`\""b`): the platform writes no quote without a backslash, so that is a backslash and a doubled quote, as `Encode` writes it for an own template. Everything else, also a single backslash, is literal. The platform does not escape a backslash, so a field that ends in a backslash and is followed by another field cannot be read safely (`"a\","b"`). A value with a quote followed by a line break, three or more digits and a comma or another line break looks like the end of a row and cannot be read safely either. An own template with a backslash before a quote at the end of a value or before a comma is not read back. The godoc says this. The same payload must never panic or loop. Input that ends inside a quoted field is `ErrUnclosedQuote` in both directions.

`s/e` rows (IDs 40, 41 and 50) have an unquoted free text with commas. `Encode` writes their fields without quotes, as the platform does. They are read as `<id>,<template>,<rest of the row>`. A `50` text can have line breaks: a following line that does not start with `40,`, `41,` or `50,` belongs to the text.

`Parse` returns every row in order. An empty payload gives no rows and no error. With an error, the rows before it are returned too.

`Parse(Encode(r...))` returns the same rows (after dropping trailing empty fields), except for the cases above which cannot be read safely. A fuzz test holds this for both directions, with a seed corpus of the live examples:

| Direction | On the wire | Value |
|---|---|---|
| up | `"a ""b"" c"` | `a "b" c` |
| up | `"c:\tmp\new \\ end"` | `c:\tmp\new \\ end` |
| up | `a "b" c` | `a b c` |
| down | `"say \"hi\", ok"` | `say "hi", ok` |
| down | `"a \\"b\\" c"` | `a \"b\" c` |
| down | `"ends with quote \"x\" \"` | `ends with quote "x" \` |

### D3. smartrest: the catalog

```go
type FieldType string // TypeString, TypeNumber, TypeInteger, TypeBoolean, TypeDate, TypeGroup
type Direction string // Upstream ("upstream"), Downstream ("downstream")

type Field struct {
	Name        string    `json:"name"`
	Type        FieldType `json:"type"`
	Required    bool      `json:"required,omitempty"`
	Repeated    bool      `json:"repeated,omitempty"` // only the last field
	Default     string    `json:"default,omitempty"`
	Description string    `json:"description,omitempty"`
	Fields      []Field   `json:"fields,omitempty"`   // of a group
}

type Template struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Direction   Direction `json:"direction"`
	Fields      []Field   `json:"fields,omitempty"`
	Reply       string    `json:"reply,omitempty"`   // ID of the template that answers
	Example     string    `json:"example,omitempty"`
}

func Templates() []Template                       // sorted by ID, a copy
func LookupTemplate(idOrName string) (Template, bool) // the name ignores case
```

The catalog is a package-level composite literal in `zz_generated_catalog.go`, written by `internal/gencatalog` from `catalog.json` (`go generate`; a test keeps them equal). A hand-written literal of about 100 entries of one shape counts as duplicated code for the SonarCloud gate, and generated files are excluded. The package itself has no JSON file, no embed and no parsing: the CLI imports this package and must not start slower. Benchmark `BenchmarkLookupTemplate` and a test that `Templates()` returns a copy (changing it does not change the catalog).

Catalog. `*` required, `...` repeated, types are string unless given (n number, i integer, b boolean, d date). A repeated group is `name[a, b, c]...`.

Upstream:

| ID | Name | Fields | Reply |
|---|---|---|---|
| 100 | device | deviceName, type (default c8y_MQTTDevice) | |
| 101 | childDevice | childId*, deviceName, type (c8y_MQTTChildDevice), isChildDevice b (true) | |
| 102 | service | serviceId*, type*, serviceName*, status* | |
| 104 | serviceStatus | status* | |
| 105 | getChildDevices | | 106 |
| 107 | clearFragments | fragment*... | |
| 110 | hardware | serialNumber, model, revision | |
| 111 | mobile | imei, iccid, imsi, mcc, mnc, lac, cellId | |
| 112 | position | latitude n, longitude n, altitude n, accuracy i | |
| 113 | configuration | configuration | |
| 114 | supportedOperations | operation... | |
| 115 | firmware | firmwareName, version, url | |
| 116 | softwareList | software[name, version, url]... | |
| 117 | requiredAvailability | interval i | |
| 118 | supportedLogs | logType... | |
| 119 | supportedConfigurations | configurationType... | |
| 120 | currentConfiguration | type*, url*, filename, time d | |
| 121 | deviceProfile | applied*, profileId | |
| 122 | agentInformation | agentName*, version*, url, maintainer* | |
| 123 | getDeviceId | | 124 |
| 125 | heartbeat | | |
| 140 | advancedSoftwareList | software[name*, version*, type, url]... | |
| 141 | appendSoftware | software*[name*, version*, type, url]... | |
| 142 | removeSoftware | software*[name*, version*]... | |
| 143 | supportedSoftwareTypes | softwareType... | |
| 150 | supportedRemoteAccess | protocol... | |
| 200 | measurement | fragment*, series*, value* n, unit, time d | |
| 201 | measurements | type*, time d, values*[fragment*, series*, value* n, unit]... | |
| 210 | signalStrength | rssi n, ber n, time d (one of rssi and ber) | |
| 211 | temperature | temperature* n, time d | |
| 212 | battery | battery* n, time d | |
| 301 | criticalAlarm | type*, text, time d | |
| 302 | majorAlarm | type*, text, time d | |
| 303 | minorAlarm | type*, text, time d | |
| 304 | warningAlarm | type*, text, time d | |
| 305 | alarmSeverity | type*, severity* | |
| 306 | clearAlarm | type* | |
| 307 | clearAlarmFragments | type*, fragment*... | |
| 400 | event | type*, text*, time d | |
| 401 | locationEvent | latitude n, longitude n, altitude n, accuracy n, time d | |
| 402 | locationUpdate | latitude n, longitude n, altitude n, accuracy n, time d | |
| 407 | clearEventFragments | type*, fragment... | |
| 408 | parameterUpdate | text, time d, detectChanges b (false), parameters*[path*, type*, value]... | |
| 500 | getPendingOperations | | |
| 501 | executing | fragment* | |
| 502 | failed | fragment*, reason | |
| 503 | successful | fragment*, parameter... | |
| 504 | executingById | operationId* | |
| 505 | failedById | operationId*, reason | |
| 506 | successfulById | operationId*, parameter... | |
| 507 | failExecuting | fragment, reason | |
| 600 | getPlatformVersion | | 601 |
| 602 | getTemplates | | 603 |

Downstream. The first field of 510 to 532 is `device`, the external ID of the device:

| ID | Name | Fields |
|---|---|---|
| 40 | unknownTemplate | template, message |
| 41 | invalidMessage | template, message |
| 50 | processingError | template, message |
| 106 | childDevices | childId... |
| 124 | deviceId | deviceId |
| 510 | restart | device |
| 511 | command | device, command |
| 513 | setConfiguration | device, configuration |
| 515 | installFirmware | device, firmwareName, version, url |
| 516 | installSoftwareList | device, software[name, version, url]... |
| 517 | measurementRequest | device, request |
| 518 | relay | device, state |
| 519 | relayArray | device, state... |
| 520 | uploadConfiguration | device |
| 521 | downloadConfiguration | device, url |
| 522 | logfileRequest | device, logfile, start d, end d, searchText, maxLines i |
| 523 | communicationMode | device, communicationMode |
| 524 | downloadConfigurationType | device, url, type |
| 525 | installFirmwarePatch | device, firmwareName, version, url, dependency |
| 526 | uploadConfigurationType | device, type |
| 527 | setDeviceProfile | device, entry... |
| 528 | updateSoftware | device, software[name, version, url, action]... |
| 529 | updateAdvancedSoftware | device, software[name, version, type, url, action]... |
| 530 | remoteAccessConnect | device, hostname, port i, connectionKey |
| 531 | setDeviceProfileTypes | device, entry... |
| 532 | setParameters | device, parameters[path, type, value]... |
| 601 | platformVersion | version |
| 603 | templates | template... |

Rules for the catalog, each held by a test: IDs and names are unique (names without regard to case). No top-level field is named `id`, `template` (except in 40, 41, 50 and 603) or, for downstream templates, `topic`, `payload`, `qos`, `time`, because the CLI puts the fields next to those. No top-level field of an upstream template is named like a global flag of the CLI; the CLI has the test for that. Only the last field is repeated. A required field does not follow an optional one, except in 122, 201 and 408, where the platform has it so. The `Example` of every template is written as `Encode` writes it (the documentation quotes some values that need no quotes, and its example for 529 misses the type), passes `Check`, and `Encode(Parse(example))` gives the example again.

Types and required fields follow the tables of the documentation: `accuracy` is an integer in 112 and a number in 401 and 402, and the fragment is required in 107 and 307 but not in 407. One exception: the documentation marks name and version of 140 as mandatory and does not say what a row without values does, so `Check` accepts 140 without values.

527 and 531 have sections with markers (`$FW`, `$SW`, `$CONF`), so their values stay a plain list. The tenant's reply to 602 lists 130, 131 and 132, which are not documented; they are not in the catalog. 529 is documented but was not in the reply; it is in the catalog. A live test sends 602 (it changes nothing except for its own test device) and reports the differences with `t.Log`, never as a failure.

`Record.Check` compares a record with the catalog: `ErrUnknownTemplate` (use `errors.Is`) for an unknown ID, otherwise an error that lists every problem of the row in one text: missing required fields by name, values that are no number, integer, boolean or RFC 3339 date, too many fields, an incomplete group, and for 210 neither rssi nor ber. It never changes the row. `Encode`, `Row` and `Message` do not call it, so a program can send what the catalog does not know.

`Record.Field` returns the first value of the named field, without regard to case, and an empty string when there is none. For a field inside a group use the JSON or `Fields`.

`Record.MarshalJSON` is the document of the CLI's `decode`: `id`, `name` (when known), then the fields by name in catalog order. Empty optional fields are left out. Valid numbers, integers and booleans are JSON numbers and booleans, a value that is not valid stays a string. A repeated field is an array of strings, a repeated group an array of objects. Extra values are in `extra` (array). An unknown template has `values` (array) in place of named fields. The number text is written as received (no float conversion).

### D4. smartrest: functions for common messages

```go
func Device(name, deviceType string) Record                       // 100
func SupportedOperations(operations ...string) Record             // 114
func Measurement(fragment, series string, value float64, unit string) Record // 200
func Temperature(celsius float64) Record                          // 211
func CriticalAlarm(alarmType, text string) Record                 // 301
func MajorAlarm(alarmType, text string) Record                    // 302
func MinorAlarm(alarmType, text string) Record                    // 303
func WarningAlarm(alarmType, text string) Record                  // 304
func Event(eventType, text string) Record                         // 400
func PendingOperations() Record                                   // 500
func Executing(fragment string) Record                            // 501
func Failed(fragment, reason string) Record                       // 502
func Successful(fragment string, results ...string) Record        // 503
```

Everything else is `Row("211", 25, time.Now())`.

### D5. mqtt: exported API

```go
package mqtt

type Message = mqttmsg.Message

// AtMostOnce is the Message.QoS value that publishes with QoS 0.
const AtMostOnce = -1

type Endpoint int
const (
	Core    Endpoint = iota // Core MQTT, port 8883
	Service                 // MQTT Service, port 9883
)
func (e Endpoint) String() string // "core", "service"

type Options struct {
	Endpoint Endpoint
	ClientID string // required
	Auth     Auth   // default: the credentials of the client
	// URL replaces the address: mqtts://host:port, mqtt://host:port or wss://host/mqtt.
	URL string
	// OnStateChange is called when the connection changes its state.
	OnStateChange func(state stream.State, err error)
}

type Auth struct { /* unexported */ }
func Password(username, password string) Auth
func Certificate(cert tls.Certificate) Auth
func CertificateFiles(certFile, keyFile string) Auth

func Connect(ctx context.Context, client *api.Client, opts Options) (*Conn, error)

type Conn struct { /* unexported */ }
func (c *Conn) Publish(ctx context.Context, msg Message) error
func (c *Conn) Subscribe(ctx context.Context, topics ...string) *stream.Stream[Message]
func (c *Conn) Close() error

type Error struct {
	Op       string // connect, publish, subscribe, connection
	Endpoint Endpoint
	ClientID string
	Topic    string // publish, subscribe
	Code     int    // reason code of the broker, 0 when there is none
	Reason   string
	Hint     string // what to do
	Err      error
}
func (e *Error) Error() string
func (e *Error) Unwrap() error

var (
	ErrNoCredentials        // nothing to log in with
	ErrNotAuthorized        // the broker refused the login
	ErrNotSupported         // the endpoint cannot do this; nothing was sent
	ErrSubscriptionRefused  // the broker refused a topic
	ErrPublishRefused       // the broker refused a message
	ErrReplaced             // the broker said that another client took over the client ID
	ErrConnectionLost       // the connection ended, the platform did not say why
	ErrClosed               // Close was called
	ErrSlowConsumer         // a stream was not read fast enough
)
```

This is the whole surface. No getters, no `Done`, no options for keep-alive (30 s), clean session (always) or time limits (see D8). They can be added later.

`Auth` implements `String`, `GoString` and `LogValue`. They show the kind and the username, never a password or a key. `Options` can therefore be logged.

### D6. mqtt: address and transport

| `URL` | Core | Service |
|---|---|---|
| empty, client base URL is https | TLS to `<host>:8883` | TLS to `<host>:9883` |
| empty, client base URL is http | plain to `<host>:1883` | plain to `<host>:2883` |
| `mqtts://`, `mqtt://` | the given host and port, a missing part is the default of the scheme | same |
| `wss://`, `ws://` | WebSocket, default path `/mqtt`, default port 443 or 80 | `ErrNotSupported` |

`tls://` and `tcp://` are accepted as other names for `mqtts` and `mqtt`. User information, a query or a fragment in the URL is an error, and no error text shows the URL. The port of the client's base URL is not used, because it belongs to HTTP.

The connection is opened by one internal function from the settings that `client.WebsocketDialer()` returns: TLS config (own CA, `InsecureSkipVerify`), proxy function and dial function. This way MQTT follows `--insecure`, custom certificates and proxies without a new export of `api`. A proxy is used through HTTP CONNECT or SOCKS5. The proxy function gets `https://<host>:<port>`, so `HTTPS_PROXY` and `NO_PROXY` apply. The TLS config is cloned, `ServerName` is set to the host, and `Certificates` holds the client certificate if there is one. A WebSocket uses the subprotocol `mqtt` and sends no Authorization header.

Without TLS a password is readable on the network. `Connect` writes one Warn record then, except for a loopback address.

### D7. mqtt: login

Order: `Options.Auth`, then the credentials in the context, then those of the client. From a client: a certificate if it has one, else username and password. Tokens are not accepted by any endpoint in any form, so a client with only a token gives `ErrNoCredentials` before any network traffic, with the hint "MQTT does not accept tokens (also after SSO). Use the username and password of a device, or a device certificate."

- Password: the MQTT username is `<tenant>/<user>`. A username without a tenant gets the tenant of the client; if the client has none, it is read once with `GET /tenant/currentTenant`. If that fails, the error says to give the username as `<tenant>/<user>`. A `device_` user is an ordinary user here.
- Certificate: the username is the tenant ID when it is known without a request, else empty. A password is never sent with a certificate, because Core refuses the login then. A certificate over a WebSocket is `ErrNotSupported`.

The common name of the certificate is not checked before connecting. It is used in the hint after a refusal.

### D8. mqtt: connect, publish, subscribe, close

**Versions.** Core uses MQTT 3.1.1 (protocol version set, no fall-back to 3.1). The Service uses MQTT 5. Clean session and clean start are always on.

**Connect** tries once and never retries by itself. Any reason code except 0 is a failure, also codes below 0x80 (Core answers an MQTT 5 connect with 0x01, which paho.golang would accept). Without a deadline in the context, dialing and login together have 30 s. The Service on port 2883 may not answer at all, so this limit is needed.

**Publish** is safe for concurrent use and returns after the acknowledgement (QoS 1 or 2) or after writing (QoS 0). PUBACK reason 0x10 (nobody is subscribed) is success: the Service sends it for SmartREST too. A message is never sent a second time by the SDK. When the connection is lost while a publish waits, it returns `ErrConnectionLost` and the hint says that the message may have arrived. While the connection is being restored, Publish fails at once with `ErrConnectionLost` and the hint says that nothing was sent. Without a deadline it waits at most 30 s for the acknowledgement. A context that ended before the call sends nothing. The end of the context ends a waiting Publish also while the network does not take the bytes: neither library watches the context then, so each request runs in its own goroutine, and the write timeout of Core is 10 s.

Checked before sending, `ErrNotSupported` or an ordinary error:

| Check | Core | Service |
|---|---|---|
| empty topic, or `+`, `#`, NUL in the topic | error | error |
| QoS 2 | allowed | `ErrNotSupported` |
| retained message | allowed (documented) | `ErrNotSupported` |
| payload | larger than 16184 bytes: `ErrNotSupported` (Core closes the connection without a reason) | larger than the maximum packet of the CONNACK: `ErrNotSupported` |
| topic that Core does not know | `ErrNotSupported`: Core acknowledges it and drops it silently | allowed |

Topics that Core knows have the first level `s`, `t`, `q`, `c`, `error`, `event`, `alarm`, `measurement`, `inventory`, `operation`, `devicecontrol` or `identity`. The list is one variable. For another topic the hint says "free topics need the MQTT Service (mqtt.Service)".

**Subscribe** asks for QoS 1, waits for the acknowledgement (at most 30 s) and returns the stream. It never returns nil. When it fails, the stream has the error in `Err()` at once, and `Items` yields it once. This needs the new field `stream.Config.Err error`: a stream that starts with an error. No topic, or an invalid filter, is an error. If one of several topics is refused, the stream fails and the granted ones are given up. A stream that closes, or whose context ends, leaves its topics; the last stream of a topic sends UNSUBSCRIBE. A second stream for a topic that is already subscribed does not send SUBSCRIBE again, so it does not cause the platform to send pending operations again. The godoc says that the second one sees only what arrives from then on.

The connection reads messages in one goroutine and gives each message to every stream with a matching filter, in the order of arrival. Each stream has a buffer of 1024 messages. A full buffer ends that stream with `ErrSlowConsumer`; the others and the connection go on. The stream is registered before SUBSCRIBE is sent, so a message that arrives with the acknowledgement is not lost. SUBSCRIBE and UNSUBSCRIBE of one connection run one after the other, and waiting for the turn ends with the context too. After a canceled SUBSCRIBE the topics are unsubscribed, because the broker may still have granted them and would send operations to nobody.

**Close** sends DISCONNECT, waits at most 2 s, ends every stream without an error, ends a waiting Publish with `ErrClosed`, and returns nil on the second call. No goroutine is left (tested with goleak or the existing goroutine check). The end of the context of `Connect` does not close the connection; the godoc says to call Close.

Two clients with one client ID can also look like this on Core: both stay connected, and only the newer one gets operations. The SDK cannot see that. The package doc and the hint of `Subscribe` mention it.

### D9. mqtt: when the connection is lost

| What happened | State | Streams end with |
|---|---|---|
| DISCONNECT 0x98 (Service, MQTT 5) | `StateRejected`, no reconnect | `ErrReplaced` |
| the platform closed the connection in an orderly way: EOF, or WebSocket close 1000 | `StateRejected`, no reconnect | `ErrConnectionLost`, hint: "probably another client connected with the client ID ..." |
| DISCONNECT 0x88, 0x89 or 0x8B (unavailable, busy, shutting down), timeout, reset, no answer to a ping, WebSocket close other than 1000 | `StateReconnecting` | nothing, they go on |
| any other DISCONNECT reason of 0x80 or more | `StateRejected` | `ErrConnectionLost` with code and reason |

Core closes the older connection of a client ID with a plain EOF after about 0.5 s, and it does not say why. If both clients reconnected after that, they would push each other out forever. So an orderly close is always final. The cost: a restart of the platform that ends connections in an orderly way ends the connection too. A program that must run on calls `Connect` again, and the docs show a loop with a pause of at least 30 s.

Reconnect: wait 1 s, then double up to 30 s, each with up to 20 percent of jitter. After a reconnect, all topics are subscribed again before `StateConnected`. Final (`StateRejected`) are: a refused login, a refused topic, and a loss that comes within 30 s after a successful reconnect. The last rule stops a fight that is caused by resets. There is no limit for the number of attempts while the network is down; the caller ends it with Close.

`OnStateChange` gets `StateConnected` after the first login too, is called one call at a time, in order, from a goroutine of the connection, and must not block. `StateClosed` comes once, after Close. Use a small queue like `pkg/c8y/internal/statequeue`.

### D10. mqtt: errors and hints

The text is `mqtt <op> <endpoint> as "<client id>": <reason> (code <n>). <hint>`. No password, token or key is ever part of an error, also not of a wrapped one. The hints are in one table in `hints.go`:

| Case | Error | Hint (meaning, the text may be edited) |
|---|---|---|
| Core code 5, password | ErrNotAuthorized | the username (`<tenant>/<user>`) or password is wrong, or a permission is missing: the platform does not say which |
| Core code 5, certificate | ErrNotAuthorized | the certificate is not trusted, or its common name (`<cn>`) is not the client ID (`<id>`). The second part only when they differ |
| Core code 2 or Service 0x85, 0x87 and 0x02 with a certificate | ErrNotAuthorized | the same |
| Service 0x87, user | ErrNotAuthorized | wrong username or password, or the user lacks ADMIN for "Mqtt service" (device users do not need it) |
| Service DISCONNECT or CONNACK 0x9C, 0x9D, other codes | the code and its MQTT name | none |
| Core 0x01 | ErrNotSupported | Core supports MQTT 3.1.1 only |
| SUBACK 0x80 on Core for `s/ds`, `s/dt`, `s/dc/...` | ErrSubscriptionRefused | there is no device for this client ID yet. Send template 100 first, then subscribe |
| SUBACK 0x80 on Core, other topics | ErrSubscriptionRefused | Core supports SmartREST and JSON topics only |
| SUBACK or PUBACK 0x87 on the Service | ErrSubscriptionRefused or ErrPublishRefused | a user may only use SmartREST topics here. Use a device certificate for other topics |
| DNS, refused, timeout | the network error, reachable with errors.As | the port is closed or blocked; Core on 443 with `wss://<host>/mqtt`. For the Service: the tenant may not be subscribed to it |
| TLS failure | the TLS error | the CA is not trusted, or the port does not speak TLS |

A refused topic of paho.mqtt.golang is not an error of the token. Read `SubscribeToken.Result()` and compare with 0x80.

### D11. mqtt: dry run

When `api.IsDryRun(ctx)` is true, `Connect` checks the options and returns a connection that never dials. It needs no credentials. `Publish` runs the local checks and writes one Debug record `DRY RUN` with endpoint, client ID, topic, QoS and payload size (the payload itself is not logged). `Subscribe` returns a stream that ends at once without an error. `Close` returns nil. A dry-run context for a single `Publish` on a real connection sends nothing either.

### D12. mqtt: one internal interface

```go
// transport is one MQTT library. Its methods return errors of type *reasonError or network errors.
type transport interface {
	connect(ctx context.Context, conn net.Conn, login login) error
	publish(ctx context.Context, msg Message) error
	subscribe(ctx context.Context, topics []string) error
	unsubscribe(ctx context.Context, topics []string) error
	disconnect(ctx context.Context) error
}

type events struct {
	message func(Message)
	lost    func(error) // called once for each connect that succeeded
}
```

`core.go` implements it with paho.mqtt.golang: protocol version 4, `SetAutoReconnect(false)`, `SetConnectRetry(false)`, `SetResumeSubs(false)`, `SetOrderMatters(true)`, a memory store, an own open-connection function that returns the prepared `net.Conn`, the default publish handler as the only handler, and the library logs sent to the client logger at Debug. `service.go` implements it with `paho.Client` of paho.golang (not autopaho). Reconnect, reference counting, buffers, states, hints and local checks are above the interface and exist once. A new transport is made for each connect. Tests of the logic use a fake transport, tests of the adapters use the fake broker.

Library logs can hold a CONNECT packet. A test greps the log output of a login for the password.

### D13. The fake broker

`internal/pkg/fakeserver` starts it with `fs.StartMQTT()` (in-process: on first use of `fs.MQTTCoreURL()`, `fs.MQTTServiceURL()`; the binary: always) on loopback ports chosen by the system. The broker is a small one of the fake server itself, which reads and writes packets with the codecs of paho.mqtt.golang (3.1 and 3.1.1) and paho.golang (5). The design named `mochi-mqtt/server/v2`, but it cannot answer an MQTT 5 CONNECT with 0x01, keys clients by client ID only, so it cannot keep two connections of one ID, and takes a session over at once with another reason code. No state is shared between the endpoints, so one client ID can be connected to both, as on the platform.

Listeners: Core on TCP (TLS when the fake server uses TLS), Core as a WebSocket at `/mqtt` of the HTTP address, and the Service on TCP or TLS. With TLS, a client certificate is requested and checked against the CA of the fake tenant.

| Rule | Core | Service |
|---|---|---|
| versions | 3.1 and 3.1.1; MQTT 5 gets CONNACK 0x01 | 3.1.1 and 5 |
| 3.1 with a client ID longer than 23 | code 5 | not used |
| clean session false | accepted | v5: 0x83 "Persistent sessions are not supported."; 3.1.1: closed |
| login | `<tenant>/<user>` with the password of a stored user or stored device credentials. Missing tenant, unknown user, wrong password: code 5 | same; v5: 0x87 "Authentication failed" |
| a password together with a certificate | certificate wins only if the password is right, else code 5 | password ignored |
| certificate | CN must be the client ID (`d:<id>` counts as `<id>`), else code 5; over WebSocket: code 5 | CN must be the client ID, else code 2 (3.1.1) or 0x85 (v5, not observed) |
| a user who is not a device user | allowed | allowed only with the role `ROLE_MQTT_SERVICE_ADMIN` (the ID of the permission "Mqtt service" ADMIN was not checked, keep it in one constant) or for the admin user, else refused as above |
| QoS | 0 to 2 | 0 and 1; the CONNACK of v5 has maximum QoS 1, retain 0, maximum packet 133120 |
| topics of a user | SmartREST and JSON via MQTT topics. SUBSCRIBE to another: 0x80. PUBLISH to another: acknowledged and dropped | SmartREST topics only. v5: SUBACK and PUBACK 0x87 "Topic not permitted by the client's MQTT Service roles."; 3.1.1: SUBACK 0x80, PUBLISH closes the connection |
| topics of a certificate device | as above | any topic, PUBACK 0x10, nothing is ever delivered back or to another client |
| subscribe to `s/ds`, `s/dt`, `s/dc/x` without a device | 0x80, also for a device that is created later: the client has to subscribe again | granted (not checked live) |
| too large | 16184 bytes: connection closed | v5: DISCONNECT 0x95 "Size of the message sent was too large."; 3.1.1: closed |
| duplicate client ID | the older one is closed with no reason after 500 ms. The new one works at once | after 300 ms. v5: DISCONNECT 0x98 "SESSION_TAKEN_OVER"; 3.1.1: closed |
| `s/e` | QoS 0 | QoS 1 |

Unlike the REST fake, which accepts unknown users, the broker checks the password, because a wrong password is a main case of the tests. The bootstrap user of the fake (admin) works on both.

The "both connections stay" case of Core is a switch: `POST /_fake/mqtt/keepOlder?count=n` (n = -1 for all) and the method `fs.MQTT.KeepOlder(n)`. New operations go to the newer connection only, publishing works from both. Other controls: `POST /_fake/mqtt/drop?endpoint=core&clientId=x&mode=close|reset` (`fs.MQTT.Drop`) and `POST /_fake/mqtt/refuse?endpoint=...&code=5&count=1` (`fs.MQTT.Refuse`). `GET /_fake/mqtt/connections` lists endpoint, client ID, protocol version, username and subscriptions, for tests that count connections.

**SmartREST.** The broker reads rows with `smartrest.Parse` rules for upstream and writes them with `smartrest.Encode`. It calls the REST handlers in process (`handler().ServeHTTP` with an internal request), so events, realtime messages and validation are the ones of the REST fake. Processing modes `t/`, `q/` and `c/` are passed on in the header `X-Cumulocity-Processing-Mode`; the store ignores it as today.

- Topics: `s/us`, `t/us`, `q/us`, `c/us`, each also with `/<child>` (and deeper levels), and the matching `s/ds`, `s/dt` (alias, nothing is sent there) and `s/e`. JSON topics (`measurement/measurements/create` and others) are not supported: SUBACK is granted as on the platform, and a publish is reported in the log of the fake and answered on `s/e` with `50,,The fake server does not support JSON via MQTT`. It is never silence.
- First message without a device: a device is created with name `MQTT Device <id>`, type `c8y_MQTTDevice`, `c8y_IsDevice` and the external ID `c8y_Serial:<id>`. A child of the first level is created the same way (`<id>:<child>` as external ID, name `MQTT Device <child>`, type `c8y_MQTTChildDevice`). A deeper child must exist.
- Templates: 100, 101, 102, 104, 105, 107, 110 to 125, 140 to 143, 150, 200, 201, 210, 211, 212, 301 to 307, 400, 401, 402, 407, 500 to 507, 600 and 602. A valid row of 408 and other rows of the catalog that the fake does not implement get `50,<id>,The fake server does not support this template`. Alarms with the same type and an open status are counted up, as the platform does (reuse the REST handler). 117 does not replace an existing value.
- Operations: when a client subscribes to `s/ds`, its PENDING operations that were not delivered yet are sent; an operation created later is sent to the subscribed connection (the newest, when there are two). Each is sent once, with QoS 1, and stays PENDING. 500 sends all PENDING ones, oldest first, as rows of one message, and nothing when there are none. Operations of a child arrive on the root's `s/ds` with the external ID of the child as `device`. Mapping: c8y_Restart 510, c8y_Command 511, c8y_Configuration 513, c8y_Firmware 515 (525 with a dependency), c8y_SoftwareList 516, c8y_MeasurementRequestOperation 517, c8y_Relay 518, c8y_RelayArray 519, c8y_UploadConfigFile 520 (526 with a type), c8y_DownloadConfigFile 521 (524 with a type), c8y_LogfileRequest 522, c8y_CommunicationMode 523, c8y_SoftwareUpdate 528 (529 when an entry has a type), c8y_RemoteAccessConnect 530, c8y_DeviceProfile 527. An operation without a mapping is not sent (as on the platform) and logged by the fake.
- 501, 502, 503 change the oldest operation with that fragment (501: PENDING, 502 and 503: EXECUTING). 504, 505, 506 take the ID. 503 with a parameter for c8y_Command stores `c8y_Command.result`.
- Connection status: `c8y_Connection` becomes CONNECTED after a message was processed on Core, DISCONNECTED about 60 s after the connection ended (at once in the fake, documented as a difference), and is never changed by the Service or by a connect or subscribe alone.

Texts on `s/e`, exactly:

| Case | Row |
|---|---|
| the first field is no known template of the direction | `40,<first field>,No static template for this message id` |
| a required value is missing | `41,<id>,requires '<n>' value: <name>` or `requires '<n>' values: <names joined with ", ">` |
| a value is not a number | `41,<id>,value is not a number` |
| 100 for an existing device | `41,100,Device already existing` |
| open quote | `50,,Error of type: SuperCsvException with message: unexpected end of file while reading quoted column beginning on line 1 and ending on line 1` |
| 504, 505, 506 with an unknown ID | `50,<id>,Error of type: DeviceControlServiceException with message: Finding device data from database failed` |

`<n>` is the number of required values, and the names are the ones of the live answers: `temperature` for 211, `fragment, series, value` for 200, `type` for 301. Where the platform text was not observed, the catalog field names are used and the coverage page says so. Silent on `s/e`, as on the platform: a bad time (the current time is used), a bad severity in 305, 306 for a missing alarm, 501 without an operation, an empty message. The fake logs each of these at Info with "ignored like the platform", so a developer sees it. Two bad rows give two messages. Good rows of a message with a bad row are still processed.

**Two tenants.** `fakeserver.Options` (or setters before start) and `c8y-fakeserver --tenant t67890 --domain other.example.com` replace the literals `t12345` and the domain name. The default values do not change. `GET /tenant/currentTenant` returns them. The stores compare the tenant of paths with the configured one.

**The binary** prints, after `C8Y_HOST=<url>`, the lines `MQTT_CORE_URL=mqtt://127.0.0.1:<port>` and `MQTT_SERVICE_URL=mqtt://127.0.0.1:<port>` (`mqtts://` with `--tls`). Scripts that read `C8Y_HOST` by name are not affected; check that every reader in both repositories does. New flags: `--mqtt-core-addr`, `--mqtt-service-addr` (default `127.0.0.1:0`), `--tenant`, `--domain`.

### D14. Live tests

A test file with the tag of the live suite, using the CI tenant, creates its own device user or device certificate through the existing helpers and removes everything again: Core login with TLS and `wss`, a measurement through 211, an `s/e` answer, a second login with the same client ID ends the first stream or stays silent (both are accepted, logged), an operation from REST to `s/ds` and back to SUCCESSFUL, the Service with a certificate, and the 602 comparison. Tests that need the Service skip when the toggle or the application is missing. They are written by SDK-B and run in the PR's live job only.

## Risks / Trade-offs

- [An orderly close ends the connection although it was only a restart of the platform] → the error says it, and the docs show the loop. A silent fight between two clients is worse.
- [Two MQTT libraries] → only in programs that import `mqtt`. When Core supports MQTT 5, `core.go` can go without a change of the API.
- [The catalog gets old] → the live test logs differences to 602, unknown templates still work with `Row`.
- [The own fake broker has less of MQTT than a real broker] → it has only what the two client libraries send. The live tests check the platform.
- [`t12345` literals] → replace them with one accessor in a separate commit, so the review is easy.

## Migration Plan

SDK-A first (it does not depend on anything), then SDK-B, then the CLI pins the merged head. Nothing is removed. Rollback is a revert of the PR.

## Open Questions

None that block. Facts that were not checked live are named above ("not observed", "not checked live") and go into docs/maintainers/FAKESERVER_COVERAGE.md.
