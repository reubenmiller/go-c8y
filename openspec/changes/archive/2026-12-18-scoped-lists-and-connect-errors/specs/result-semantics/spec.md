## ADDED Requirements

### Requirement: A composite call reports the attempts of its last request
A get-or-create (`managedobjects`, `devices`, `agents`, `devicegroups`, `deviceprofiles`, `smartgroups` and the repository services) SHALL return the `Attempts` of the last request it sent: the create when it created, the read of the found object when it found one. A dry-run create SHALL keep `Attempts` 0. The README and the godoc of `Result.Attempts` SHALL say what a composite call reports.

#### Scenario: Created by external id
- **WHEN** a caller uses `client.Devices.GetOrCreate(ctx, "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "SN-1"})` against a fake server without that external id
- **THEN** the result has `Status` `op.StatusCreated` and `Attempts` 1

#### Scenario: Found by external id after a retry
- **WHEN** the external id exists and the first GET of the found managed object gets 503 (the fake server has no fault for a REST GET, so a test transport in front of it answers once with 503 and then passes the request on)
- **THEN** the result has `Status` `op.StatusOK` and `Attempts` 2

#### Scenario: Dry-run create
- **WHEN** the same call runs under `api.WithDryRun` without that external id
- **THEN** the result has `Status` `op.StatusSkipped`, `DryRun` true and `Attempts` 0
