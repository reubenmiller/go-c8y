# service-shape Specification

## Purpose
Defines the one signature of every service method of the SDK (identity, options, body, results), how references and resolvers look, the method names, iterator types, option field names, context helpers and sub-service fields, and the tests (`TestServiceShape`, `TestAPISurfaceRules`) that keep new code to the rule. Applied by the archived changes one-crud-shape and honest-results (rule R10: a non-2xx response is an error).
## Requirements
### Requirement: Core verbs have one signature
Every exported method named `Get`, `Create`, `Update`, `Delete`, `List`, `ListAll`, `Count`, `GetOrCreate`, `Upsert` or `Download`, or one of these followed by a noun, on a service reachable from `api.Client` SHALL have the parameters `(ctx context.Context, <identity string>..., opt <Name>Options)`, where every identity parameter has type `string`, and the options parameter is a struct value, is not variadic and is the last parameter. `Delete` SHALL return `op.Result[core.NoContent]`, `ListAll` methods SHALL return `*pagination.Iterator[T]`, and the other methods SHALL return `op.Result[T]`.

#### Scenario: Reflection check over the client
- **WHEN** `TestServiceShape` walks every service reachable from a new `api.Client`
- **THEN** every core-verb method not listed in `shapeExceptions` has the signature above, and the test fails for the first one which does not

#### Scenario: Empty options are valid
- **WHEN** a caller uses `client.Alarms.Get(ctx, "123", alarms.GetOptions{})` against a fake server
- **THEN** the request is `GET /alarm/alarms/123` and the result holds the alarm

### Requirement: Other request methods have the general shape
Every other exported method on a service reachable from `api.Client` that sends a request (it returns `op.Result[T]` or `*pagination.Iterator[T]`), for example `Assign`, `Unassign`, `Enable`, `Deploy`, `ListByTag` or `UpdateBulk`, SHALL have the parameters `(ctx context.Context, <identity string>..., opt <Method>Options)` under the same rules as the core verbs. `ResolveID` and `Subscribe*` are not request methods in this sense. A request method SHALL NOT be exempt from the rule because its name is not a core verb.

#### Scenario: Method outside the core verbs
- **WHEN** `TestServiceShape` walks a service with `func (s *Service) Assign(ctx context.Context, group string, device string) op.Result[T]`
- **THEN** the test fails and names the method, unless it has an exception entry

#### Scenario: Exceptions are permanent
- **WHEN** the change is closed
- **THEN** every entry of `shapeExceptions` has a reason that starts with `permanent:` and says why the method differs, and no entry has a temporary reason (`round 2`, `round 3`)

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

### Requirement: The body is an options field
A method that sends a request body SHALL take it as the field `Body any` of its options struct, next to any typed fields. With only `Body` set, the request body SHALL be identical to the JSON encoding of `Body`. Typed fields that are set SHALL be written over the keys of `Body`. The SDK SHALL NOT export methods with the suffix `Raw`.

#### Scenario: Raw body passes through
- **WHEN** a caller uses `client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "dev01", "c8y_IsDevice": map[string]any{}}})` in dry-run mode
- **THEN** the request body is `{"c8y_IsDevice":{},"name":"dev01"}`

#### Scenario: Typed fields win over the body
- **WHEN** a caller creates an alarm with `alarms.CreateOptions{Body: map[string]any{"type": "a", "text": "x"}, Type: "b"}` in dry-run mode
- **THEN** the request body has `"type":"b"` and `"text":"x"`

#### Scenario: References in a raw body are resolved
- **WHEN** a caller creates an operation with `Body` holding `"deviceId": "name:dev01"` and the fake server has one device named `dev01` with id 42
- **THEN** the request body has `"deviceId":"42"`

### Requirement: References are strings
A parameter or option field that refers to a resource SHALL have type `string` and SHALL accept an id or a resolver form (`name:`, `ext:<type>:<id>`, `query:`, or a prefix registered with `RegisterResolver`). Packages SHALL provide the forms as functions that return `string` (`ByID`, `ByName`, `ByExternalID`, `ByQuery`, `ByVersion`, ...). The SDK SHALL NOT export types whose name ends in `Ref`, nor a function `NewRef`.

