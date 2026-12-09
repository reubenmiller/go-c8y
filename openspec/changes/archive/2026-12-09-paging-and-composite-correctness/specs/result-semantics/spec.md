## MODIFIED Requirements

### Requirement: Dry run is pure
A request made with `api.WithDryRun(ctx, true)` SHALL NOT be sent and SHALL return a result with `Status == op.StatusSkipped`, the zero value as `Data`, the request in `Request`, `DryRun == true` and a nil `Err`, unless the context also has `api.WithMockResponses(ctx, true)`, in which case `Data` holds the mock response and `DryRun` is still true. A method which uploads a file and then writes an item (`configuration.Update` with a `File`, `configuration.Create` and `firmwareitems.Create` with a `Body` and a `File`, `managedobjects.CreateWithBinary`) SHALL, in a dry run, report the upload as `POST /inventory/binaries` to the dry-run handler without sending it, SHALL write the placeholder url `{host}/inventory/binaries/{id}` into the body of the item, SHALL report the write, and SHALL NOT attempt to link the binary. Outside a dry run these methods SHALL upload once, without the request approver for the upload, and write the url of the uploaded binary. A dry run SHALL NOT send a request that changes data. The GET requests that resolve a reference (`name:`, `ext:`, `query:` and the scoped resolvers) and the lookup and read of a get-or-create SHALL be sent in a dry run, so that the dry run reports the write a real run would make; the docs of `api.WithDryRun` SHALL say so.

#### Scenario: Dry-run create
- **WHEN** a caller uses `client.ManagedObjects.Create(api.WithDryRun(ctx, true), managedobjects.CreateOptions{Name: "dev01"})`
- **THEN** the fake server records no request, `result.Status` is `op.StatusSkipped`, `result.Data.ID()` is `""`, `result.DryRun` is true and `result.Request.Method` is `POST`

#### Scenario: Dry run with mocks
- **WHEN** the same call uses `api.WithMockResponses(api.WithDryRun(ctx, true), true)`
- **THEN** `result.Data.ID()` is the mock id and `result.DryRun` is true

#### Scenario: Dry-run update with a file
- **WHEN** a caller uses `client.Repository.Configuration.Update(ctx, "1", configuration.UpdateOptions{Body: body, File: file})` with a dry-run context that has a dry-run handler
- **THEN** the fake server records no request, the handler gets `POST /inventory/binaries` and then `PUT /inventory/managedObjects/1` whose body has the url `{host}/inventory/binaries/{id}`, no child-addition request is reported, and `result.DryRun` is true

#### Scenario: Real update with a file
- **WHEN** the same call runs without a dry run and with a request approver
- **THEN** the fake server records one `POST /inventory/binaries`, the approver is not called for it, and the body of the update has the url of the uploaded binary

#### Scenario: Dry-run get-or-create of an existing device
- **WHEN** the fake server has a device with the external id `c8y_Serial`/`SN-1` and a caller uses `client.Devices.GetOrCreate(api.WithDryRun(ctx, true), "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "d1"})`
- **THEN** the fake server records the identity GET and the GET of the device and no POST, and the result has the device with `Meta["found"] == true`

#### Scenario: Dry-run get-or-create of a missing device
- **WHEN** the same call names `ext:c8y_Serial:SN-2`, which does not exist
- **THEN** the fake server records the identity GET only, the result is `op.StatusSkipped` with `DryRun == true`, and its `Request` is `POST /inventory/managedObjects` with `c8y_IsDevice`

## ADDED Requirements

### Requirement: Ignore helpers match the error
`IgnoreConflict` and `IgnoreStatusCodes` SHALL clear a result whose `HTTPStatus` is one of the codes or whose `Err` carries one of the codes as its HTTP status (`core.ErrHasStatus`), as `IgnoreNotFound` does for 404. The status after `IgnoreConflict` SHALL be `op.StatusDuplicate`.

#### Scenario: A faked conflict
- **WHEN** a test fake returns `op.Failed[jsonmodels.ManagedObject](api.ErrConflict, false)` and the code under test calls `.IgnoreConflict()`
- **THEN** the result has a nil `Err` and `Status == op.StatusDuplicate`

#### Scenario: A faked status code
- **WHEN** a test fake returns `op.Failed[jsonmodels.Alarm](&core.Error{Code: 422}, false)` and the code calls `op.IgnoreStatusCodes(r, 422)`
- **THEN** the result has a nil `Err` and `Status == op.StatusSkipped`

### Requirement: A deadline during a retry keeps the cause
When the context ends while the client waits before a retry, the error SHALL match `errors.Is(err, ctx.Err())` and SHALL also wrap the error of the last attempt, and its text SHALL name both.

#### Scenario: Timeout against a closed port
- **WHEN** a client with the default retry options gets `client.DeviceGroups.Get(ctx, "name:x", devicegroups.GetOptions{})` with a 700 ms timeout and a base URL on a closed local port
- **THEN** `errors.Is(err, context.DeadlineExceeded)` is true, `errors.Is(err, syscall.ECONNREFUSED)` is true, and the error text contains `connection refused`

#### Scenario: The CLI timeout code is kept
- **WHEN** go-c8y-cli runs `c8y devices list --timeout 300ms` against a slow server (tests/offline/common/request_parity.yaml)
- **THEN** it still prints `command timed out` with exit code 106
