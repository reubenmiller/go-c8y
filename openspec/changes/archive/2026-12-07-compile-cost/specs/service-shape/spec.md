## MODIFIED Requirements

### Requirement: A non-2xx response is an error
A service method SHALL return a result with a non-nil `Err` for every response with a status outside 200-299, and for a reference that resolves to nothing. A service method SHALL NOT turn such a result into a success on its own; a caller who wants an idempotent call SHALL opt in at the call site with `Result.IgnoreNotFound()`, `Result.IgnoreConflict()` or `op.IgnoreStatusCodes(r, ...)`. `IgnoreNotFound` SHALL also accept a not-found lookup error. Package `api` SHALL NOT export `WithNotFoundAsError`, `IsNotFoundAsError`, `WithConflictAsError` or `IsConflictAsError`. An internal step of a composite method MAY ignore a status when the step is idempotent by design, and SHALL be listed as a permanent exception of the drift test.

#### Scenario: Delete of a missing event
- **WHEN** a caller uses `client.Events.Delete(ctx, "999", events.DeleteOptions{})` and the fake server has no event 999
- **THEN** `result.Err` is not nil, `api.IsNotFound(result.Err)` is true and `result.Status` is `op.StatusFailed`

#### Scenario: Opt in to an idempotent delete
- **WHEN** a caller uses `client.Events.Delete(ctx, "999", events.DeleteOptions{}).IgnoreNotFound()`
- **THEN** `result.Err` is nil, `result.Status` is `op.StatusSkipped` and `result.HTTPStatus` is 404

#### Scenario: Delete by a name that matches nothing
- **WHEN** a caller uses `client.ManagedObjects.Delete(ctx, "name:gone", managedobjects.DeleteOptions{})` and no managed object has that name
- **THEN** `result.Err` is a lookup error for which `api.IsNotFound` is true, no DELETE is sent, and `.IgnoreNotFound()` on the result gives `op.StatusSkipped`

#### Scenario: Create of an existing external id
- **WHEN** a caller uses `client.Identity.Create` for an external id that exists and the fake server answers 409
- **THEN** `result.Err` is not nil with status 409, and `.IgnoreConflict()` on the result gives `op.StatusDuplicate` with a nil `Err`

#### Scenario: Drift test
- **WHEN** a contributor ends an exported service method with `return httpcore.ExecuteNoContent(ctx, req).IgnoreNotFound()`
- **THEN** `TestAPISurfaceRules` fails and names the method, and `TestNoSwallowedStatus` fails for it against a server that answers 404

#### Scenario: Opt in to other status codes
- **WHEN** a caller uses `op.IgnoreStatusCodes(client.Events.Delete(ctx, "999", events.DeleteOptions{}), 404)` and the fake server answers 404
- **THEN** `result.Err` is nil and `result.HTTPStatus` is 404
