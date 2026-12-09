## ADDED Requirements

### Requirement: The keyset walk follows the platform order
`ListAll` of measurements, operations, events and alarms with the time keyset strategy SHALL yield every item that the offset walk with the same options yields, once each and in the same order. The keyset SHALL map the options to the order the platform returns: measurements and operations oldest first for `Revert == false` and newest first for `Revert == true`; events newest first for `Revert == false` and oldest first for `Revert == true`; alarms newest first. Every page SHALL carry the caller's `Revert` value (measurements always send `revert`; events and operations send it only when true), and the first request of a walk SHALL be the request that the same options sent before this change.

#### Scenario: Measurements oldest first
- **WHEN** the fake server has 23 measurements of device 12 at distinct times and a caller iterates `client.Measurements.ListAll(ctx, measurements.ListOptions{Source: "12", DateFrom: from, DateTo: to, PaginationOptions: pagination.PaginationOptions{PageSize: 5}})`
- **THEN** it yields 23 measurements, each id once, oldest first, and every request has `revert=false`

#### Scenario: Measurements newest first
- **WHEN** the same walk sets `Revert: true`
- **THEN** it yields the 23 measurements newest first, each id once, and every request has `revert=true`

#### Scenario: Operations
- **WHEN** the fake server has 12 operations of device 12 and a caller iterates `client.Operations.ListAll` with `DeviceID: "12"`, page size 5 and each `Revert` value
- **THEN** each walk yields the 12 operations once, in the order of the offset walk with the same options

#### Scenario: Events and alarms keep their order
- **WHEN** a caller iterates `client.Events.ListAll` (each `Revert` value) and `client.Alarms.ListAll` over 23 items at page size 5
- **THEN** each walk yields every item once, in the order of the offset walk

#### Scenario: First request unchanged
- **WHEN** a caller iterates `client.Measurements.ListAll` with `DateFrom: from`, `DateTo: to` and page size 5 in dry-run mode
- **THEN** the first request has the query `dateFrom`, `dateTo`, `pageSize=5`, `revert=false` and `source` with the caller's values, as before this change

#### Scenario: Live check
- **WHEN** the live test `TestLive_TimeseriesKeysetOrder` runs in the PR test-live job, with and without `DateFrom` and `DateTo`
- **THEN** for each entity and each `Revert` value the keyset walk and the offset walk yield the same ids in the same order

### Requirement: The fake server orders time series as the platform
The fake server SHALL return measurements and operations oldest first unless `revert=true`, events newest first unless `revert=true`, and alarms newest first whatever `revert` says.

#### Scenario: Default order of measurements
- **WHEN** a test lists the measurements of device 12 with `pageSize=5` and no `revert`
- **THEN** the fake server returns the five oldest measurements, oldest first

#### Scenario: Alarms ignore revert
- **WHEN** a test lists alarms with `revert=true`
- **THEN** the fake server returns them newest first
