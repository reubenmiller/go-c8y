## ADDED Requirements

### Requirement: Count for the main collections
`events`, `measurements` and `operations` SHALL have `Count(ctx, opt CountOptions) op.Result[int64]`, with `CountOptions` an alias of the package's `ListOptions`. The request SHALL be the list request with `pageSize=1` and `withTotalPages=true`, without `currentPage`, and for measurements without `revert`. The count SHALL be `statistics.totalPages` of the response; a response without it SHALL fail with an error that wraps `core.ErrNoTotal`.

#### Scenario: Count the events of a device
- **WHEN** a caller uses `client.Events.Count(ctx, events.CountOptions{Source: "12", Type: "c8y_Test"})` in dry-run mode
- **THEN** the request is `GET /event/events?pageSize=1&source=12&type=c8y_Test&withTotalPages=true`

#### Scenario: Count measurements as the CLI does
- **WHEN** a caller uses `client.Measurements.Count(ctx, measurements.CountOptions{Source: "12"})` in dry-run mode
- **THEN** the request is `GET /measurement/measurements?pageSize=1&source=12&withTotalPages=true`, with no `revert` parameter, the request that `c8y measurements assert count` sends for device 12 (pkg/cmd/measurements/assert/count_count.manual.go:93)

#### Scenario: Missing statistics
- **WHEN** the fake server answers the count request with `{"operations":[]}` and no `statistics`
- **THEN** the result has an error for which `errors.Is(err, core.ErrNoTotal)` is true, not the count 0

### Requirement: Get or create in the inventory family
`agents`, `devicegroups`, `deviceprofiles` and `smartgroups` SHALL have `GetOrCreate(ctx, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject]`. The lookup SHALL use the service's scoped resolver, so `name:` and `query:` only find managed objects of that family. When the lookup finds nothing, the managed object SHALL be created with the defaults of the service's `Create`. The result SHALL have `Meta["found"]` and `Status` Created when it was created, as `managedobjects.GetOrCreate` does.

#### Scenario: Group created once
- **WHEN** a caller uses `client.DeviceGroups.GetOrCreate(ctx, devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})` twice against a fake server with no group
- **THEN** the first call sends the scoped lookup and one `POST /inventory/managedObjects` with `c8y_IsDeviceGroup` and the type `c8y_DeviceGroup`, and the second call sends the scoped lookup and a `GET` of the found group, no `POST`, and returns the same id

#### Scenario: A name used by another family
- **WHEN** the fake server has a device named `Plant A` and a caller uses `client.DeviceGroups.GetOrCreate` with `name:Plant A`
- **THEN** a device group is created; the device is not returned

#### Scenario: External id reference
- **WHEN** a caller uses `client.Agents.GetOrCreate(ctx, "ext:c8y_Serial:A1", agents.CreateOptions{})`
- **THEN** the call fails before any request with the error of the agents resolver, as `client.Agents.Get` does
