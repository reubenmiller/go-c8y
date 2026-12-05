## Context

This is the last change of round 4. It lands after honest-results, so the renames do not conflict with the result work, and its docs describe the final API. PR 4a holds every breaking change. PR 4b is docs and examples only. The user decided on 2026-12-05 that the public test package (`c8ytest`) comes after v2.0.0. Round 4 only makes the examples copyable and keeps the fake server internal.

## Decisions

### D1. Membership identity is positional, and the SDK builds the body

```go
// usergroups/users
func (s *Service) List(ctx context.Context, group string, opt ListOptions) op.Result[jsonmodels.User]
func (s *Service) ListAll(ctx context.Context, group string, opt ListOptions) *pagination.Iterator[jsonmodels.User]
func (s *Service) AssignUser(ctx context.Context, group, user string, opt AssignUserOptions) op.Result[jsonmodels.UserReference]
func (s *Service) UnassignUser(ctx context.Context, group, user string, opt UnassignUserOptions) op.Result[core.NoContent]

// userroles/users and userroles/usergroups
func (s *Service) AssignRole(ctx context.Context, user, role string, opt AssignRoleOptions) op.Result[jsonmodels.RoleReference]
func (s *Service) UnassignRole(ctx context.Context, user, role string, opt UnassignRoleOptions) op.Result[core.NoContent]
```

The order is the path order: the outer resource (group or user) first, then the member. The options keep `Tenant` and `Body`.

`AssignUser` resolves `group` with the user group resolver and `user` as follows:
- a value that contains `/users/` is a self link and is used as it is;
- a resolver form (`name:`, a registered prefix) is resolved with the user resolver;
- any other value is a user id, and the self link is built from the client base URL, the tenant and the escaped id, with no request. This is what `UserSelfLink` does today (users/api.go:349-361).

The SDK writes `user.self` over `opt.Body`. When `user` is empty, `opt.Body` is sent as it is (a caller that sends a template with its own `user.self`). `AssignRole` does the same with `role.self`.

`UserSelfLink`, `UserID`, `RoleSelfLink` and `RoleID` become unexported. Their job in the SDK is now internal. Their other job, turning CLI input (a JSON document, a self link or a name) into an id, belongs to the CLI. The CLI copies them into `pkg/cmdparser` with table tests for each input form.

Alternative: keep the helpers exported and only move the identity. Rejected, because the godoc of the helpers describes CLI input forms, and every exported helper is frozen for v2.

Alternative: take a typed reference (`UserRef`). Rejected by rule R4 of one-crud-shape (references are strings).

CLI parity: the CLI keeps its own user lookup (`c8ystream.UserWithWildcards`, which resolves a wildcard to the first match as v2.59.0 did) and passes the self link it computes today. A self link goes through the SDK unchanged, so the body and the number of requests stay the same.

### D2. The by-name lookups stay, with a positional name

`GetByUsername(ctx, username string, opt GetByUsernameOptions)` and `GetByName(ctx, name string, opt GetByNameOptions)` keep their own endpoints (`/user/{tenant}/userByName/{username}` and `/user/{tenant}/groupByName/{name}`). The `name:` resolver of user groups already calls `GetByName` (usergroups/api.go:116), so the lookup is shared.

Alternative: delete them and use `Get(ctx, ByName(...))`. Rejected: that sends two requests where v2.59.0 sent one, and the CLI must keep the request shape of `usergroups getByName` and `users getUserByName`.

### D3. The drift test covers every request method

`shapeIdentityFields` gains `GroupID`, `UserID`, `RoleID`, `Username`, `GroupName`, `FirmwareID` and `SoftwareID`. `TestServiceShape` checks the options struct of every request method (core verbs and the general shape), not only `Get`, `Update` and `Delete`. A field with one of these names is allowed only when it is a filter or a body value, and it needs a permanent exception:

- `firmwareversions.ListOptions.FirmwareID`, `firmwarepatches.ListOptions.FirmwareID`, `softwareversions.ListOptions.SoftwareID`: a `bygroupid` filter of an inventory query, not a path segment.
- `firmwareversions.CreateVersionOptions.FirmwareID`, `firmwarepatches.CreatePatchOptions.FirmwareID`, `softwareversions.CreateVersionOptions.SoftwareID`: the parent of a get-or-create that may also create the parent, so it is input data.

