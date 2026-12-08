## MODIFIED Requirements

### Requirement: Getters return the typed enum
A `jsonmodels` getter for a property with an OAS enum that has a counterpart in package `types` SHALL return that type, whether the getter is generated or written by hand. This includes `Application.Type()` (`types.ApplicationType`), `BulkOperation.Status()` (`types.BulkOperationStatus`) and `BulkOperation.GeneralStatus()` (`types.BulkOperationGeneralStatus`). An option field that filters or sets such a property SHALL have the same type: the `Type` and `Availability` filters of `applications.ListOptions` and `plugins.ListOptions`, the `Availability` of the hosted application and microservice deploy options, `registration.RegisterOptions.AuthType` and `measurements.ListSeriesOptions.AggregationFunction`. A free-form platform type (for example `ManagedObject.Type()`) SHALL stay `string` and be listed in the exception table of `TestAPISurfaceRules` with a reason.

#### Scenario: Compare an operation status
- **WHEN** user code writes `if op.Status() == types.OperationStatusFailed { ... }` with `op` a `jsonmodels.Operation`
- **THEN** it compiles, and `alarm.Severity()` has type `types.AlarmSeverity`

#### Scenario: Compare an application type
- **WHEN** user code writes `if app.Type() == types.ApplicationTypeMicroservice { ... }` with `app` a `jsonmodels.Application`
- **THEN** it compiles, and `bulk.GeneralStatus()` has type `types.BulkOperationGeneralStatus`

#### Scenario: Typed filter, same request
- **WHEN** a caller uses `client.Applications.List(ctx, applications.ListOptions{Type: []types.ApplicationType{types.ApplicationTypeExternal, types.ApplicationTypeHosted}, Availability: types.ApplicationAvailabilityMarket})` in dry-run mode
- **THEN** the query is `availability=MARKET&type=EXTERNAL%2CHOSTED` (with the paging parameters), the same bytes the string fields sent for `Type: "EXTERNAL,HOSTED"`

#### Scenario: A new string getter for an enum
- **WHEN** a contributor adds `func (o Foo) Status() string` to a `jsonmodels` type
- **THEN** `TestAPISurfaceRules` fails and asks for a named type of package `types` or an exception entry with a reason
