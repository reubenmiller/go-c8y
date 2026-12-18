## ADDED Requirements

### Requirement: Installing before the tag is documented
Until v2.0.0 is tagged, the README SHALL say how to depend on a commit of the `v2` branch (`go get .../pkg/c8y/api@<commit>`, the pseudo-version Go writes, that a branch name does not work) and that the Go 1.27 requirement can make `go get` download a toolchain and raise the go directive. The PR that tags v2.0.0 SHALL remove the section.

#### Scenario: Install section
- **WHEN** the doc test reads README.md on the `v2` branch before the tag
- **THEN** the install section has `@<commit>`, `pseudo-version`, `GOTOOLCHAIN` and `1.27`

### Requirement: The docs state what a dry run, a retry count and a get-or-create do
README.md SHALL say that a dry run sends no request except the lookups of references and of a `GetOrCreate`, that a list or `ListAll` yields nothing in a dry run, and that a dry-run create returns a value with `ID() == core.DryRunID`. The godoc of `RetryOptions.Count` SHALL say that any count above 0, 3 included, retries a refused connection. The godoc of every `GetOrCreate` that sets `Meta["found"]` (the 12 of the inventory family and the repository services: managedobjects, devices, agents, devicegroups, deviceprofiles, smartgroups, configuration, firmware items, versions and patches, software items and versions) SHALL name `op.StatusCreated` and `op.StatusOK`, say that `Meta["found"]` is a `bool`, and say that a dry-run create has the id `core.DryRunID`. The godoc of `identity.Service.Create` SHALL say that `IgnoreConflict` also accepts an external id bound to another managed object, and how to check it.

#### Scenario: Dry run in the README
- **WHEN** the doc test reads README.md
- **THEN** it has no sentence that says a dry run returns no data, and it names `core.DryRunID`

#### Scenario: Dry-run ListAll
- **WHEN** a test runs `client.DeviceGroups.ListAll(api.WithDryRun(ctx, true), devicegroups.ListOptions{})` against the fake server
- **THEN** the iterator yields nothing and the fake server records no request, as the README says

#### Scenario: GetOrCreate godoc
- **WHEN** a test reads the doc comments of these 12 `GetOrCreate` methods with go/doc
- **THEN** each has `op.StatusCreated`, `core.DryRunID` and `Meta["found"]`

### Requirement: Series parameters are documented from the platform
The godoc of `measurements.ListSeriesOptions` SHALL say that `AggregationInterval` takes a number of 1 to 999 and a unit (`s`, `m`, `h`, `d`, `w`, `M`, `q`, `y`), that other values such as `MINUTELY` are answered with 422, that it wins over `AggregationType`, and that buckets are keyed by their start in UTC; that `AggregationType` is the legacy form; and what `AggregationFunction` returns by default. No example of the godoc or of examples/measurement-series SHALL use a value the platform refuses.

#### Scenario: The godoc example
- **WHEN** a test reads the doc comment of `AggregationInterval`
- **THEN** it has `"1h"` and does not offer `"MINUTELY"` as a value

#### Scenario: The example program
- **WHEN** examples/measurement-series runs against the fake server with `-source` set to a device for which the test stored values of the default series (`cgroup-mosquitto.memory` and `cgroup-mosquitto.percent-cpu`) in the last 20 days, and the other flags at their defaults (the default source `ext:c8y_Serial:rmi_demo_param` is not in the seed data)
- **THEN** it prints at least one row of values

### Requirement: Notification 2.0 messages and subscriptions are documented
The godoc of `notification2.StreamData` and `notification2.Message` SHALL document `Identifier`, `Description`, `Action` and the payload. The api/notification2 package doc SHALL document `SubscriptionFilter.TypeFilter`, say that a service that writes items of the APIs it reads should filter its own types, and, after the live check L1, say what a `mo` subscription on a group delivers per API with a recipe for the APIs that do not cover children. Each statement about the platform SHALL name its source (the OAS or L1) in the PR that adds it.

#### Scenario: Field docs
- **WHEN** a test reads the doc comments of the fields of `notification2.StreamData` with go/doc
- **THEN** `Identifier`, `Description` and `Action` each have a comment

#### Scenario: Own writes filtered
- **WHEN** the notification2-microservice example runs against the fake server and its handler writes a summary event for every event it gets
- **THEN** it gets no summary event back, because its subscription has a `TypeFilter`

### Requirement: The device-agent example follows its recipe
`examples/device-agent` SHALL subscribe, list the pending operations once, read the stream, and list them again on `StateConnected` after `StateReconnecting`, as docs/OBSERVABILITY.md says. The recipe SHALL say what to do when the subscription is rejected because the device is gone, and how to stop on Ctrl-C.

#### Scenario: An operation created during a drop
- **WHEN** the example runs against the fake server with `--realtime-subscribe-delay 150ms`, a test drops the realtime websocket with the control endpoint, creates an operation for the agent while the client reconnects, and waits
- **THEN** the example handles that operation once and reports it SUCCESSFUL

### Requirement: Example links work outside the repository
A README link to an example that has its own go.mod SHALL be an absolute URL of the repository, and the README SHALL say that these examples are not in the module download. The README of each example SHALL describe that example.

#### Scenario: Link check
- **WHEN** the doc test lists the examples with a go.mod and reads the links of README.md
- **THEN** each of them is linked with `https://github.com/reubenmiller/go-c8y/tree/v2/examples/`

#### Scenario: The notification2-microservice README
- **WHEN** the doc test reads examples/microservice/notification2-microservice/README.md
- **THEN** it does not have `helloworld` and has no line that is only `c8y`

### Requirement: Group trees have a recipe
The childassets and devicegroups package docs SHALL say how to tell a device group, a subgroup and a device apart (`c8y_IsDeviceGroup`, the type `c8y_DeviceSubgroup`, `c8y_IsDevice`), that the platform does not add `c8y_IsDeviceGroup` to an object of type `c8y_DeviceSubgroup`, and SHALL have a `package main` recipe that walks a group tree level by level with `bygroupid` and a guard against cycles.

#### Scenario: The recipe runs
- **WHEN** the recipe runs as a test against the fake server with a group, a subgroup made by `DeviceGroups.Create` with the type `c8y_DeviceSubgroup`, two devices and a cycle from the subgroup back to the group
- **THEN** it returns the two devices once each and stops

### Requirement: The Info records of a lost realtime connection are listed
docs/OBSERVABILITY.md SHALL list every record that the realtime client logs at Info or above when a connection is lost, `Failed to send JSON message` included.

#### Scenario: The list
- **WHEN** the doc test reads docs/OBSERVABILITY.md
- **THEN** the list of records of a lost connection has `ws ReadJSON`, `Handling connection error. You need to reconnect`, `Failed to send JSON message` and `Retrying`