#### Scenario: Name reference in a filter
- **WHEN** a caller lists events with `events.ListOptions{Source: managedobjects.ByName("dev01")}` and the fake server has one device `dev01` with id 42
- **THEN** the list request has the query parameter `source=42`

#### Scenario: Version reference
- **WHEN** a caller uses `client.Repository.Firmware.Versions.Get(ctx, firmwareversions.ByVersion("1.0.0", "100"), firmwareversions.GetOptions{})` and the fake server has that version with id 200
- **THEN** the final request path is `/inventory/managedObjects/200`

### Requirement: One resolver signature
Every exported `ResolveID` method of a service SHALL have the signature `ResolveID(ctx context.Context, <parent string>..., ref string, meta map[string]any) (string, error)`. A resolver SHALL take the tenant from the context (`api.WithTenant`) or the client, not from a parameter.

#### Scenario: Tenant from the context
- **WHEN** a caller uses `client.UserGroups.ResolveID(api.WithTenant(ctx, "t2"), "name:admins", nil)` against a fake server
- **THEN** the lookup request path starts with `/user/t2/groups`

### Requirement: Ambiguous references have a typed error
When a reference to a user, tenant, binary, UI plugin or DTM asset matches more than one resource, the SDK SHALL return an error for which `errors.Is(err, core.ErrAmbiguous)` is true and `errors.As(err, &*core.AmbiguousError)` gives the resource kind, the reference and the matched ids. The error text SHALL be the text the SDK returns for this case today. In the lookup mode `api.NameLookupStrict` (the default), a `name:` or `query:` reference of the inventory family (managed objects, devices, device groups, agents, device profiles, smart groups, and the device references of the other services) and of the repository items (software, firmware, configuration) SHALL fail in the same way when it matches more than one object, with the ids of the first two matches; in the mode `api.NameLookupFirstMatch` it SHALL resolve to the first match the platform returns. The godoc of each `ByName` and `ByQuery` SHALL say so.

#### Scenario: Two users with a matching name
- **WHEN** a caller gets a user by a name that matches the users with ids `alice1` and `alice2` on the fake server
- **THEN** `errors.As` gives an `*core.AmbiguousError` with `Matches` `["alice1", "alice2"]`, `api.IsAmbiguous(err)` is true, and the error text is unchanged

#### Scenario: Two devices with the same name
- **WHEN** a caller gets `managedobjects.ByName("dev01")` and the fake server has two devices named `dev01` with ids 1 and 2
- **THEN** the result fails, `api.IsAmbiguous(err)` and `api.IsLookupError(err)` are true, `errors.As` gives an `*core.AmbiguousError` with `Matches` `["1", "2"]`, and the lookup request has `pageSize=2`

#### Scenario: First match on request
- **WHEN** the same call runs on a client with `ClientOptions.NameLookup = api.NameLookupFirstMatch`, or with `api.WithNameLookup(ctx, api.NameLookupFirstMatch)`
- **THEN** the result is device 1 with no error, and the lookup request has `pageSize=1`, as before

#### Scenario: Get or create with an ambiguous name
- **WHEN** a caller calls `client.Devices.GetOrCreate(ctx, "name:dev01", ...)` in the default mode with the two devices on the fake server
- **THEN** the result fails with `api.IsAmbiguous(err)` true, no POST is sent and `Meta["found"]` is not set

#### Scenario: Scoped and repository families
- **WHEN** the fake server has two device groups named `g`, two agents named `a` and two software items named `s`
- **THEN** `DeviceGroups.Get(ctx, "name:g")`, `Agents.Get(ctx, "name:a")` and `Repository.Software.Items.Get(ctx, "name:s")` each fail with `api.IsAmbiguous(err)` true in the default mode and return the first match with `NameLookupFirstMatch`

### Requirement: Iterators have one type
Every `ListAll` method SHALL return `*pagination.Iterator[T]`. A method whose name ends in `Stream` and is not a `Subscribe*` method SHALL return `*pagination.Iterator[T]`, and no other method SHALL return one. No package SHALL declare an alias of `pagination.Iterator`.

#### Scenario: A stream returns an iterator
- **WHEN** `TestServiceShape` reads `ManagedObjects.CreateBulkStream` and `UpdateBulkStream`
- **THEN** both return `*pagination.Iterator[jsonmodels.ManagedObject]` and need no exception entry

