# public-surface Specification

## Purpose
What the module exports and how a reader finds it: utility code kept internal, one microservice constructor, a package comment for every public package and a doc comment for every exported identifier, and examples which can be copied and still run offline.
## Requirements
### Requirement: Utility code is internal
The module SHALL NOT export the packages `proxy`, `encoding`, `matcher`, `wsurl`, `zipUtilities` (now `ziputil`), `encrypt`, `mapbuilder`, `wsconnadapter` and `tools/microservice_builder`; they SHALL live under `internal/` or be deleted when nothing imports them. The packages `certutil`, `password`, `oauth/api`, `oauth/device`, `oauth/clientcredentials`, `remoteaccess` and `microservice` SHALL stay public. `task check-api-surface` SHALL fail when one of the internal packages appears under `pkg/` again.

#### Scenario: Import of a moved package
- **WHEN** user code imports `github.com/reubenmiller/go-c8y/v2/pkg/matcher`
- **THEN** the build fails because the package does not exist, and no exported signature of the module names a type of a moved package

#### Scenario: Remote access still works
- **WHEN** the CLI builds `remoteaccess connect ssh` against the SDK after the move
- **THEN** it compiles with no change to its imports of `pkg/remoteaccess`, and its offline suite is unchanged

### Requirement: One microservice constructor
Package `microservice` SHALL have one constructor, `New(Options) (*Microservice, error)`. `Options.Host` SHALL set the platform URL (empty: `C8Y_BASEURL`) and `Options.Transport` SHALL set the HTTP transport. The package SHALL NOT export `NewMicroservice` or `Options.HTTPClient`.

#### Scenario: Microservice against a test server
- **WHEN** a test calls `microservice.New(microservice.Options{Host: srv.URL})` with the bootstrap variables set by `t.Setenv`
- **THEN** it returns a microservice whose client uses `srv.URL`, without sending a request

### Requirement: Every public package has a package doc
Every non-internal package of the module SHALL have a package comment. Packages `jsonmodels` and `jsondoc` SHALL have a doc.go that explains the Facade, `Get` with a gjson path, `Decode`, `GetAs` and `Fragment[T]`, and when to use `model` (request types) instead of `jsonmodels` (response views). Every exported type, function, method, variable and constant of every non-internal package SHALL have a doc comment; a comment on a `var` or `const` group counts for its members. A go/ast test SHALL fail for a public package with no package comment, and for an exported declaration with no doc comment, in any public package, with no exception table.

#### Scenario: Missing package doc
- **WHEN** a contributor adds a package under `pkg/` without a package comment
- **THEN** the doc test fails and names the package

#### Scenario: Missing doc comment outside the data layer
- **WHEN** a contributor adds an exported method to `pagination.Iterator` without a doc comment
- **THEN** the doc test fails and names the method

#### Scenario: Read a fragment
- **WHEN** a reader opens the godoc of `jsonmodels`
- **THEN** it has an example that reads a custom fragment of a managed object with `GetAs` and `Fragment[T]`, and the example compiles

### Requirement: Examples can be copied
No Example function of a non-internal package SHALL import an `internal/` package in its body as shown by `go doc` or pkg.go.dev. Each Example SHALL create its client with `api.NewClientFromEnvironment(api.ClientOptions{})`, check the error and close the client. The offline run of the example code SHALL be kept by a test in the same package that points the environment at the internal fake server, calls the Example function and checks its output. Every program under `examples/` SHALL build in CI. An Example function and a program under `examples/` SHALL NOT drop an `op.Result`: a statement that calls a method returning `op.Result` and ignores the value SHALL fail `TestAPISurfaceRules`.

#### Scenario: Example as shown on pkg.go.dev
- **WHEN** a reader copies the body of the package example of `alarms` (`Example`) into a `main` function
- **THEN** it compiles with only imports of `pkg/...` packages of the module and the standard library

#### Scenario: Offline run kept
- **WHEN** `go test ./pkg/c8y/api/alarms` runs with no tenant
- **THEN** the hidden test runs the Example function against the fake server and its output matches, and `go test` itself compiles the Example function but does not run it

#### Scenario: Example programs
- **WHEN** CI builds `examples/create-measurement`, `examples/device-agent` and `examples/list-devices-by-query`
- **THEN** each builds, and `examples/client-simple-v2`, `examples/issue2-realtime` and `examples/cli-demo` no longer exist under those names

