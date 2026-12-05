## MODIFIED Requirements

### Requirement: Public API uses no HTTP library types
The SDK SHALL NOT expose resty types in any exported function signature, struct field, method, promoted field of an embedded type, or exported error variable. There is no exception: `api.Client` SHALL NOT have a method that returns the resty client. A response body that is too large to buffer SHALL be reachable through `RequestOptions.Output io.Writer` of `Client.Request`.

#### Scenario: Exported API scan
- **WHEN** `task check-api-surface` runs `go doc -all` for every package under `pkg/`
- **THEN** no line names a `resty.` type, and the script has no allowed exception

#### Scenario: Stream a raw body
- **WHEN** a caller uses `client.Request(ctx, api.RequestOptions{Method: "GET", Path: "/inventory/binaries/1", Output: w})` and the fake server returns a 5 MB body
- **THEN** `w` receives the 5 MB, `Result.Response` is empty and `Result.Err` is nil

#### Scenario: Error body is still buffered
- **WHEN** the same request gets 404 with a Cumulocity error body
- **THEN** `w` receives nothing and `Result.Err` is a `core.Error` with the server message