#### Scenario: An iterator from another method
- **WHEN** a method which is neither `ListAll...` nor named `...Stream` returns `*pagination.Iterator[T]`
- **THEN** `TestServiceShape` fails and names the method

#### Scenario: No iterator aliases
- **WHEN** `TestAPISurfaceRules` parses `pkg/c8y/api/...`
- **THEN** it finds no `type X = pagination.Iterator[...]`

### Requirement: Same concept, same option field
Option structs SHALL name the tenant `Tenant string`. A cascade flag SHALL be named after its query parameter, and `ForceCascade` SHALL have type `*bool` where nil keeps the package default. A status filter SHALL use the typed enum of package `types`.

#### Scenario: Software delete keeps its default
- **WHEN** a caller deletes a software item with `softwareitems.DeleteOptions{}` in dry-run mode
- **THEN** the request has `forceCascade=true`, as before the change

#### Scenario: Tenant field on trusted certificates
- **WHEN** a caller lists trusted certificates with `trustedcertificates.ListOptions{Tenant: "t2"}`
- **THEN** the request path is `/tenant/tenants/t2/trusted-certificates`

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

### Requirement: Method names
A method that returns raw bytes SHALL be named `Download`, `Download<Noun>` or `Export`. `All` SHALL appear in the name of a list method (one named `List...` or returning an iterator) only as the prefix `ListAll`. A method which is not a list MAY have `All` in its name when that is the name of the platform operation (`Users.LogoutAllUsers`, `logoutAllUsers`). Get-or-create and upsert SHALL be the methods `GetOrCreate(ctx, <parent string>..., ref string, opt CreateOptions)` and `Upsert(ctx, <parent string>..., ref string, opt CreateOptions)`, with no `ref` in a package of a single resource. An upsert or get-or-create which has no lookup by a reference is a permanent exception with a reason: `alarms.Upsert(ctx, opt CreateOptions)` (the platform matches an active alarm by its type and source in the body), the `GetOrCreate` and `Upsert` of the digital twin definitions (found by the identifier and contexts in the body) and `smartresttemplates.Upsert` (found by its external id, `opt.Name`).

#### Scenario: Binary download
- **WHEN** a caller uses `client.Binaries.Download(ctx, "77", binaries.DownloadOptions{})` against a fake server
- **THEN** the request is `GET /inventory/binaries/77` and the result holds the bytes

#### Scenario: The operation name of a non-list method
- **WHEN** `TestServiceShape` reads `Users.LogoutAllUsers(ctx, tenant, opt)`, which returns `op.Result[core.NoContent]`
- **THEN** it needs no exception entry, while a method named `ListAllFooAll` or a `...All...` method that returns an iterator fails

#### Scenario: Get or create by name
- **WHEN** a caller uses `client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByName("dev01"), managedobjects.CreateOptions{Name: "dev01"})` and no `dev01` exists
- **THEN** the SDK sends one lookup and one `POST /inventory/managedObjects`, and a second call sends only the lookup

### Requirement: Context switches and getters
Every boolean request switch in package `api` SHALL be `WithX(ctx, enabled bool) context.Context` with a getter `IsX(ctx) bool`. Value getters SHALL be named `XFromContext(ctx) (T, bool)`.

#### Scenario: No-auth switch round trip
- **WHEN** a context is created with `api.WithNoAuth(ctx, true)`
- **THEN** `api.IsNoAuth(ctx)` is true and a request with it has no `Authorization` header

### Requirement: Sub-service fields
Every exported field of a service struct SHALL be a named pointer to a sub-service. Service structs SHALL NOT embed another service and SHALL NOT export resolver helpers. Service constructors that take internal types SHALL NOT be exported.

#### Scenario: Firmware items
- **WHEN** a caller uses `client.Repository.Firmware.Items.Get(ctx, "10", firmwareitems.GetOptions{})`
- **THEN** the request path is `/inventory/managedObjects/10`

### Requirement: Drift is caught by tests
The tests `TestServiceShape` and `TestAPISurfaceRules` SHALL fail when an exported method, type or field breaks a requirement of this capability and is not listed in their exception table, and SHALL fail when an exception entry matches nothing.