#### Scenario: Setup result dropped
- **WHEN** a contributor writes `client.ManagedObjects.Create(ctx, opt)` as a statement in an Example function
- **THEN** `TestAPISurfaceRules` fails and names the file and line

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

### Requirement: Doc comments start with the name
The doc comment of every exported type, function, method, variable and constant of a public package SHALL start with its name; for a type, the article `A`, `An` or `The` MAY come first. A comment on a group documents its members and is exempt. `TestAPISurfaceRules_Docs` SHALL enforce it with no exception table.

#### Scenario: Copy-paste comment
- **WHEN** a contributor documents `func (s *Service) DeleteMany(...)` with `// Remove alarm collections specified by query parameters`
- **THEN** `TestAPISurfaceRules_Docs` fails and names the file, the line and the expected first word

### Requirement: Package doc code compiles
The indented Go code blocks of every public package doc, and of the doc comments of exported functions, methods and types, SHALL type-check against the module when wrapped in a function body. The ```go blocks of README.md and docs/*.md (except docs/API_DESIGN.md and docs/proposals) that are not a complete `package main` program SHALL type-check the same way. `task check-docs` SHALL run this check, and CI SHALL run `task check-docs`. A block that is not Go SHALL start with the line `// not Go`.

#### Scenario: Unused variable in a snippet
- **WHEN** a package doc holds `for alarm, err := range result.Items() { fmt.Println(alarm.Text()) }`
- **THEN** `task check-docs` fails with the package and says that `err` is declared and not used

#### Scenario: A sequence of the wrong shape in a Markdown doc
- **WHEN** docs/V2.md holds `pipeline.ForEach(ctx, slices.Values(names), pipeline.Options{}, fn)`
- **THEN** `task check-docs` fails with docs/V2.md and the line, and says that `iter.Seq[string]` is not `iter.Seq2[string, error]`

#### Scenario: A method doc that names a missing field
- **WHEN** the doc comment of `pipeline.Batch` holds `client.Bulk.CreateAlarms(ctx, batch)`
- **THEN** `task check-docs` fails and names `client.Bulk`

### Requirement: The Client fields are documented
Every exported service field of `api.Client` SHALL have its own doc comment, and the struct SHALL hold no commented-out fields.

#### Scenario: Fields on pkg.go.dev
- **WHEN** a reader runs `go doc api.Client`
- **THEN** each service field has a one-line comment and no `ContextService` line is shown

### Requirement: Runnable examples for the main services
devices, devicegroups, binaries, tenants/tenantoptions, usergroups, microservices, identity, devices/registration, notification2 and remoteaccess/configurations SHALL each have an `Example` function that follows "Examples can be copied", with a hidden test that runs it against the internal fake server and checks its output.

#### Scenario: Identity example offline
- **WHEN** `go test ./pkg/c8y/api/identity` runs with no tenant
- **THEN** the hidden test runs the Example against the fake server and its output matches

### Requirement: A testing guide for users
docs/TESTING.md SHALL show how to test code that uses the SDK without a tenant: a consumer-defined interface faked with `op.OK`, an `httptest` server with `authentication.Basic`, no retries and a discard logger, and the dry-run and mock context switches. Its `package main` code blocks SHALL build in `task check-docs`. docs/OFFLINE_TESTING.md SHALL say in its first line that it is for SDK contributors and link to TESTING.md.

#### Scenario: Guide code builds
- **WHEN** CI runs `task check-docs`
- **THEN** every `package main` block of docs/TESTING.md builds against the module

### Requirement: Package names do not collide
No two public packages under pkg/c8y/api that a user of one service tree imports together SHALL have the same package name, and each package name SHALL be the last element of its import path. The user role and group packages SHALL be api/userroles/roleusers, api/userroles/rolegroups, api/usergroups/groupusers and api/userroles/inventoryroles.

#### Scenario: Users, roles and groups in one file
- **WHEN** a file imports api/users, api/usergroups, api/userroles/roleusers, api/userroles/rolegroups, api/usergroups/groupusers and api/userroles/inventoryroles without aliases
- **THEN** it compiles

### Requirement: Child lists say what their items hold
The godoc of `List` and `ListAll` of `childassets`, `childdevices` and `childadditions` SHALL say that each item is a reference whose `ID()`, `Name()` and `Self()` are always set and whose other fragments are not guaranteed, and SHALL show how to read the full objects. The `bygroupid` recipe SHALL say that the query returns the direct children of the object (child assets, child additions and child devices) and not their children, and how to keep only the devices.

