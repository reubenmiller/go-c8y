## Why

Everything exported at v2.0.0 is frozen for the whole major version, so the breaking items below land before v2.0.0. Source: the SDK assessment of 2026-12-04 (dimensions consistency-coverage and first-use; see docs/maintainers/assessment.md) and docs/maintainers/V2_STABILIZATION_REVIEW.md §5 (design changes to make before freezing v2). The round 4 assessment found the last places where the exported API breaks the rules of one-crud-shape, does not follow Go naming, or is larger than it needs to be. It also found that a reader cannot copy the examples.

1. **Membership services break rule R1, and no test sees it.** The identity of the addressed resource is an options field in 9 methods of the three membership services: `usergroups/users` `List`, `AssignUser` (api.go:101) and `UnassignUser` (api.go:125), `userroles/users` and `userroles/usergroups` `List`, `AssignRole` (api.go:92) and `UnassignRole` (api.go:116), and the user-scoped methods of `users/devicepermissions` (`UserScopedOptions.UserID`, api.go:111-117). `usergroups.ListByUser` and `users.ListGroupsWithUser` (users/api.go:302) carry `UserID` the same way. `firmwareversions.CreateOptions.FirmwareID`, `firmwarepatches.CreateOptions.FirmwareID` and `softwareversions.CreateOptions.SoftwareID` repeat the positional parent of `Create` and are never read. `TestServiceShape` misses them because `shapeIdentityFields` (service_shape_test.go:167) does not list `GroupID`, `UserID` or `RoleID`.
2. **The caller builds the membership body.** `AssignUser` takes `Body` as `{"user":{"self":"<link>"}}`. The CLI builds that body itself (pkg/cmd/userreferences/addusertogroup_addUserToGroup.go:139) with the exported helper `Users.UserSelfLink` (users/api.go:349). `UserID` (:369), `RoleSelfLink` (userroles/api.go:109) and `RoleID` (:172) exist for the same reason. Their godoc says they accept "the forms the CLI may supply". They are CLI input parsing in the SDK's frozen surface.
3. **The by-name lookups take the name as an option.** `users.GetByUsername` (api.go:209) and `usergroups.GetByName` (api.go:169) put the addressed name in `GetByUsernameOptions.Username` and `GetByNameOptions.GroupName`.
4. **Identifiers do not follow Go initialisms.** `Ids` (devices/api.go:70 and :124, managedobjects/api.go:148, binaries/zz_generated_options.go:28), `ExternalIds` (identity/api.go:86), `TenantId()` (jsonmodels/feature.go:31, jsonmodels/tenant_usage_statistics.go:51, model/feature.go:32), `UserName()` (jsonmodels/user.go:21, jsonmodels/managed_object_user.go:14), `CallerInfo.UserName` (microservice/validation.go:66), `JwksUri` (oauth/api/openid.go:18), `GetEndpointUrl` (oauth/api/endpoint.go:41) and `password.WithUrlCompatibleSymbols` (password/password.go:74). Two package names break the Go rules: `remoteaccess_configurations` (underscore) and `zipUtilities` (mixed case).
5. **Utility packages enlarge the frozen surface.** `pkg/proxy`, `pkg/encoding`, `pkg/matcher`, `pkg/wsurl`, `pkg/zipUtilities`, `pkg/encrypt`, `pkg/mapbuilder`, `pkg/wsconnadapter` and `pkg/tools/microservice_builder` have no importer in go-c8y-cli v3 (546df1ac) or in examples/. Their only importers are other SDK packages, and no exported signature names one of their types (checked with `go doc -all` on every importing package).
6. **Enums are declared outside `types`.** The main spec already says "Typed enums SHALL be declared once, in package `types`", but no test checks it. Outside `types` there are `model.AuditSeverity`, `model.MeasurementAggregationType`, `model.RemoteAccessProtocol`, `model.RemoteAccessCredentialsType`, `model.BulkRegistrationAuthType`, `microservices.APIVersion`, `BillingMode`, `Isolation`, `Scale` and `users.PasswordStrength`. `bulkoperations.ListOptions.GeneralStatus` is `[]string` (bulkoperations/api.go:70) while `types.BulkOperationGeneralStatus` exists.
7. **Two microservice constructors.** `microservice.New(Options)` (microservice.go:57) is documented and used by the examples. `NewMicroservice(host, ...func(*api.ClientOptions))` (microservice.go:117) is used only by two tests. `Options.HTTPClient` and `api.ClientOptions.Transport` spell the same thing twice.
8. **The data layer has no package doc.** `jsonmodels` and `jsondoc` have no doc.go, although every result goes through them. `certutil`, `microservice`, `password` and the utility packages of item 5 have no package comment.
9. **The examples cannot be copied.** 14 test files with Example functions import `internal/pkg/examplesetup`, so the first line of every example on pkg.go.dev is code a user cannot write. `examples/client-simple-v2`, `examples/issue2-realtime` and `examples/cli-demo` have names that do not say what they show.

### Corrections to the assessment