The extended check also finds three dead fields: `firmwareversions.CreateOptions.FirmwareID` (api.go:50), `firmwarepatches.CreateOptions.FirmwareID` (api.go:50) and `softwareversions.CreateOptions.SoftwareID` (api.go:51). `Create` already takes the parent as a positional parameter and never reads them. They are removed. No CLI or example code sets them.
- `users.ListOptions.Username` (`username` query parameter), `logintokens` `Username` (form value), `registration` `GroupID` (body value).

The test reads the `url` tag: a field tagged `url:"-"` that is not `Tenant` and not `Body` is reported as path identity unless it has an exception. This catches fields with names that are not in the list.

### D4. Go names and package names

A new go/ast rule in `TestAPISurfaceRules` splits each exported identifier into words at upper-case letters and rejects the words `Id`, `Ids`, `Url`, `Urls`, `Uri`, `Json`, `Http` and `Api`. A second rule rejects package names with `_` or an upper-case letter. At 1118ad76 the first rule finds exactly `Ids`, `ExternalIds`, `TenantId`, `JwksUri`, `GetEndpointUrl` and `WithUrlCompatibleSymbols`. `UserName` is not a broken initialism, but the platform field is `userName` and Go code says `Username` (as `authentication.BasicAuth.Username` does), so `UserName()` and `CallerInfo.UserName` are renamed by hand and the rule lists `UserName` as a rejected word.

The `binaries` `Ids` field is generated; the rename goes into the c8ygen overlay so a regeneration keeps it.

`remoteaccess_configurations` becomes `configurations`. Its import path is `pkg/c8y/api/remoteaccess/configurations`, and `Client.RemoteAccess.Configurations` does not change.

Parameter names (`ID string`) become lower case. This is not breaking and is done in the same PR.

### D5. Utility packages move to internal

Before each move the PR greps go-c8y-cli v3 and examples/ again for the import path. At 546df1ac and 1118ad76 these have no importer outside the SDK: `proxy`, `encoding`, `matcher`, `wsurl`, `zipUtilities`, `encrypt`, `mapbuilder`, `wsconnadapter` and `tools/microservice_builder`. `go doc -all` of every importing public package shows no exported signature that names one of their types, so the move changes only import paths inside the module. `encoding`, `encrypt` and `mapbuilder` have no importer at all; they are deleted instead of moved if a build of the module and of the CLI passes without them.

`certutil` (5 examples, 1 CLI file), `password` (1 CLI file), `oauth/api`, `oauth/device`, `oauth/clientcredentials`, `remoteaccess` and `microservice` stay public.

`tools/check-api-surface.sh` gets the list of moved packages, so a later PR cannot add them back under `pkg/` without a test failure.

### D6. Enums in types

The main spec already requires typed enums in `types`. This change moves the 10 enums of the proposal and adds a test: a named string type whose values are platform values (it has constants and is used in an options or model field) and is declared outside `types` fails, unless it is on the list of SDK concepts (`pagination.StrategyKind`, `authentication.AuthType`, `LoginMethod`, `CertificateTransport`, `core.BatchApplied`, the dtm kinds, `pagination.PageSize`, `source.ID`). The list lives in the test with a reason per entry.

`bulkoperations.ListOptions.GeneralStatus` becomes `[]types.BulkOperationGeneralStatus`. Two fields keep a plain string on purpose:
- `applications.ListOptions.Type` takes a comma-separated list such as `EXTERNAL,HOSTED`.
- `measurements` `AggregationFunction` has no enum in the OAS.

### D7. One microservice constructor

Keep `New(Options)`, which the godoc, both microservice examples and the live tests use. Add `Options.Host` (empty uses `C8Y_BASEURL`) and `Options.Transport http.RoundTripper`. Remove `NewMicroservice` and `Options.HTTPClient`. The two tests that use `NewMicroservice` (lifecycle_test.go, logging_test.go) move to `New` with `Host` set to the fake server. `New` keeps calling `InitConfiguration`; a test that must not read the environment sets the environment with `t.Setenv`.

Alternative: keep `NewMicroservice` with functional options. Rejected: the rest of the SDK uses options structs, not functional options.

### D8. Package docs and a doc lint