#### Scenario: New method with an old shape
- **WHEN** a contributor adds `func (s *Service) Get(ctx context.Context, id string) op.Result[T]` to a service
- **THEN** `go test ./pkg/c8y/api -run TestServiceShape` fails and names the method

#### Scenario: Stale exception
- **WHEN** an exception entry names a method that now has the right shape or no longer exists
- **THEN** the test fails and names the entry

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
A `List`, `ListAll`, `Count` or `Find` method of the inventory family (devices, agents, managed objects, device groups, device profiles, smart groups) that sends a query (`q` or `query`) SHALL fold `Type`, `FragmentType` and `Owner` into that query and SHALL NOT send them as separate parameters, as `Devices.List` does. A filter that the live matrix test records as ignored together with `q` or `query`, and that the inventory query language cannot express, SHALL make the method fail with a validation error that names both fields, without a request. A filter that the matrix records as applied SHALL be sent as it is and SHALL be documented as applied in the godoc of its field. Without a query, the filters SHALL be sent as they are; the lists of `devicegroups`, `agents`, `smartgroups` and `deviceprofiles` always send one (requirement "Typed inventory lists are scoped by default"). The live matrix test SHALL measure every filter parameter of GET /inventory/managedObjects (`type`, `fragmentType`, `text`, `owner`, `onlyRoots`, `childDeviceId`, `childAdditionId`, `childAssetId`, `ids`) with `q` and with `query`, SHALL check each selective filter with a control request without a query, and SHALL assert every recorded outcome, so a change of platform behavior fails the test-live job. `TestAPISurfaceRules` SHALL fail when an options type with a query field and a filter field has no `inventoryfold` call in its package, unless it is a permanent exception.

#### Scenario: Agents by type with a query
- **WHEN** a caller uses `client.Agents.List(ctx, agents.ListOptions{Query: "$filter=(name eq 'a*')", Type: "myType"})` in a dry run
- **THEN** the request has a `query` whose filter requires both `name eq 'a*'` and `type eq 'myType'`, and the request has neither a `type` nor a `q` parameter

#### Scenario: Managed objects with a device query and a fragment
- **WHEN** a caller uses `client.ManagedObjects.List` with `DeviceQuery` and `FragmentType: "c8y_X"` set, in a dry run
- **THEN** the request's `q` contains `has(c8y_X)` and the request has no `fragmentType` parameter

#### Scenario: A filter that cannot be folded
- **WHEN** the matrix records that a filter P is ignored with `q`, and a caller sets P together with the query field of a `List` method
- **THEN** the method returns `op.StatusFailed` with an error naming P and the query field, and sends no request

#### Scenario: Find devices by type with a query
- **WHEN** a caller uses `client.Devices.Find(ctx, devices.FindOptions{Query: "$filter=(name eq 'a*')", Type: "myType", FragmentType: "c8y_X"})` in a dry run
- **THEN** the request has a `query` whose filter requires `name eq 'a*'`, `type eq 'myType'` and `has(c8y_X)`, and the request has no `type` or `fragmentType` parameter

#### Scenario: Find devices by ids with a query
- **WHEN** a caller uses `client.Devices.Find(ctx, devices.FindOptions{Query: "$filter=(name eq 'a*')", IDs: []string{"1", "2"}})`
- **THEN** `result.Status` is `op.StatusFailed`, `result.Err` names `IDs` and `Query`, and the fake server records no request

#### Scenario: Find devices without a query
- **WHEN** a caller uses `client.Devices.Find(ctx, devices.FindOptions{Type: "myType", IDs: []string{"1"}})` in a dry run
- **THEN** the request has the parameters `type=myType` and `ids=1` and no `query`, as before

#### Scenario: Device groups by fragment with a query
- **WHEN** a caller uses `client.DeviceGroups.List(ctx, devicegroups.ListOptions{Query: "$filter=(name eq 'g*')", FragmentType: "c8y_X"})` in a dry run
- **THEN** the request's `query` contains `has(c8y_X)` and the request has no `fragmentType` parameter; `client.DeviceProfiles.List` and `client.SmartGroups.List` do the same with `Type` and `FragmentType`