- The assessment proposed to delete `model.ManagedObject`, `Application`, `Feature`, `Firmware`, `Microservice` and `Operation`. These are request types kept on purpose by the round 2 decision (one-crud-shape, rule R6), and `model.Firmware` is the generated `c8y_Firmware` fragment. They stay. This change documents when to use `model` and when `jsonmodels` instead.
- The assessment proposed to delete `GetByUsername` and `GetByName` in favour of `Get` with a name reference. That would change the CLI request: `usergroups getByName` sends one `GET /user/{tenant}/groupByName/{name}` in v2.59.0, while `Get(ctx, usergroups.ByName(...))` resolves the name with that request and then sends a second `GET` by id. Both methods stay, with the name as a positional parameter.
- `remoteaccess_configurations` has 11 importers in the CLI, not 0. The package rename is a mechanical import change there.
- `applications.ListOptions.Type` stays a string: it takes a comma-separated list (`EXTERNAL,HOSTED`), which a single enum value cannot hold. `measurements` `AggregationFunction` stays `[]string`: the OAS has no enum for it.

## What Changes

- **BREAKING** Positional identity for membership: `usergroups/users`: `List(ctx, group string, opt)`, `ListAll(ctx, group, opt)`, `AssignUser(ctx, group, user string, opt)`, `UnassignUser(ctx, group, user string, opt)`. The same for `userroles/users` (`user`, `role`) and `userroles/usergroups` (`group`, `role`). `usergroups.ListByUser(ctx, user, opt)`, `users.ListGroupsWithUser(ctx, user, opt)` and the inventory role assignment methods of `users/devicepermissions` take the user as the first positional parameter. Each parameter accepts an id or a resolver form.
- **BREAKING** The SDK builds the membership body: `AssignUser` sends `{"user":{"self":"<self link of user>"}}` and `AssignRole` sends `{"role":{"self":"<self link of role>"}}`, written over `opt.Body`. A user or role given as a self link is sent unchanged. `UserSelfLink`, `UserID`, `RoleSelfLink` and `RoleID` are unexported. The CLI keeps copies of them in `pkg/cmdparser`.
- **BREAKING** By-name lookups: `users.GetByUsername(ctx, username string, opt)` and `usergroups.GetByName(ctx, name string, opt)`. The options keep only `Tenant`.
- **Drift test.** (not breaking) `shapeIdentityFields` gains `GroupID`, `UserID`, `RoleID`, `Username`, `GroupName`, `FirmwareID` and `SoftwareID`. The check applies to the options of every request method, not only `Get`, `Update` and `Delete`. Fields that are a filter or a body value, not a path segment, are permanent exceptions with a reason (for example `firmwareversions.ListOptions.FirmwareID`, which becomes a `bygroupid` query). The three unused parent fields of `CreateOptions` are removed.
- **BREAKING** Go names: `Ids` -> `IDs`, `ExternalIds` -> `ExternalIDs`, `TenantId()` -> `TenantID()`, `UserName()` -> `Username()`, `CallerInfo.UserName` -> `Username`, `JwksUri` -> `JWKSURI`, `GetEndpointUrl` -> `GetEndpointURL`, `WithUrlCompatibleSymbols` -> `WithURLCompatibleSymbols`. Package `remoteaccess_configurations` -> `configurations`. A new go/ast rule in `TestAPISurfaceRules` rejects exported names with `Id`, `Ids`, `Url`, `Uri` or `Json` as a word, and package names with an underscore or an upper-case letter. Parameter names such as `ID string` become lower case (not breaking).
- **BREAKING** Smaller surface: move `proxy`, `encoding`, `matcher`, `wsurl`, `encrypt`, `mapbuilder`, `wsconnadapter` and `tools/microservice_builder` under `internal/`, and `zipUtilities` to `internal/pkg/ziputil`. `certutil`, `password`, `oauth/...`, `remoteaccess` and `microservice` stay public.
- **BREAKING** Enums in `types`: move the 10 platform enums of item 6 to `types`. Type `GeneralStatus` as `[]types.BulkOperationGeneralStatus`. SDK concepts that are not platform values (`StrategyKind`, `AuthType`, `LoginMethod`, `CertificateTransport`, `BatchApplied`, the dtm kinds, `PageSize`, `source.ID`) stay where they are. A test checks the rule.
- **BREAKING** One microservice constructor: keep `microservice.New(Options)`. Remove `NewMicroservice`. `Options.Host` (empty: `C8Y_BASEURL`) and `Options.Transport http.RoundTripper` replace the host parameter and `Options.HTTPClient`.
- **Docs (PR 4b).** (not breaking) doc.go for `jsonmodels` and `jsondoc` (Facade, `Get`, `Decode`, `GetAs`, `Fragment[T]`, and when to use `model` instead). A package comment for every public package. One-line godoc for every exported model type. A doc lint in CI. README and package snippets use typed accessors and check errors.
- **Examples (PR 4b).** (not breaking) Example functions show `client, err := api.NewClientFromEnvironment(api.ClientOptions{})` and compile without `// Output:`. The fake-server setup moves to a non-visible helper in the same test package, so the offline run of the examples stays. New example programs: `create-measurement`, `device-agent` (subscribe to operations, update their status) and `list-devices-by-query`. `client-simple-v2`, `issue2-realtime` and `cli-demo` are renamed or removed.

