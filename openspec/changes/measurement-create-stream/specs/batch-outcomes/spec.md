## ADDED Requirements

### Requirement: A measurement stream reports the input position of a failure
`measurements.Service.CreateManyStream` SHALL send the items of `CreateManyStreamOptions.Items` as measurement collections of at most `BatchSize` items (100 when 0), yield each created measurement in input order, and end at the first failed batch with one `*core.BatchError` whose `Offset` is the input position of the first item of that batch. A device reference that is not an id SHALL be resolved once per stream.

#### Scenario: Three batches
- **WHEN** a caller streams 250 items with `BatchSize: 100` to the fake server
- **THEN** three POST requests are sent and 250 measurements are yielded

#### Scenario: Failure in the second batch
- **WHEN** the fake server answers the second request with a 422 that names item 30
- **THEN** the stream yields 100 measurements, then a `*core.BatchError` with `Offset` 100, `Index` 30 and `Applied` `BatchAppliedNone`, and sends no third request

#### Scenario: One lookup per reference
- **WHEN** all 250 items have `Source: "name:dev01"`
- **THEN** one device lookup is sent for the whole stream