#### Scenario: Child filters follow the matrix
- **WHEN** a caller uses `client.ManagedObjects.List` with `Query` and `ChildAdditionID` (or `ChildAssetID`) set, in a dry run
- **THEN** the request is the one the recorded outcome calls for: the parameter is sent next to the query when the matrix records it as applied, it is a condition of the query when the matrix records a working fold, and otherwise the method fails with an error naming the field and `Query` and sends no request

#### Scenario: New options type that combines a query with a filter
- **WHEN** a contributor adds an options type with `Query string` tagged `url:"query"` and `Owner string` tagged `url:"owner"` to a public package and sends it with `httpcore.QueryParameters` without `inventoryfold`
- **THEN** `TestAPISurfaceRules` fails and names the type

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

### Requirement: Count for the main collections
`events`, `measurements` and `operations` SHALL have `Count(ctx, opt CountOptions) op.Result[int64]`, with `CountOptions` an alias of the package's `ListOptions`. The request SHALL be the list request with `pageSize=1` and `withTotalPages=true`, without `currentPage`, and for measurements without `revert`. The count SHALL be `statistics.totalPages` of the response; a response without it SHALL fail with an error that wraps `core.ErrNoTotal`.

#### Scenario: Count the events of a device
- **WHEN** a caller uses `client.Events.Count(ctx, events.CountOptions{Source: "12", Type: "c8y_Test"})` in dry-run mode
- **THEN** the request is `GET /event/events?pageSize=1&source=12&type=c8y_Test&withTotalPages=true`

#### Scenario: Count measurements as the CLI does
- **WHEN** a caller uses `client.Measurements.Count(ctx, measurements.CountOptions{Source: "12"})` in dry-run mode
- **THEN** the request is `GET /measurement/measurements?pageSize=1&source=12&withTotalPages=true`, with no `revert` parameter, the request that `c8y measurements assert count` sends for device 12 (pkg/cmd/measurements/assert/count_count.manual.go:93)

#### Scenario: Missing statistics
- **WHEN** the fake server answers the count request with `{"operations":[]}` and no `statistics`
- **THEN** the result has an error for which `errors.Is(err, core.ErrNoTotal)` is true, not the count 0

### Requirement: Get or create in the inventory family
`agents`, `devicegroups`, `deviceprofiles` and `smartgroups` SHALL have `GetOrCreate(ctx, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject]`. The lookup SHALL use the service's scoped resolver, so `name:` and `query:` only find managed objects of that family. `Agents.GetOrCreate` SHALL also take an `ext:` reference and handle it as `Devices.GetOrCreate` does: the external id is looked up, and when it is not found the managed object is created with `c8y_IsDevice` and `com_cumulocity_model_Agent` and the external id is bound to it; the object an external id names is returned as it is. When the lookup finds nothing, the managed object SHALL be created with the defaults of the service's `Create`. The result SHALL have `Meta["found"]` and `Status` Created when it was created, as `managedobjects.GetOrCreate` does. Every get-or-create (these four, `devices`, `managedobjects` and the repository services) SHALL create only when the lookup result is a not-found; any other lookup error SHALL end the call with that error, with the reference in its text, and SHALL NOT create.

#### Scenario: Group created once
- **WHEN** a caller uses `client.DeviceGroups.GetOrCreate(ctx, devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})` twice against a fake server with no group
- **THEN** the first call sends the scoped lookup and one `POST /inventory/managedObjects` with `c8y_IsDeviceGroup` and the type `c8y_DeviceGroup`, and the second call sends the scoped lookup and a `GET` of the found group, no `POST`, and returns the same id

#### Scenario: A name used by another family
- **WHEN** the fake server has a device named `Plant A` and a caller uses `client.DeviceGroups.GetOrCreate` with `name:Plant A`
- **THEN** a device group is created; the device is not returned

#### Scenario: Agent by external id
- **WHEN** a caller uses `client.Agents.GetOrCreate(ctx, "ext:c8y_Serial:A1", agents.CreateOptions{Name: "A1"})` twice against a fake server without that external id
- **THEN** the first call sends the identity GET and one POST whose body has `c8y_IsDevice` and `com_cumulocity_model_Agent`, the external id `c8y_Serial` `A1` is bound to the new object and the result has `Status` `op.StatusCreated`; the second call returns the same id with `Meta["found"] == true` and sends no POST

