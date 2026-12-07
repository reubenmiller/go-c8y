## ADDED Requirements

### Requirement: No unused exports
The public packages SHALL NOT export a symbol that has no supported use: the v1 measurement builders of package `model`, the `Decode*` helpers of package `api`, `api.NewBasicAuthString`, `api.KeyringName`, `api.HeaderAuthorization`, the request statistics (`StatsMap`, `NewStatsMap`, `CountRequests`, `CountByMethodAndPath`) and `notification2.ActionType` with its values SHALL be removed or unexported. Each removal SHALL be listed in the CHANGELOG with its replacement.

#### Scenario: Removed symbols
- **WHEN** a program references `model.SimpleMeasurementOptions`, `api.DecodeJSONBytes` or `api.NewStatsMap`
- **THEN** it does not compile, and the CHANGELOG names what to use instead

#### Scenario: Example without the request statistics
- **WHEN** CI builds `examples/pipeline`
- **THEN** it builds, and it counts its requests with its own `api.Middleware`

### Requirement: Measurement values have a builder
Package `model` SHALL provide `MeasurementFragment`, a `Fragment` built with `MeasurementValue(fragment, series, value, unit)` or `Series(fragment).Value(series, value, unit)...`, so that a measurement can be created without nested maps. `Value` SHALL return a copy. The fragment SHALL marshal with `encoding/json`, leave out an empty unit, and fail to marshal for a NaN or infinite value.

#### Scenario: One series
- **WHEN** a caller marshals `model.MeasurementValue("c8y_Temperature", "T", 21.5, "C")`
- **THEN** the JSON is `{"T":{"value":21.5,"unit":"C"}}` under the key `c8y_Temperature`

#### Scenario: Two series and reuse
- **WHEN** a caller builds `base := model.Series("c8y_Power")`, then `a := base.Value("L1", 1, "W")` and `b := base.Value("L2", 2, "W")`
- **THEN** `a` holds only `L1` and `b` holds only `L2`

#### Scenario: Not a number
- **WHEN** a caller creates a measurement whose fragment holds `math.NaN()`
- **THEN** the create fails before the request with `Retryable` false

### Requirement: Views print as JSON
Every `jsonmodels` view SHALL print its JSON document with `fmt` (`String`) and SHALL log it as JSON with `log/slog` (`LogValue`), through the methods of `jsondoc.JSONDoc` that every view embeds.

#### Scenario: Print an alarm
- **WHEN** a caller writes `fmt.Println(alarm)` with `alarm` a `jsonmodels.Alarm` read from `{"id":"1"}`
- **THEN** the output is `{"id":"1"}`

#### Scenario: Log an alarm
- **WHEN** a caller logs `slog.Any("alarm", alarm)` with a `slog.JSONHandler`
- **THEN** the record holds `"alarm":{"id":"1"}`, not a string and not a byte list

### Requirement: Realtime actions have constants
Package `stream` SHALL declare the untyped constants `ActionCreate`, `ActionUpdate` and `ActionDelete`, which work with `stream.Options.Actions` and with the `Action` field of the realtime and the Notification 2.0 messages.

#### Scenario: Filter by action
- **WHEN** a caller subscribes with `stream.Options{Actions: []string{stream.ActionCreate}}` to a realtime test stream that sends a CREATE and an UPDATE
- **THEN** the caller reads only the CREATE message, and `msg.Action == stream.ActionCreate` is true