#### Scenario: Live fields
- **WHEN** the live test `TestLive_ChildReferenceFields` assigns a device with the fragment `c8y_Hardware` to a group and lists the child assets of the group
- **THEN** the item has `ID()`, `Name()` and `Self()` of the device, the stored `c8y_Hardware` fragment is in the reference (the platform fills it), and the documented `bygroupid` query returns the full object

#### Scenario: Scope of the recipe
- **WHEN** the live test `TestLive_ByGroupIDScope` builds group G with subgroup S, device d1 and addition addG, puts device d2 and addition addS in S and child device cd under d1, and lists `bygroupid(G)`, `bygroupid(S)` and `bygroupid(d1)`
- **THEN** the results are {S, d1, addG}, {d2, addS} and {cd}, as the package doc says

### Requirement: Measurement collections have typed items
`measurements.CreateManyOptions` SHALL have `Items []CreateOptions`, each built as `Create` builds its body, next to `Body`. Setting both SHALL fail before the request. The godoc SHALL say what a `*core.BatchError` with each `Applied` value means for a collection.

#### Scenario: Items and Body send the same request
- **WHEN** a caller uses `client.Measurements.CreateMany(dryCtx, measurements.CreateManyOptions{Items: items})` with two measurements, and again with `Body` set to the same two measurements as maps
- **THEN** both requests have the same body `{"measurements":[...]}`

#### Scenario: Both set
- **WHEN** a caller sets `Items` and `Body`
- **THEN** the call fails before any request with an error that names `Items` and `Body`

### Requirement: The dry-run log line is short
Without a dry-run handler, a dry-run request SHALL be logged at Debug with its method and URL only, and its redacted headers SHALL be logged at Debug in a second record. A dry-run subscribe without a handler SHALL be logged at Debug. Nothing of a dry run SHALL be logged at Info.

#### Scenario: Info logger
- **WHEN** a client with an Info logger sends `client.Alarms.Create` in a dry run without a handler
- **THEN** the log has no record

#### Scenario: Debug logger
- **WHEN** the same call runs with a Debug logger
- **THEN** the log has one Debug record `DRY RUN` with `method` and `url` and no `headers` attribute, and one Debug record `DRY RUN headers`

### Requirement: Measurement values go into the options as built
`measurements.CreateOptions` SHALL have `Values []model.MeasurementFragment`. Each value SHALL be merged into the body under its key after `Fragments`, so a value wins over a fragment with the same key. The items of `CreateManyOptions` SHALL take it too.

#### Scenario: A slice of values
- **WHEN** a caller builds `vals := []model.MeasurementFragment{model.MeasurementValue("c8y_Temperature", "T", 21.5, "C"), model.Series("c8y_Power").Value("L1", 1.2, "kW")}` and creates a measurement with `measurements.CreateOptions{Source: "1", Type: "t", Time: now, Values: vals}` in a dry run
- **THEN** the code compiles without a conversion, and the body has `c8y_Temperature.T` with value 21.5 and unit C and `c8y_Power.L1` with value 1.2 and unit kW

#### Scenario: Values win over fragments
- **WHEN** a caller sets `Fragments: []model.Fragment{model.Frag("c8y_Temperature", map[string]any{"T": map[string]any{"value": 1}})}` and `Values` with `model.MeasurementValue("c8y_Temperature", "T", 2, "C")`
- **THEN** the body has `c8y_Temperature.T.value` 2

#### Scenario: Collection items
- **WHEN** a caller sends `CreateManyOptions{Items: []measurements.CreateOptions{{Source: "1", Type: "t", Time: now, Values: vals}}}` in a dry run
- **THEN** the collection item has the two fragments

### Requirement: Child assignment takes a typed child id
The `Assign` calls of childassets, childdevices and childadditions SHALL take the child id as a typed option and SHALL fail before the request when it is empty.

#### Scenario: Typed id
- **WHEN** a caller assigns a child with `AssignOptions{ChildID: "42"}`
- **THEN** the request body is `{"managedObject":{"id":"42"}}`, and an empty `ChildID` fails without a request

### Requirement: A dry-run create is obvious
In a dry run, a create SHALL return a value whose id is `core.DryRunID`, and `Result.DryRun` SHALL be true.

#### Scenario: Dry-run create
- **WHEN** a caller creates a managed object with `api.WithDryRun(ctx, true)`
- **THEN** `result.DryRun` is true and `result.Value.ID()` is `core.DryRunID`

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