## Breaking changes

| Old | New |
|-----|-----|
| `UserGroups.Users.AssignUser(ctx, usergroupusers.AssignUserOptions{GroupID: g, Body: b})` | `AssignUser(ctx, g, user, usergroupusers.AssignUserOptions{})` |
| `UnassignUser(ctx, UnassignUserOptions{GroupID, UserID})` | `UnassignUser(ctx, group, user, UnassignUserOptions{})` |
| `AssignRole` / `UnassignRole` / `List` with `UserID`, `GroupID`, `RoleID` options | positional `user`, `group`, `role` |
| `ListByUser`, `ListGroupsWithUser`, devicepermissions `UserScopedOptions.UserID` | positional `user` |
| `Users.UserSelfLink`, `UserID`, `UserRoles.RoleSelfLink`, `RoleID` | removed from the SDK (CLI keeps its own) |
| `firmwareversions`/`firmwarepatches.CreateOptions.FirmwareID`, `softwareversions.CreateOptions.SoftwareID` (never read) | removed; the parent is the positional parameter of `Create` |
| `GetByUsername(ctx, GetByUsernameOptions{Username: u})` | `GetByUsername(ctx, u, GetByUsernameOptions{})` |
| `GetByName(ctx, GetByNameOptions{GroupName: n})` | `GetByName(ctx, n, GetByNameOptions{})` |
| `Ids`, `ExternalIds`, `TenantId()`, `UserName()` | `IDs`, `ExternalIDs`, `TenantID()`, `Username()` |
| `CallerInfo.UserName`, `JwksUri`, `GetEndpointUrl`, `WithUrlCompatibleSymbols` | `Username`, `JWKSURI`, `GetEndpointURL`, `WithURLCompatibleSymbols` |
| `pkg/c8y/api/remoteaccess/remoteaccess_configurations` | `pkg/c8y/api/remoteaccess/configurations` |
| `pkg/proxy`, `encoding`, `matcher`, `wsurl`, `zipUtilities`, `encrypt`, `mapbuilder`, `wsconnadapter`, `tools/microservice_builder` | under `internal/` |
| `model.AuditSeverity` and the 9 other enums | `types.<Name>` |
| `bulkoperations.ListOptions.GeneralStatus []string` | `[]types.BulkOperationGeneralStatus` |
| `microservice.NewMicroservice(host, ...)`, `Options.HTTPClient` | `microservice.New(Options{Host, Transport})` |

Docs, examples and lower-case parameter names are not breaking.

## Capabilities

### New Capabilities
- `public-surface`: what the module exports, the package docs, and how the examples look.

### Modified Capabilities
- `service-shape`: "Identity is positional" covers every request method and the membership parameters; "One service per resource" says which enums go in `types` and is checked by a test; a new requirement for Go names.

## Impact

- SDK: the membership, users, usergroups, devicepermissions, devices, managedobjects, binaries, identity, applications, measurements, bulkoperations, model, jsonmodels, microservice, oauth/api and password packages; the moved utility packages and their importers; service_shape_test.go and the surface test; c8ygen overlay for `binaries` `Ids`; docs and examples.
- go-c8y-cli v3, PR 4a (size S to M, about 40 mechanical sites, no change in requests):
  - Membership, 8 commands: pkg/cmd/userroles addroletogroup (:128, :138), addroletouser (:127, :137), deleterolefromuser (:101, :104), deleterolefromgroup (:108, :111), and pkg/cmd/userreferences addusertogroup (:139, :149) and deleteuserfromgroup (:115, :118). The CLI keeps its own resolution (wildcards, as v2.59.0) and passes the resolved self link or id, so the SDK sends no extra lookup and the body is the same.
  - By name: pkg/cmd/usergroups/getbyname_getByName.go:98 and pkg/cmd/users/getuserbyname_getUserByName.go:95.
  - `ListAllGroupsWithUser` in pkg/cmd/userreferences/listusermembership (:103), and the helpers in pkg/cmdparser/reference.go (:311, :324, :333, :355), which call the CLI copies of the self-link helpers.
  - Renames: `Ids` at pkg/cmd/inventory/list_list.go:124 and count_count.go:113, `ExternalIds` at pkg/cmd/identity/find_find.go:86, `UserName()` at pkg/c8ylogin/legacyflow.go:626-627 and pkg/completion/user.go:36, `WithUrlCompatibleSymbols` at pkg/randdata/password.go:23, `MeasurementAggregationType` at pkg/cmd/measurements/getseries_getSeries.go:94, `GeneralStatus` at pkg/cmd/bulkoperations/list_list.go:101 (a string conversion), and the import path of `remoteaccess_configurations` in 11 files.
- go-c8y-cli v3, PR 4b: none.
- The offline suites of the CLI stay unchanged. No CLI command changes its output, exit code or request.
