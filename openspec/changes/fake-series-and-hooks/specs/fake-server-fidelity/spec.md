## ADDED Requirements

### Requirement: Measurement series have the platform's shape
The fake server SHALL answer `GET /measurement/measurements/series` from the stored measurements of `source` in the date range with `values` keyed by time and one entry per series in the order of `series`, a `series` list with `name`, `type` and the `unit` of the measurements, and `truncated`. Without aggregation the keys SHALL be the measurement times with `min` and `max` equal to the value. With `aggregationInterval` (which SHALL win over `aggregationType`) or `aggregationType` the keys SHALL be the starts of the buckets in UTC, and the entries SHALL hold the functions of `aggregationFunction`, or `min` and `max` without it. A series without a value at a key SHALL be `null`. An `aggregationInterval` that is not an integer of 1 to 999 followed by `s`, `m`, `h`, `d`, `w`, `M`, `q` or `y` SHALL be answered with 422 and the message `Invalid aggregation interval: <value>`; an `aggregationType` other than `MINUTELY`, `HOURLY` and `DAILY` SHALL be answered with 400 and the platform's message.

#### Scenario: Raw values keyed by time
- **WHEN** a test stores `c8y_Temperature.T` values 20, 21, 22, 23 and 24 with unit `C` for device D at 2026-12-10T15:11:20Z to 15:15:20Z, one per minute (the data of the live probe), and calls `client.Measurements.ListSeries` for D over that range without aggregation
- **THEN** `values` has the five keys `2026-12-10T15:11:20.000Z` to `2026-12-10T15:15:20.000Z`, each `[{"min":v,"max":v}]` with the value of that time, `series` is `[{"name":"T","type":"c8y_Temperature","unit":"C"}]` and `GetValuesForSeriesByName` returns the five values

#### Scenario: Minute buckets three ways
- **WHEN** the same call is made with `AggregationType: types.MeasurementAggregationTypeMinutely`, with `AggregationInterval: "1m"` and with `AggregationInterval: "60s"`
- **THEN** the three answers are equal and have the keys `15:11:00.000Z` to `15:15:00.000Z`

#### Scenario: Larger intervals
- **WHEN** the call is made with `AggregationInterval: "5m"` and with `"1h"`
- **THEN** the first answer has the keys `15:10:00.000Z` with min 20 and max 23 and `15:15:00.000Z` with min 24 and max 24, and the second has the one key `15:00:00.000Z` with min 20 and max 24

#### Scenario: Interval wins over type
- **WHEN** the call is made with `AggregationType` HOURLY and `AggregationInterval: "1m"`
- **THEN** the answer has 1-minute buckets

#### Scenario: Functions
- **WHEN** the call is made with `AggregationInterval: "1h"` and `AggregationFunction` avg and count
- **THEN** the one entry is `{"avg":22,"count":5}` and has no `min` or `max`

#### Scenario: Wrong interval
- **WHEN** the call is made with `AggregationInterval: "MINUTELY"`
- **THEN** the result fails with status 422 and its error message is `Invalid aggregation interval: MINUTELY`

#### Scenario: Wrong type
- **WHEN** a raw request has `aggregationType=bogus`
- **THEN** the answer is 400 with the error `measurements/Bad Request` and the message `The aggregationType param value is incorrect. Possible values: [HOURLY, DAILY, MINUTELY]`

#### Scenario: Two series in a stable order
- **WHEN** a test stores `c8y_Temperature.T` at 15:11:20Z and 15:12:20Z and `c8y_Humidity.H` at 15:12:20Z only, and calls the endpoint twice with `series=c8y_Temperature.T&series=c8y_Humidity.H`
- **THEN** both answers list T before H, the key `15:11:20.000Z` is `[{"min":..,"max":..},null]`, and the two answers are equal

### Requirement: The Notification 2.0 token lifetime follows the request
The fake server SHALL sign a token of `/notification2/token` with the expiry `expiresInMinutes` of the request after the time of issue, 1440 minutes when the request has none, unless a test set another lifetime with `Notification2.SetTokenLifetime`. An upgrade with an expired or invalid token SHALL be answered as the platform answers an invalid token.

#### Scenario: One-minute token
- **WHEN** a test calls `client.Notification2.CreateToken` with `ExpiresIn` of one minute and decodes the token with the key of the server
- **THEN** `exp` is 60 seconds after `iat`

