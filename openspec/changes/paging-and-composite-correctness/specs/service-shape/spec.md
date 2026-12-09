## MODIFIED Requirements

### Requirement: Get or create in the inventory family
`agents`, `devicegroups`, `deviceprofiles` and `smartgroups` SHALL have `GetOrCreate(ctx, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject]`. The lookup SHALL use the service's scoped resolver, so `name:` and `query:` only find managed objects of that family. When the lookup finds nothing, the managed object SHALL be created with the defaults of the service's `Create`. The result SHALL have `Meta["found"]` and `Status` Created when it was created, as `managedobjects.GetOrCreate` does. Every get-or-create (these four, `devices`, `managedobjects` and the repository services) SHALL create only when the lookup result is a not-found; any other lookup error SHALL end the call with that error, with the reference in its text, and SHALL NOT create.

#### Scenario: Group created once
- **WHEN** a caller uses `client.DeviceGroups.GetOrCreate(ctx, devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})` twice against a fake server with no group
- **THEN** the first call sends the scoped lookup and one `POST /inventory/managedObjects` with `c8y_IsDeviceGroup` and the type `c8y_DeviceGroup`, and the second call sends the scoped lookup and a `GET` of the found group, no `POST`, and returns the same id

#### Scenario: A name used by another family
- **WHEN** the fake server has a device named `Plant A` and a caller uses `client.DeviceGroups.GetOrCreate` with `name:Plant A`
- **THEN** a device group is created; the device is not returned

#### Scenario: External id reference
- **WHEN** a caller uses `client.Agents.GetOrCreate(ctx, "ext:c8y_Serial:A1", agents.CreateOptions{})`
- **THEN** the call fails before any request with the error of the agents resolver, as `client.Agents.Get` does

#### Scenario: Lookup fails with a server error
- **WHEN** the identity GET of `client.Devices.GetOrCreate(ctx, "ext:c8y_Serial:SN-1", ...)` gets 500
- **THEN** the result has the 500 error, its text contains `ext:c8y_Serial:SN-1`, and the fake server records no POST

#### Scenario: Dry run of an existing group
- **WHEN** the fake server has the group `Plant A` and a caller uses `client.DeviceGroups.GetOrCreate(api.WithDryRun(ctx, true), devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})`
- **THEN** the fake server records the scoped lookup and the GET of the group and no POST, and the result has the group's id with `Meta["found"] == true`

## ADDED Requirements

### Requirement: Devices.Create marks a device
`devices.Service.Create` SHALL add `c8y_IsDevice: {}` to a map body and to the typed fields when they do not set it, as `devicegroups.Service.Create` adds `c8y_IsDeviceGroup`. A raw body (`json.RawMessage`, `[]byte` or `string`) SHALL be sent unchanged.

#### Scenario: Typed fields
- **WHEN** a caller uses `client.Devices.Create(dryCtx, devices.CreateOptions{Name: "d1"})`
- **THEN** the body is `{"c8y_IsDevice":{},"name":"d1"}`

#### Scenario: Raw body as the CLI sends it
- **WHEN** a caller passes `Body: json.RawMessage(`{"name":"d1","c8y_IsDevice":{}}`)`
- **THEN** the body is sent byte for byte

### Requirement: Count and List encode filters alike
A field that `CountOptions` and `ListOptions` of the same package share SHALL have the same `url` tag, so a count sends the filter as the list does. A drift test SHALL compare the pairs of alarms, events, measurements and operations. `alarms.CountOptions` SHALL have `WithSourceChildren` and `WithSourceAdditions`, which the count endpoint takes.

#### Scenario: Alarm count with several statuses
- **WHEN** a caller uses `client.Alarms.Count(dryCtx, alarms.CountOptions{Status: []types.AlarmStatus{"ACTIVE", "CLEARED"}, Severity: []types.AlarmSeverity{"MAJOR", "MINOR"}})`
- **THEN** the query has `severity=MAJOR,MINOR` and `status=ACTIVE,CLEARED` once each (URL-encoded), as `client.Alarms.List` sends them

#### Scenario: Alarm count with the child filters
- **WHEN** a caller uses `client.Alarms.Count(dryCtx, alarms.CountOptions{Source: "1", WithSourceChildren: true, WithSourceAdditions: true})`
- **THEN** the query has `withSourceChildren=true` and `withSourceAdditions=true`

#### Scenario: The CLI count matches v2.59.0
- **WHEN** go-c8y-cli runs `c8y alarms count --status ACTIVE,CLEARED --dry`
- **THEN** the request has one `status` parameter with `ACTIVE,CLEARED`, as v2.59.0 sent
