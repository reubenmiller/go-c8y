# time-series-paging Specification

## Purpose
How the time keyset `ListAll` of measurements, operations, events and alarms walks the pages in the order the platform returns, and how the fake server orders the same entities. Applied by the archived change paging-and-composite-correctness (round 8, PR 8b, checked by a live test).
## Requirements
### Requirement: The keyset walk follows the platform order
`ListAll` of measurements, operations, events and alarms with the time keyset strategy SHALL yield every item that the offset walk with the same options yields, once each and in the same order. The platform honors `revert` only for a range query (`DateFrom` or `DateTo` set). The keyset SHALL map the options to the order the platform returns. In a range query: measurements and operations oldest first for `Revert == false` and newest first for `Revert == true`; events newest first for `Revert == false` and oldest first for `Revert == true`. Without a range: measurements and events newest first, operations oldest first, whatever `Revert` says. Alarms are always newest first. The first request of a walk SHALL be the request that the same options sent before this change (the caller's `Revert`); the pages after it carry a date bound, so they send the `revert` value that keeps the order of the first page.

#### Scenario: Measurements oldest first
- **WHEN** the fake server has 23 measurements of device 12 at distinct times and a caller iterates `client.Measurements.ListAll(ctx, measurements.ListOptions{Source: "12", DateFrom: from, DateTo: to, PaginationOptions: pagination.PaginationOptions{PageSize: 5}})`
- **THEN** it yields 23 measurements, each id once, oldest first, and every request has `revert=false`

#### Scenario: Measurements newest first
- **WHEN** the same walk sets `Revert: true`
- **THEN** it yields the 23 measurements newest first, each id once, and every request has `revert=true`

#### Scenario: Without dates
- **WHEN** a caller iterates `client.Measurements.ListAll` without dates and `Revert: false`, page size 5
- **THEN** it yields every measurement once, newest first (the platform ignores `revert` without a range); the first request has `revert=false` and no date, the next ones a `dateTo` and `revert=true`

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
The fake server SHALL honor `revert` only when the request has `dateFrom` or `dateTo`. In a range query it SHALL return measurements and operations oldest first unless `revert=true`, and events newest first unless `revert=true`. Without a range it SHALL return measurements and events newest first and operations oldest first. Alarms are newest first whatever `revert` says.

#### Scenario: Order of measurements
- **WHEN** a test lists the measurements of device 12 with `pageSize=5` and no `revert`, once with `dateTo` and once without
- **THEN** the fake server returns the five oldest measurements, oldest first, with `dateTo`, and the five newest, newest first, without

#### Scenario: Alarms ignore revert
- **WHEN** a test lists alarms with `revert=true`
- **THEN** the fake server returns them newest first

