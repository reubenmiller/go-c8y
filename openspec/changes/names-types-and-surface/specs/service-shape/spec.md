## ADDED Requirements

### Requirement: A single lookup is a Get
A service method that returns one item SHALL be named `Get` or `GetBy<Noun>`. A method named `List...` that is not `ListAll...` SHALL return a page (its result is read as a collection). `TestAPISurfaceRules` SHALL fail for a `List...` method whose body reads a single item.

#### Scenario: Version by name
- **WHEN** a caller uses `client.Applications.Versions.GetByVersion(ctx, "12", "1.0.0", versions.GetByVersionOptions{})` against a fake server
- **THEN** the request is `GET /application/applications/12/versions?version=1.0.0` with the `Accept` header `application/vnd.com.nsn.cumulocity.applicationversion+json`, the same request `ListByVersion` sent, and the result holds one `jsonmodels.ApplicationVersion`

#### Scenario: A List method that reads one item
- **WHEN** a contributor adds `ListByName(ctx, id, name string, opt ListByNameOptions) op.Result[T]` whose body calls `httpcore.Execute` and not `httpcore.ExecuteCollection`
- **THEN** `TestAPISurfaceRules` fails and names the method

### Requirement: Collection writes are named Many
A method that writes many items in one request, other than a platform bulk endpoint, SHALL be named `<Verb>Many` with options `<Verb>ManyOptions`. `<Verb>Bulk` SHALL be used only for an endpoint the platform documents as bulk. No exported service method SHALL end in `List` other than `List` itself. (This is answer (a) of Q3 in proposal.md; with another answer this requirement is rewritten before the change is applied.)

#### Scenario: Delete alarms by filter
- **WHEN** a caller uses `client.Alarms.DeleteMany(ctx, alarms.DeleteManyOptions{Source: "12", Status: []types.AlarmStatus{types.AlarmStatusCleared}})` in dry-run mode
- **THEN** the request is `DELETE /alarm/alarms?source=12&status=CLEARED`, byte-identical to the request of `DeleteList` before the rename

#### Scenario: Create several measurements
- **WHEN** a caller uses `client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{...})` with two measurements in dry-run mode
- **THEN** the request is one `POST /measurement/measurements` with the `measurementCollection` media type, as `CreateList` sent

#### Scenario: Old name added again
- **WHEN** a contributor adds an exported method named `UpdateList` to a service
- **THEN** `TestAPISurfaceRules` fails and names the method

### Requirement: Durations and dates are typed
An option field that holds a duration SHALL have type `time.Duration`, and an option field that holds a calendar date SHALL have type `time.Time`. The SDK SHALL convert them to the unit or format the platform takes, so the request is unchanged for the same value.

#### Scenario: Token lifetime in minutes
- **WHEN** a caller creates a Notification 2.0 token with `notification2.CreateTokenOptions{ExpiresIn: 90 * time.Second}` in dry-run mode
- **THEN** the body holds `"expiresInMinutes":2`, and with `ExpiresIn` 0 the body has no `expiresInMinutes`

#### Scenario: Statistics date keeps its local day
- **WHEN** a caller uses `client.Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListMonthlyOptions{Date: t})` with `t` 2026-03-01 00:30 in UTC+13
- **THEN** the request path is `/tenant/statistics/device/{tenantId}/monthly/2026-03-01` (tenant filled in), and a zero `Date` fails before the request with an error for which `errors.Is(err, core.ErrEmptyID)` is true

### Requirement: Options follow R1 and R5
Every options type SHALL be named `<Method>Options`, every identity SHALL be a positional string parameter, and the options parameter of an exported service method SHALL be named `opt`, including helpers that `TestServiceShape` does not check because they return more than one value.

#### Scenario: Restricted roles
- **WHEN** a caller uses `client.Tenants.RestrictedRoles.List(ctx, restrictedroles.ListOptions{})`
- **THEN** it compiles, and the type `restrictedroles.Options` no longer exists

#### Scenario: Detect takes the device
- **WHEN** a caller uses `client.RemoteAccess.Configurations.Detect(ctx, "name:dev01", configurations.DetectOptions{})` against a fake server
- **THEN** the device is resolved by name as before, and `DetectOptions` has no `ManagedObjectID` field

#### Scenario: Parameter name in go doc
- **WHEN** a contributor adds `ListAll(ctx context.Context, opts ListOptions)` to a service
- **THEN** `TestAPISurfaceRules` fails and asks for the name `opt`