PR 4b adds doc.go to `jsonmodels` and `jsondoc` with these parts: the Facade, `Get` and the gjson path syntax, `Decode` and `GetAs`, `Fragment[T]`, and a short section on `model` (request types) versus `jsonmodels` (response views). Every public package gets a package comment, and every exported type in `model` and `jsonmodels` gets at least one line of godoc.

The doc lint is a Go test (go/ast, in the same file as `TestAPISurfaceRules`), not revive: the repo already runs its rules that way, and a test needs no new tool in CI. It fails for a public package with no package comment and for an exported type, function or method with no doc comment, with an exception list that must be empty for `model` and `jsonmodels`.

The assessment counts about 15 copy-paste godoc errors (a comment that names another method). PR 4b fixes the ones it finds while it adds the docs; the lint cannot find them.

### D9. Copyable examples

Each Example function shows:

```go
client, err := api.NewClientFromEnvironment(api.ClientOptions{})
if err != nil {
	log.Fatal(err)
}
defer client.Close()
```

It has no `// Output:` comment, so `go test` compiles it and does not run it. The rest of the body is the code of today without `examplesetup`, so the whole body can be copied.

Today the examples also run offline against the fake server and check their output. To keep that, each package gets a hidden test (a `Test` function in a `_test.go` file, which pkg.go.dev does not show). It starts the internal fake server, points the environment at it with `t.Setenv` (`C8Y_HOST`, `C8Y_TENANT`, `C8Y_USER`, `C8Y_PASSWORD`), calls the Example function and compares the captured standard output with the expected lines that the `// Output:` comment holds today. The Example function is plain Go, so the test needs no copy of its body.

```go
func TestExample(t *testing.T) {
	examplesetup.Env(t) // fake server plus t.Setenv
	got := captureStdout(t, Example)
	if got != wantExample {
		t.Fatalf("got %q, want %q", got, wantExample)
	}
}
```

Alternative: keep `examplesetup.New()` in the visible body. Rejected: readers cannot import `internal/`. Alternative: a public `c8ytest` package now. Rejected by user decision 4 (after v2.0.0).

The 14 test files that import examplesetup are rewritten this way. `examplesetup` gets the `Env(t)` helper; it stays internal.

New programs under examples/ (each its own module, as today): `create-measurement`, `device-agent` (subscribe to the operations of one device with `SubscribeStream`, set each to `EXECUTING` and then `SUCCESSFUL` with the typed update fields of honest-results) and `list-devices-by-query`. `client-simple-v2` becomes `client-quickstart`, `issue2-realtime` is removed (realtime-client-simple covers it after realtime-streams), and `cli-demo` becomes `cli-login` if it still shows something the others do not, or is removed.

## Risks and trade-offs

- **CLI request shape for membership.** The SDK now builds the body. The CLI passes a self link, which the SDK sends unchanged, so the body is the same. The CLI offline suites (userroles and userreferences commands, with `--dry`) prove it.
- **Moving packages can break an unknown user.** The module is not tagged, so no user outside the CLI can depend on it yet. The grep runs again in the PR.
- **Hidden example tests can drift from the visible example.** Both call the same unexported function, so only the setup lines differ.
- **The enum test can flag SDK concepts.** The exception list names them with a reason, and the stale-entry check applies.
- **Renames conflict with other work.** This change runs last in round 4, after honest-results.

## Test strategy

- `TestServiceShape` with the longer `shapeIdentityFields`, the `url:"-"` rule and the new permanent exceptions; the stale-entry check.
- `TestAPISurfaceRules`: the initialism rule, the package-name rule, the enum rule, the doc lint (4b).
- Membership: offline tests for each method with an id, a self link, a `name:` form and an empty member with a template body; dry-run body tests that compare with the bodies of today.
- By name: `GetByUsername(ctx, "jdoe", ...)` sends one `GET /user/{tenant}/userByName/jdoe`.
- `task check-api-surface` with the moved packages; `go build ./...` of every example module.
- CLI: `go build ./...`, `GOOS=windows go vet ./...` and the offline suites (`test-go-offline`, `test-cli-offline`, `-realtime`, `-manual`, `-extensions`) with no expectation changes; table tests for the copied cmdparser helpers.
- `-race` is not needed beyond the normal `go test -race ./pkg/...` run, as no concurrency changes.

## Implementation notes

### PR 4a

