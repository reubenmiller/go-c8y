## ADDED Requirements

### Requirement: Upload methods fail without a source
A service method that uploads a file SHALL return a result with `Status == op.StatusFailed`, `Retryable == false` and an `Err` for which `errors.Is(err, core.ErrNoUploadSource)` is true when its upload options set neither `FilePath` nor `Reader`, and SHALL send no request. It SHALL NOT panic. `Client.Request` SHALL do the same for a form file without a reader. A method that documents an empty file as "no upload" (the repository `Create`, `GetOrCreate` and `Upsert`, `managedobjects.CreateWithBinary`) SHALL keep that behaviour and SHALL be listed with its reason in the exception table of `TestZeroUploadOptions`.

#### Scenario: Binary create with zero options
- **WHEN** a caller uses `client.Binaries.Create(ctx, binaries.CreateOptions{})`
- **THEN** it does not panic, `result.Err` matches `core.ErrNoUploadSource`, `result.Status` is `op.StatusFailed`, `result.Retryable` is false and the fake server records no request

#### Scenario: Binary update with zero options
- **WHEN** a caller uses `client.Binaries.Update(ctx, "10", binaries.UpdateOptions{})`
- **THEN** `result.Err` matches `core.ErrNoUploadSource` and no PUT is sent

#### Scenario: Application version from a file path
- **WHEN** a caller uses `client.Applications.Versions.Create` with `File.FilePath` set to a readable zip file and no `Reader`
- **THEN** the multipart request carries the file's content

#### Scenario: Class test
- **WHEN** a contributor adds a service method whose options hold `core.UploadFileOptions` and forgets the check
- **THEN** `TestZeroUploadOptions` calls it with zero options in a subprocess and fails, naming the method

### Requirement: Option fields reach the query only through url tags
A service method SHALL send in the query string only the option fields that carry a `url` tag with a name. A field that holds a path segment or a body value SHALL be tagged `url:"-"` or SHALL NOT be passed to `httpcore.QueryParameters`. A secret (password, token) SHALL never be sent in the query string. `TestNoFieldNamesInQuery` SHALL fail when a query key equals the Go name of an option field, and `TestAPISurfaceRules` SHALL fail when a struct type passed to `httpcore.QueryParameters` in its own package has an exported field without a `url` tag (embedded `PaginationOptions` and `GetOptions` exempt).

#### Scenario: Password reset
- **WHEN** a caller uses `client.Users.ResetPassword` with `Tenant`, `Token`, `Email`, `NewPassword` and `PasswordStrength` set, against a recording server
- **THEN** the query string has only `tenantId`, and the token, email and new password appear only in the JSON body

#### Scenario: Applications of a tenant
- **WHEN** a caller uses `client.Applications.ListByTenant(ctx, "t123", applications.ListByTenantOptions{})`
- **THEN** the path names `t123` and the query string has no `Tenant` key

#### Scenario: New untagged field
- **WHEN** a contributor adds `Owner string` without a `url` tag to an options type that a method passes to `httpcore.QueryParameters`
- **THEN** `TestAPISurfaceRules` fails and names the field, and `TestNoFieldNamesInQuery` reports the query key `Owner`

### Requirement: A list does not send filters the platform ignores with a query
A `List`, `ListAll` or `Count` method that sends the inventory query parameter `q` SHALL fold `Type` and `FragmentType` into `q` and SHALL NOT send them as separate parameters, as `Devices.List` does. A filter that the live matrix test records as ignored together with `q` or `query`, and that the inventory query language cannot express, SHALL make the method fail with a validation error that names both fields, without a request. The live matrix test SHALL assert every recorded outcome, so a change of platform behaviour fails the test-live job.

#### Scenario: Agents by type with a query
- **WHEN** a caller uses `client.Agents.List(ctx, agents.ListOptions{Query: "$filter=(name eq 'a*')", Type: "myType"})` in a dry run
- **THEN** the request has a `q` whose filter requires both `name eq 'a*'` and `type eq 'myType'`, and the request has no `type` parameter

#### Scenario: Managed objects with a device query and a fragment
- **WHEN** a caller uses `client.ManagedObjects.List` with `DeviceQuery` and `FragmentType: "c8y_X"` set, in a dry run
- **THEN** the request's `q` contains `has(c8y_X)` and the request has no `fragmentType` parameter

#### Scenario: A filter that cannot be folded
- **WHEN** the matrix records that a filter P is ignored with `q`, and a caller sets P together with the query field of a `List` method
- **THEN** the method returns `op.StatusFailed` with an error naming P and the query field, and sends no request