#### Scenario: External id on the other family services
- **WHEN** a caller uses `client.DeviceGroups.GetOrCreate(ctx, "ext:c8y_Serial:G1", devicegroups.CreateOptions{})`
- **THEN** the call fails before any request with the error of the device group resolver, as `client.DeviceGroups.Get` does

#### Scenario: Lookup fails with a server error
- **WHEN** the identity GET of `client.Devices.GetOrCreate(ctx, "ext:c8y_Serial:SN-1", ...)` gets 500
- **THEN** the result has the 500 error, its text contains `ext:c8y_Serial:SN-1`, and the fake server records no POST

#### Scenario: Dry run of an existing group
- **WHEN** the fake server has the group `Plant A` and a caller uses `client.DeviceGroups.GetOrCreate(api.WithDryRun(ctx, true), devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})`
- **THEN** the fake server records the scoped lookup and the GET of the group and no POST, and the result has the group's id with `Meta["found"] == true`

### Requirement: Devices.Create marks a device
`devices.Service.Create` SHALL add `c8y_IsDevice: {}` to a map body and to the typed fields when they do not set it, as `devicegroups.Service.Create` adds `c8y_IsDeviceGroup`. A raw body (`json.RawMessage`, `[]byte` or `string`) SHALL be sent unchanged.

#### Scenario: Typed fields
- **WHEN** a caller uses `client.Devices.Create(dryCtx, devices.CreateOptions{Name: "d1"})`
- **THEN** the body is `{"c8y_IsDevice":{},"name":"d1"}`

#### Scenario: Raw body as the CLI sends it
- **WHEN** a caller passes `Body: json.RawMessage(`{"name":"d1","c8y_IsDevice":{}}`)`
- **THEN** the body is sent byte for byte

### Requirement: Count and List encode filters alike
A field that `CountOptions` and `ListOptions` of the same package share SHALL have the same `url` tag, so a count sends the filter as the list does. A drift test SHALL compare the pairs of alarms, events, measurements and operations. `alarms.CountOptions` SHALL have `WithSourceChildren` and `WithSourceAdditions`, which the count endpoint takes.

#### Scenario: Alarm count with several statuses
- **WHEN** a caller uses `client.Alarms.Count(dryCtx, alarms.CountOptions{Status: []types.AlarmStatus{"ACTIVE", "CLEARED"}, Severity: []types.AlarmSeverity{"MAJOR", "MINOR"}})`
- **THEN** the query has `severity=MAJOR,MINOR` and `status=ACTIVE,CLEARED` once each (URL-encoded), as `client.Alarms.List` sends them

#### Scenario: Alarm count with the child filters
- **WHEN** a caller uses `client.Alarms.Count(dryCtx, alarms.CountOptions{Source: "1", WithSourceChildren: true, WithSourceAdditions: true})`
- **THEN** the query has `withSourceChildren=true` and `withSourceAdditions=true`

#### Scenario: The CLI count matches v2.59.0
- **WHEN** go-c8y-cli runs `c8y alarms count --status ACTIVE,CLEARED --dry`
- **THEN** the request has one `status` parameter with `ACTIVE,CLEARED`, as v2.59.0 sent

### Requirement: The name lookup mode is set on the client or the call
Package api SHALL define `NameLookup` with `NameLookupStrict` as its zero value and `NameLookupFirstMatch`. `ClientOptions.NameLookup` SHALL set the mode of every lookup of the client, and `api.WithNameLookup(ctx, mode)` SHALL set it for the calls made with that context and win over the client. The mode SHALL NOT change an `ext:` reference or an id. A dry run SHALL apply the mode, because reference lookups are sent in a dry run.

#### Scenario: Call wins over client
- **WHEN** a client has `NameLookup: api.NameLookupFirstMatch` and a caller resolves `name:dev01` with `api.WithNameLookup(ctx, api.NameLookupStrict)` while two devices have that name
- **THEN** the call fails with `api.IsAmbiguous(err)` true

#### Scenario: One match
- **WHEN** one device is named `dev02` and a caller resolves `name:dev02` in the default mode
- **THEN** one request is sent and the result is the id of that device