- **D3, what the extended check finds.** The check skips `ListAll`, `GetOrCreate` and `Upsert` (they share the options of `List` and `Create`, which are checked), and the paging controls of `pagination.PaginationOptions` (`url:"-"`, never sent). On `List`, `Count`, `Download`, `Create` and the other core verbs a field whose `url` tag names a query parameter is a filter, not a path segment (so `users.ListOptions.Username` needs no entry); on `Get`, `Update`, `Delete` and every other method the old rule stays (a field of the name list is flagged whatever its tag). The design named seven exceptions; the check finds 30 permanent ones (filters of an inventory query, body values of a create, headers) and each has a reason in `service_shape_exceptions_test.go`.
- **D3, three more violations were real and are fixed, not excepted.** `applications.ListByUserOptions.Username` was the `{username}` path segment, and `remoteaccess/configurations` `ListOptions.ManagedObjectID` and `CreateOptions.ManagedObjectID` were the `{managedObjectID}` path segment (round 3 kept the type of the field and not its place). They are positional now: `Applications.ListByUser(ctx, username, opt)`, `RemoteAccess.Configurations.List(ctx, device, opt)` and `Create(ctx, device, opt)`. The CLI has six call sites of the remote access ones, all in files whose import path changes anyway. `DetectOptions.ManagedObjectID` stays: `Detect` returns `(T, error)` and is not a request method of the shape rule.
- **D1, how the references are resolved.** The membership services get their resolvers from the parent in an internal package, `pkg/c8y/internal/membership` (`Resolvers{User, Group, Role}`), through `servicefactory.New1`: `UserGroups` and `UserRoles` take the resolvers of the services they need (the client builds them from `Users.ResolveID` and `UserGroups.ResolveID`, and `UserRoles` adds its own). A self link goes through without a request; the user of the device permissions is an id or a self link (that service has no user resolver). `httpcore.Service.Tenant` is new: it gives the tenant a request would get for `{tenantId}` (the context tenant, the credentials of the context, the client, then the lookup), so the self link of an id has the tenant without a request in the common case; a dry run with no known tenant is an error, where the old `UserSelfLink` returned an empty string.
- **D4, wider rule.** The name rules read every public package under `pkg/` (not only `pkg/c8y/api`), also check the parameter names of exported functions (`ID string` is `id string`; a clash with a local `id` gives `ref`), and skip the generated `pkg/c8y/api/spec`.
- **D5, where the packages went.** The moved packages are under the root `internal/` (`internal/pkg/proxy`, `matcher`, `wsurl`, `wsconnadapter`, `ziputil`, and `internal/tools/microservice_builder`), because `pkg/remoteaccess` imports `proxy` and `wsconnadapter` and cannot import `pkg/c8y/internal`. `encoding`, `encrypt` and `mapbuilder` are deleted.
- **D6, SDK concepts found by the enum test.** Besides the list of the design: `op.Status` (the outcome of a call) and `notification2.ActionType` (the action header of a websocket message). `dtm.Action` and `dtm.DefinitionKind` are the "dtm kinds". Each is a permanent entry with a reason in `api_surface_names_test.go`.
- **D7, the transport.** `api.NewClient` replaces the `TLSClientConfig` of a `*http.Transport` it is given with its own settings. A `microservice.Options.Transport` with TLS settings of its own (a client certificate, `InsecureSkipVerify`) is therefore wrapped in another `http.RoundTripper`; the godoc of the option says so. This is how `Options.HTTPClient.Transport` behaved.
- **D4, the plural of an initialism.** The review found `notification2.SubscriptionFilter.Apis` and `jsonmodels.Notification2Subscription.SubscriptionFilterApis()`, which the rule missed because it knew `Api` but not `Apis`. The rule rejects `Apis` now and both are renamed (`APIs`, `SubscriptionFilterAPIs()`; the JSON key stays `apis`).
- **CLI parity, checked.** The dry-run output of 25 commands (the 8 membership commands with an id, a wildcard user, a group id with `--tenant` and a template body, the two by-name lookups, remote access list and create, and the commands with a renamed option) is byte for byte that of origin/v3, except for the clock in the date range of `measurements getSeries`. The CLI passes the self link or id it computed; the SDK then sends no lookup. The remote access configuration commands (`list`, `create-*`) change with the two positional methods, which the design did not list.

### PR 4b

