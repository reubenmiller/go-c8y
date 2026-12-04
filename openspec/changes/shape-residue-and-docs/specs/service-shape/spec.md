## MODIFIED Requirements

### Requirement: Identity is positional
The parameters that name the addressed resource in the request path SHALL be positional `string` parameters, ordered from the outermost resource to the addressed one. This SHALL hold for every request method, including list, membership (`Assign*`, `Unassign*`) and lookup methods. No exported options struct of a request method SHALL have a field that fills a path segment, other than `Tenant`; a field with the name of an identity (`ID`, `ExternalID`, `GroupID`, `UserID`, `RoleID`, `Username`, `GroupName`, `FirmwareID`, `SoftwareID`, ...) SHALL be allowed only as a query filter or a body value, with a permanent exception that says so. The tenant is not identity and SHALL stay an options field `Tenant` that defaults to the client tenant. A membership method SHALL build the reference body (`{"user":{"self":...}}`, `{"role":{"self":...}}`) from its positional member parameter, which accepts an id, a self link or a resolver form.

#### Scenario: User by positional id
- **WHEN** a caller uses `client.Users.Get(ctx, "jdoe", users.GetOptions{Tenant: "t2"})`
- **THEN** the request path is `/user/t2/users/jdoe`

#### Scenario: Tenant option by category and key
- **WHEN** a caller uses `client.Tenants.Options.Get(ctx, "c8y", "key1", tenantoptions.GetOptions{})`
- **THEN** the request path is `/tenant/options/c8y/key1`

#### Scenario: Add a user to a group
- **WHEN** a caller uses `client.UserGroups.Users.AssignUser(ctx, "12", "jdoe", usergroupusers.AssignUserOptions{Tenant: "t2"})` in dry-run mode, with the client base URL `https://example.com`
- **THEN** the request is `POST /user/t2/groups/12/users` with the body `{"user":{"self":"https://example.com/user/t2/users/jdoe"}}`, and no other request is sent

#### Scenario: Self link passes through
- **WHEN** the member parameter is `https://example.com/user/t2/users/a%40b.com`
- **THEN** the body has exactly that value in `user.self`

#### Scenario: Remove a role from a user
- **WHEN** a caller uses `client.UserRoles.Users.UnassignRole(ctx, "jdoe", "ROLE_ALARM_READ", userrolesusers.UnassignRoleOptions{})`
- **THEN** the request is `DELETE /user/{tenant}/users/jdoe/roles/ROLE_ALARM_READ` with the client tenant

#### Scenario: Group by name with one request
- **WHEN** a caller uses `client.UserGroups.GetByName(ctx, "admins", usergroups.GetByNameOptions{})`
- **THEN** exactly one request is sent: `GET /user/{tenant}/groupByName/admins`

#### Scenario: Identity field in options is caught
- **WHEN** a contributor adds `GroupID string` with the tag `url:"-"` to the options of a request method
- **THEN** `TestServiceShape` fails and names the field, unless a permanent exception says it is a filter or a body value

### Requirement: One service per resource
Configuration dumps SHALL be managed only by `Client.Repository.Configuration`. Package `api/model` SHALL NOT declare a struct with the name of a `jsonmodels` type unless it is a request type used by a service. Typed enums of platform values SHALL be declared once, in package `types`; a named string type with constants that is used in an options or model field and is declared in another package SHALL be an SDK concept listed with a reason in the test. An option field that takes one value of an OAS enum with a type in `types` SHALL use that type.

#### Scenario: Configuration update with a file
- **WHEN** a caller uses `client.Repository.Configuration.Update(ctx, "55", configuration.UpdateOptions{File: <file>})` against a fake server
- **THEN** the file is uploaded as a binary and the configuration `url` points to it, as `Client.Configuration.Update` did before

#### Scenario: Enum outside types
- **WHEN** a contributor declares `type Isolation string` with constants in package `microservices` and uses it in an options field
- **THEN** `TestAPISurfaceRules` fails and names the type

#### Scenario: Typed status filter
- **WHEN** a caller lists bulk operations with `bulkoperations.ListOptions{GeneralStatus: []types.BulkOperationGeneralStatus{types.BulkOperationGeneralFailed}}` in dry-run mode
- **THEN** the query has `generalStatus=FAILED`, as with the string value before the change

## ADDED Requirements

### Requirement: Exported names follow Go initialisms
No exported identifier SHALL contain `Id`, `Ids`, `Url`, `Urls`, `Uri`, `Json`, `Http`, `Api` or `UserName` as a word; the SDK SHALL use `ID`, `IDs`, `URL`, `URI`, `JSON`, `HTTP`, `API` and `Username`. No package name SHALL contain `_` or an upper-case letter. `TestAPISurfaceRules` SHALL check both rules with go/ast over every non-internal package, and generated code SHALL follow them through the c8ygen overlay.

#### Scenario: Renamed fields and accessors
- **WHEN** user code writes `managedobjects.ListOptions{IDs: []string{"1", "2"}}`, `identity.SearchOptions{ExternalIDs: ...}`, `feature.TenantID()` and `user.Username()`
- **THEN** it compiles, and the managed object list request has `ids=1,2` as before the rename

#### Scenario: New exported name with a broken initialism
- **WHEN** a contributor adds an exported method `SourceId()`
- **THEN** `TestAPISurfaceRules` fails and names it

#### Scenario: Package name
- **WHEN** the module has a package directory named `remoteaccess_configurations`
- **THEN** `TestAPISurfaceRules` fails; the package is `configurations`