### Requirement: Typed inventory lists are scoped by default
`List` and `ListAll` of `devicegroups`, `agents`, `smartgroups` and `deviceprofiles` SHALL send the scope of the service as the query when `ListOptions.Query` is empty: `devicegroups.ScopeToGroups("")`, `agents.ScopeToAgents("")`, `smartgroups.ScopeToSmartGroups("")` and `deviceprofiles.ScopeToDeviceProfiles("")`, with `Type` and `FragmentType` folded into it. A non-empty `Query` SHALL be sent as it is. All four services SHALL send the query as the `query` parameter, the name lookups included. The godoc of each package and of each `ListOptions.Query` SHALL say what an empty query lists and that a caller's own query is not scoped.

#### Scenario: Device groups with empty options
- **WHEN** a caller uses `client.DeviceGroups.List(ctx, devicegroups.ListOptions{})` and `ListAll` against the fake server with its seed data, one device group and one device
- **THEN** `List` sends `query=$filter=has(c8y_IsDeviceGroup)&withChildren=false`, `ListAll` sends `pageSize=2000&query=$filter=(_id gt '0' and (has(c8y_IsDeviceGroup))) $orderby=_id asc&withChildren=false`, and both return the group only

#### Scenario: The other three with empty options
- **WHEN** a caller uses `List` with empty options of `client.Agents`, `client.SmartGroups` and `client.DeviceProfiles`
- **THEN** the requests have `query=$filter=has(com_cumulocity_model_Agent)`, `query=$filter=type eq 'c8y_DynamicGroup'` and `query=$filter=type eq 'c8y_Profile'`, no `q`, and each returns only objects of its kind

#### Scenario: Type without a query
- **WHEN** a caller uses `client.DeviceGroups.List(ctx, devicegroups.ListOptions{Type: devicegroups.TypeDeviceSubGroup})`
- **THEN** the request has `query=$filter=(has(c8y_IsDeviceGroup)) and (type eq 'c8y_DeviceSubgroup')` and no `type` parameter

#### Scenario: A caller's own query
- **WHEN** a caller uses `client.DeviceGroups.ListAll(ctx, devicegroups.ListOptions{Query: "$filter=(has(c8y_IsDeviceGroup)) $orderby=name"})`
- **THEN** the request's `query` is that query unchanged, as go-c8y-cli sends it

#### Scenario: An agent that is not a device
- **WHEN** the fake server has an object with `com_cumulocity_model_Agent` and without `c8y_IsDevice` named `svc-agent`, and a caller uses `client.Agents.ListAll` with empty options and `client.Agents.Get(ctx, agents.ByName("svc-agent"), agents.GetOptions{})`
- **THEN** both requests use `query`, the list has the object, and the lookup returns it

### Requirement: The Notification 2.0 subscription source is a reference
`notification2.CreateOptions.Source` SHALL be a `string` reference (an id, `name:`, `ext:` or `query:`). When it is set, `Notification2.Create` SHALL resolve it with the device resolver and send `"source": {"id": "<id>"}`, over a `source` of `Body`. Without it, the `source.id` of `Body` SHALL be resolved as today.

#### Scenario: Source by name
- **WHEN** the fake server has the device `dev01` with id 12 and a caller uses `client.Notification2.Create(ctx, notification2.CreateOptions{Subscription: "s1", Context: "mo", Source: "name:dev01", SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarms"}}})`
- **THEN** the POST body has `"source":{"id":"12"}`

#### Scenario: Source by id in a dry run
- **WHEN** a caller uses the same call with `Source: "12"` under `api.WithDryRun`
- **THEN** the dry-run request body has `"source":{"id":"12"}` and no lookup is sent

### Requirement: Repository versions leave out patches
`firmwareversions` and `softwareversions` SHALL leave out every managed object with the fragment `c8y_Patch`. `List` and `ListAll` SHALL send `not(has(c8y_Patch))` right after the type term of their query, and the lookup of `ByVersion` and `ByVersionAndName` SHALL send the same query, so `Get`, `Update`, `Delete`, `ResolveID`, `GetOrCreate`, `Upsert` and `DeleteAndCreate` never match a patch. A caller's `Query` SHALL be added to the filter and SHALL NOT remove the patch term. The godoc of both packages, of `ListOptions` and of the reference functions SHALL say that patches are left out and that `firmwarepatches` reads the patches of a firmware.

