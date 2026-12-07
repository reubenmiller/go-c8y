## MODIFIED Requirements

### Requirement: Dry run is pure
A request made with `api.WithDryRun(ctx, true)` SHALL NOT be sent and SHALL return a result with `Status == op.StatusSkipped`, the zero value as `Data`, the request in `Request`, `DryRun == true` and a nil `Err`, unless the context also has `api.WithMockResponses(ctx, true)`, in which case `Data` holds the mock response and `DryRun` is still true. A method which uploads a file and then writes an item (`configuration.Update` with a `File`, `configuration.Create` and `firmwareitems.Create` with a `Body` and a `File`, `managedobjects.CreateWithBinary`) SHALL, in a dry run, report the upload as `POST /inventory/binaries` to the dry-run handler without sending it, SHALL write the placeholder url `{host}/inventory/binaries/{id}` into the body of the item, SHALL report the write, and SHALL NOT attempt to link the binary. Outside a dry run these methods SHALL upload once, without the request approver for the upload, and write the url of the uploaded binary.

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
