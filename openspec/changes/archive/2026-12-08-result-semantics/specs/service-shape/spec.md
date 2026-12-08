## ADDED Requirements

### Requirement: An empty path parameter fails before the request
A service method SHALL NOT send a request, and SHALL NOT report one to a dry-run handler, when a path parameter of the request is empty or only whitespace, or when the request path still holds an unresolved `{name}` placeholder, except `{tenantId}`, which the client fills. It SHALL return a result with `Status == op.StatusFailed`, `Retryable == false` and an `Err` for which `errors.Is(err, core.ErrEmptyID)` is true, in a dry run too. The errors of the resolvers for an empty reference SHALL wrap `core.ErrEmptyID`. A drift test SHALL call every service method reachable from `api.Client` that takes a positional string identity with an empty value and SHALL fail for a method that sends or reports a request; its exception table SHALL hold only `permanent:` entries.

#### Scenario: Delete with an empty id in a dry run
- **WHEN** a caller uses `client.Events.Delete(api.WithDryRun(ctx, true), "", events.DeleteOptions{})` with a dry-run handler
- **THEN** the handler is not called, `errors.Is(result.Err, core.ErrEmptyID)` is true, `result.Status` is `op.StatusFailed` and `result.Retryable` is false

#### Scenario: Get with a blank id
- **WHEN** a caller uses `client.Alarms.Get(ctx, " ", alarms.GetOptions{})` against a recording server
- **THEN** the server records no request and `errors.Is(result.Err, core.ErrEmptyID)` is true

#### Scenario: Empty reference of a resolving service
- **WHEN** a caller uses `client.ManagedObjects.Delete(ctx, "", managedobjects.DeleteOptions{})`
- **THEN** `errors.Is(result.Err, core.ErrEmptyID)` is true and no request is sent

#### Scenario: Drift test
- **WHEN** a contributor adds `Get(ctx context.Context, id string, opt GetOptions)` that builds its path with `SetPathParam("id", id)` and the validation is bypassed
- **THEN** `TestEmptyIDFailsBeforeRequest` fails and names the method