- **D8, the doc lint is in its own file.** `TestAPISurfaceRules_Docs` is in `pkg/c8y/api/api_surface_docs_test.go` next to the other surface rules and shares `publicSourceFiles` and `checkExceptions` with them. The package comment rule covers every public package. The declaration rule (exported type, function and method) covers `model`, `jsonmodels` and `jsondoc`, as the requirement says; the other packages have about 150 undocumented declarations (`pagination`, `notification2`, `core`, `microservices`, `output/encode` and others), and the rule can take more directories later by adding them to `docRequiredDirs`. The exception table is empty and the test rejects an entry for the three packages.
- **D8, generated accessors.** Four generated accessors (`Alarm.Self`, `Event.Self`, `Measurement.Self`, `Operation.Self`) had no doc comment because the OAS property has no description. The generator writes `returns the "<property>" property` for such an accessor (tools/c8ygen/resources_gen.go), and the four generated files carry that line, so `task generate` shows no drift. The 330 hand-written accessors and constructors of `jsonmodels` got a comment of the same form, written by a one-off script.
- **D8, the copy-paste godoc errors.** A search for a comment which starts with the name of another declaration of the package found nine: `certutil.MakeEllipticPrivateKeyWithCurvePEM`, `RsaPrivateKey.SignSHA256`, `model.BulkRegistrationRecordWriter`, `microservices.NewOption`, `OptionFunc`, `NewManifest` and `ManifestOption`, plus `model.Timestamp` (copied from go-github: "since the GitHub API is inconsistent") and `model.WriteCSV` of the revocation list. They are fixed. The assessment's "about 15" counted the comments which name no declaration but say "Create a new manifest" and the like; the other cases of that kind (`GetOrCreate`, `ListSupportedSeries`, ...) read as a description of the call and do not name another one, so they stay.
- **D8, the `jsonmodels` example.** It reads a custom fragment from JSON bytes, with no client, so it keeps its `// Output:` comment and runs in `go test`; the rule of D9 (no `// Output:`) is for examples which need the client and so the environment.
- **D9, `examplesetup`.** It gets `Env(t testing.TB)` (the fake server and `t.Setenv` of `C8Y_HOST`, `C8Y_TENANT`, `C8Y_USER`, `C8Y_PASSWORD`; the other variables which select a host or credentials are set to empty) and `CaptureStdout(t, fn)`. Only the Example functions are rewritten: the 11 Example functions in 10 files (a package has one `Example`, `pkg/c8y/api` has `ExampleIsNotFound` and `ExampleWithDryRun`). The other three of the 14 files which import `examplesetup` (`dryrun_result_test.go`, `agents/list_query_test.go`, `usagestatisticsfiles/wiring_test.go`) are tests, not examples, and keep `examplesetup.New()`. Each package has its hidden `TestExample` in `example_run_test.go`, with the expected lines of the old `// Output:` comment. The hidden tests are not parallel (`t.Setenv` and the standard output are process-wide).
- **D9, `cli-demo`.** It does not show a login, so `cli-login` would mislead. It shows how the SDK option structs become cobra flags, which no other example shows, so it is renamed `examples/alarms-cli` (module path included) and not removed. `client-simple-v2` is `client-quickstart`, `issue2-realtime` is removed.
- **D9, the new programs** are each their own module (`go.mod` with the `replace` directive, a `go.sum` made by `go mod tidy`), like the other examples that have a `go.mod`, and `task check-examples` builds them. `device-agent` takes the device as an id: `operations.ListOptions.DeviceID` is a query parameter, which the SDK does not resolve.
- **D9, the other Example functions (review).** Seven Example functions outside the 14 files built their client with the internal `testclient.Must` or an internal `exampleClient()` helper, so their bodies could not be copied either. `ExampleWithRequestHook` and `ExampleClient_Request_uploadProgress` now use `api.NewClientFromEnvironment` with no `// Output:` comment and a hidden test each (against the fake server the hook example creates `sensor-01`, so its expected name changes from the old stub response). `Example_newClient` moves from the internal test package to `example_client_test.go` (package `api_test`, so it reads `api.NewClientFromEnvironment`), closes the client and gets a hidden run. `ExampleClient_Realtime` (dry run, no server) and the four `ExampleNewClient_with*` functions (an IdP that is not reachable offline) use `api.NewClient` with an error check and `defer client.Close()`; the realtime one keeps its `// Output:`.