#### Scenario: Default lifetime
- **WHEN** the token request has no `expiresInMinutes`
- **THEN** `exp` is 1440 minutes after `iat`

### Requirement: A refused Notification 2.0 upgrade looks like the platform's
The fake server SHALL answer a refused upgrade of `/notification2/consumer/` because of its token with an HTML error page (`Content-Type: text/html;charset=iso-8859-1`) whose `<title>` is `Error <status> <message>`: 401 for a token it cannot verify or that has expired, 400 with the message `Invalid query params: JWT String argument cannot be null or empty.` for an empty token.

#### Scenario: Malformed token
- **WHEN** a raw upgrade request has `token=invalidtoken`
- **THEN** the answer is 401 with an HTML body whose title starts with `Error 401 Failed to create producer/consumer:`

#### Scenario: Empty token
- **WHEN** a raw upgrade request has an empty `token`
- **THEN** the answer is 400 with an HTML body whose title is `Error 400 Invalid query params: JWT String argument cannot be null or empty.`

### Requirement: Notification 2.0 subscriptions apply their type filter and child APIs
The fake server SHALL deliver a notification only when the `typeFilter` of the subscription, if any, matches the `type` of the item: a single type, quoted or not, or an `or` expression of quoted types. A subscription in the `mo` context with `alarmsWithChildren` or `eventsWithChildren` SHALL deliver the alarms or events of its source and of every descendant of the source (child assets, child devices and child additions, through every level). The other APIs of the `mo` context SHALL deliver only the items of the source.

#### Scenario: Type filter
- **WHEN** a subscription in the `tenant` context has the API `events` and `typeFilter` `'app_Input' or 'app_Other'`, and a test creates events of the types `app_Input`, `app_Summary` and `app_Other`
- **THEN** the consumer gets the first and the third event only

#### Scenario: Alarms of a group's devices
- **WHEN** group G has subgroup S, S has device D, a subscription in the `mo` context for G has the APIs `alarmsWithChildren` and `measurements`, and a test creates an alarm and a measurement for D
- **THEN** the consumer gets the alarm and not the measurement

### Requirement: Tests can drop and refuse websockets on demand
The fake server SHALL accept, without authorization, `POST` requests under `/_fake/` that drop every realtime websocket, drop the Notification 2.0 websockets of every subscription or of one, refuse the next upgrades of either endpoint with a status, a message and a body format, and fail the next token requests with a status; a `count` below 0 SHALL apply to every later request and 0 SHALL clear the fault. The same actions SHALL be methods of the in-process server (`Realtime.DropConnections`, `Realtime.FailUpgrades`, `Notification2.DropConnections`, `Notification2.FailUpgrades`, `Notification2.FailTokens`).

#### Scenario: Drop a realtime connection from another process
- **WHEN** a client of the binary streams `/operations/<agent id>` and a script sends `POST /_fake/realtime/drop`
- **THEN** the realtime client reports `StateReconnecting` and then `StateConnected`, and an operation created after that reaches the stream

#### Scenario: Refuse a Notification 2.0 reconnect
- **WHEN** a Notification 2.0 stream is connected, a script sends `POST /_fake/notification2/rejectUpgrades?status=403&count=-1&message=Access%20Denied&format=json` and then `POST /_fake/notification2/drop`
- **THEN** the stream ends with an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true, and the error text has `403` and `Access Denied`

#### Scenario: Fail the token request
- **WHEN** a script sends `POST /_fake/notification2/failTokens?status=404&count=1` and a client renews its token
- **THEN** the token request gets 404 once and the next one succeeds

### Requirement: The binary's help says what the fake holds
`c8y-fakeserver -help` SHALL print the flags, the default tenant `t12345`, the user `admin` and the password `admin-pass`, the seed data (the devices `TestDevice001` and the three thin-edge.io devices, the applications, the user groups and the alarms), the control endpoint and a pointer to docs/OFFLINE_TESTING.md.

#### Scenario: Help
- **WHEN** a test runs the `main` of c8y-fakeserver with `-help`
- **THEN** the output contains `admin-pass`, `TestDevice001`, `/_fake/` and `OFFLINE_TESTING.md`
