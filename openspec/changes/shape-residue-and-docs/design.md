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