#### Scenario: Firmware version list
- **WHEN** the fake server has a firmware F with versions 1.0.0 and 2.0.0 and a patch 1.0.1 (dependency 1.0.0), and a caller uses `client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: F})` and `ListAll` with page size 1
- **THEN** both return the two versions only, and the request's `query` is `$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and bygroupid(<F>) $orderby=c8y_Firmware.version,creationTime`

#### Scenario: Version filter
- **WHEN** a caller uses `client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: "12345", Version: "1.0.0"})` in a dry run
- **THEN** the request's `query` is `$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and (c8y_Firmware.version eq '1.0.0') and bygroupid(12345) $orderby=c8y_Firmware.version,creationTime`

#### Scenario: A version reference with the number of a patch
- **WHEN** the fake server has the firmware F of the first scenario and a caller uses `Get`, `Update` and `Delete` of `client.Repository.Firmware.Versions` with `firmwareversions.ByVersion("1.0.1", F)`, and `Get` with `firmwareversions.ByVersionAndName("1.0.1", <name of F>)`
- **THEN** each fails before its request with an error for which `errors.Is(err, core.ErrNotFound)` is true, and the patch 1.0.1 still exists unchanged

#### Scenario: Get or create by the number of a patch
- **WHEN** the fake server has the firmware F of the first scenario and a caller uses `client.Repository.Firmware.Versions.GetOrCreate(ctx, firmwareversions.ByVersion("1.0.1", F), firmwareversions.CreateVersionOptions{FirmwareID: F, Version: "1.0.1"})` twice
- **THEN** the first call creates a version 1.0.1 with `Status` `op.StatusCreated` and `Meta["found"] == false`, the second returns the same id with `Meta["found"] == true`, and the patch 1.0.1 is unchanged; `Upsert` with the same arguments on a fresh tree creates a version too

#### Scenario: A version and a patch with one number
- **WHEN** the fake server has a firmware with a version 1.0.1 and a patch 1.0.1, and a caller uses `client.Repository.Firmware.Versions.Get(ctx, firmwareversions.ByVersion("1.0.1", F), firmwareversions.GetOptions{})` with the default (strict) name lookup
- **THEN** the call returns the version, not an ambiguity error

#### Scenario: Software versions and a software patch
- **WHEN** the fake server has a software S with versions 1.0.0 and 2.0.0 and a software version 1.0.1 with `c8y_Patch: {dependency: "1.0.0"}`, and a caller uses `client.Repository.Software.Versions.List` with `SoftwareID: S`, `List` with empty options, and `Get` with `softwareversions.ByVersion("1.0.1", S)`
- **THEN** both lists leave out the 1.0.1 object, the list with empty options sends `$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch)) $orderby=c8y_Software.version,creationTime`, and `Get` fails with an error for which `errors.Is(err, core.ErrNotFound)` is true

### Requirement: The patch service returns only patches
`firmwarepatches` SHALL keep `has(c8y_Patch)` in the query of `List`, `ListAll` and of its references (`ByVersion`, `ByVersionAndName`, `ByVersionAndDependency`), so a firmware version is never returned as a patch.

#### Scenario: Patches of a firmware
- **WHEN** the fake server has the firmware F of "Firmware version list" and a caller uses `client.Repository.Firmware.Patches.List(ctx, firmwarepatches.ListOptions{FirmwareID: F})`
- **THEN** it returns the patch 1.0.1 only

#### Scenario: A patch reference with the number of a version
- **WHEN** a caller uses `client.Repository.Firmware.Patches.Get` with `firmwarepatches.ByVersion("1.0.0", F)`, with `firmwarepatches.ByVersion("1.0.1", F)`, with `firmwarepatches.ByVersionAndDependency("1.0.1", "1.0.0", F)` and with `firmwarepatches.ByVersionAndDependency("1.0.1", "9.9.9", F)`
- **THEN** the first and the last fail with an error for which `errors.Is(err, core.ErrNotFound)` is true, and the other two return the patch 1.0.1

