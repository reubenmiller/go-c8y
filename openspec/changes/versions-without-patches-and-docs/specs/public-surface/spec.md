## ADDED Requirements

### Requirement: The series name rule is documented
The godoc of `jsonmodels.MeasurementSeries.GetValuesForSeriesByName` SHALL say that the argument is the series name of the answer (`Series.Name`), not the `fragment.series` form of `measurements.ListSeriesOptions.Series`, that the first series with that name wins when two fragments share it, and how to read one of them (`GetSeries` for the index, then `GetValuesForSeries`).

#### Scenario: The godoc
- **WHEN** a test reads the doc comment of `GetValuesForSeriesByName` with go/doc
- **THEN** it has `Series.Name`, `first` and `GetValuesForSeries`

#### Scenario: Two fragments with one series name
- **WHEN** the fake server has values of `c8y_Inlet.T` (10) and `c8y_Outlet.T` (20) for one device, and a test calls `client.Measurements.ListSeries` with both series and then `GetValuesForSeriesByName("T")`
- **THEN** it gets the values of the first series of the answer, and `GetValuesForSeries` with the index of the `c8y_Outlet` entry of `GetSeries()` gets the values 20, as the godoc says

### Requirement: The README leads to the packages and the long-running consumer
The README import table SHALL list `api/core`, `api/authentication` and `github.com/reubenmiller/go-c8y/v2/pkg/microservice` with what each holds. The README realtime section and the api/notification2 package doc SHALL name `microservice.SubscribeNotifications` for a long-running consumer (reconnect with a fresh token, create the subscription again, acknowledge after the handler) and SHALL say how a service with one tenant gets its tenant (`C8Y_TENANT` with `PER_TENANT` isolation; `GetServiceUser("")` after `Bootstrap`).

#### Scenario: Import table
- **WHEN** the doc test reads the import table of README.md
- **THEN** it has rows for `api/core`, `api/authentication` and `pkg/microservice`

#### Scenario: Pointers to the consumer
- **WHEN** the doc test reads the realtime section of README.md and the package doc of `pkg/c8y/api/notification2`
- **THEN** both name `SubscribeNotifications`, and the README names `C8Y_TENANT` and `GetServiceUser`

#### Scenario: The tenant of a single-tenant service
- **WHEN** a test sets `C8Y_MICROSERVICE_ISOLATION=PER_TENANT` and `C8Y_TENANT=t100` with the bootstrap variables of the fake server, calls `microservice.New` and `Bootstrap`, then `GetServiceUser("")`
- **THEN** the service user has the tenant `t100`, as the README says

### Requirement: Notification 2.0 docs match the live check
The README realtime section and the godoc of `microservice.SubscribeNotifications` SHALL NOT say that a deleted subscription is rejected; they SHALL say that a deleted subscription leaves the stream open and quiet (live check L1, fact 3) and point to the api/notification2 package doc. The godoc of `notification2.Message.Payload`, `notification2.StreamData.Data` and the api/notification2 package doc SHALL say that the payload of an alarm UPDATE has no `source.name` (L1, fact 2).

#### Scenario: Deleted subscription sentences
- **WHEN** the doc test reads README.md and the doc comment of `SubscribeNotifications`
- **THEN** neither has "after the subscription was deleted" or "because it was deleted", and both have "quiet"

#### Scenario: Update payload
- **WHEN** a test reads the doc comments of `Message.Payload` and `StreamData.Data` with go/doc
- **THEN** each says that an alarm UPDATE has no `source.name`

### Requirement: Repository writes say what happens to the binary
The godoc of `Upsert` of `firmwareversions`, `softwareversions` and `firmwarepatches` SHALL say that a `File` is always uploaded as a new binary, also when its bytes are the same, which updates are skipped, and when the old binary is deleted. The godoc of `Delete` of these three services and of `firmwareitems` and `softwareitems` SHALL say that the binary uploaded for a version or a patch is a separate managed object which the delete leaves, also with `ForceCascade`, and how to delete it.

#### Scenario: Upsert godoc
- **WHEN** a test reads the doc comment of the three `Upsert` methods with go/doc
- **THEN** each says that a `File` is always uploaded

#### Scenario: Upsert with the same file twice
- **WHEN** a test calls `client.Repository.Firmware.Versions.Upsert` twice with the same `File` path against the fake server
- **THEN** the second call sends a new binary upload and an update, and the fake server holds one binary of that version afterwards

#### Scenario: Delete godoc
- **WHEN** a test reads the doc comment of the five `Delete` methods with go/doc
- **THEN** each names `Binaries.Delete`

### Requirement: Small docs of round 11 are in place
The binaries package doc SHALL have a `Download` example. The godoc of `op.Meta.HasNextPage` SHALL say that it reports only a next link, which the platform sends also with the last page, so it is true on the last page, and that the last page is the first one with fewer items than the page size, or an empty one. docs/GROUP_TREES.md SHALL have a recipe for the alarms and the operations of a group tree that says operations have no group filter on the platform. The godoc of `realtime.Client.SetOnStateChange` SHALL say that a call replaces the earlier function. The godoc of the list methods that take a group or device id SHALL say that a missing id gives an empty list, not an error.

#### Scenario: Doc checks
- **WHEN** the doc test reads the package doc of `pkg/c8y/api/binaries`, the doc comments of `Meta.HasNextPage` and `SetOnStateChange`, and docs/GROUP_TREES.md
- **THEN** they have `Download(`, `last page`, `fewer items`, `replaces` and a section on alarms and operations with `DeviceID`

#### Scenario: A full last page
- **WHEN** the fake server has exactly 4 alarms and a test lists page 2 with page size 2
- **THEN** `Meta.HasNextPage()` is true, page 3 is empty, and `ListAll` with page size 2 yields 4 alarms, as the godoc says

#### Scenario: The recipe runs
- **WHEN** the recipe of docs/GROUP_TREES.md for alarms and operations runs as a test against the fake server with a group, a subgroup, two devices with one alarm and one operation each, and a device outside the group
- **THEN** it returns the two alarms and the two operations of the tree and nothing of the other device

#### Scenario: A missing id
- **WHEN** a test reads the doc comments of the alarms and operations list methods that take a device or group id with go/doc
- **THEN** each says that a missing id gives an empty list, not an error
