Each numbered group is one SDK PR into `v2` and, where the CLI must change, one go-c8y-cli PR into `v3` pinned to the SDK PR head (same merge and check routine as client-lifecycle/tasks.md). PR 4a starts after honest-results PR 3b is merged. PR 4b starts after PR 4a, so the docs describe the final API.

## 4a. Identity, names, surface, enums (SDK PR 4a, size M)

- [ ] 4a.1 Drift tests first: extend `shapeIdentityFields` (`GroupID`, `UserID`, `RoleID`, `Username`, `GroupName`, `FirmwareID`, `SoftwareID`), check the options of every request method and the `url:"-"` rule of design.md D3; add the initialism, `UserName` and package-name rules and the enum rule to `TestAPISurfaceRules`; list every current violation under the reason `round 4: PR 4a` so the tests pass; add the permanent exceptions of D3 and D6
- [ ] 4a.2 Membership: positional `group`, `user` and `role` in `usergroups/users`, `userroles/users` and `userroles/usergroups` (`List`, `ListAll`, `Assign*`, `Unassign*`); the SDK builds `user.self` / `role.self` over `Body` (design.md D1); `usergroups.ListByUser`, `users.ListGroupsWithUser` and the user-scoped methods of `users/devicepermissions` take `user` positionally; dry-run body tests with an id, a self link with `%40`, a `name:` form and an empty member with a template body
- [ ] 4a.3 Unexport `UserSelfLink`, `UserID`, `RoleSelfLink` and `RoleID`
- [ ] 4a.4 `GetByUsername(ctx, username, opt)` and `GetByName(ctx, name, opt)`; the `name:` resolver of user groups uses the new signature; test that each sends one request
- [ ] 4a.5 Remove the unused `CreateOptions.FirmwareID` (firmwareversions, firmwarepatches) and `CreateOptions.SoftwareID` (softwareversions)
- [ ] 4a.6 Renames: `IDs`, `ExternalIDs`, `TenantID()`, `Username()`, `CallerInfo.Username`, `JWKSURI`, `GetEndpointURL`, `WithURLCompatibleSymbols`; the `binaries` field through the c8ygen overlay, then regenerate; lower-case parameter names; package `remoteaccess_configurations` -> `configurations`
- [ ] 4a.7 Grep go-c8y-cli v3 and examples/ again for each utility package; move `proxy`, `matcher`, `wsurl`, `wsconnadapter`, `tools/microservice_builder` under `internal/` and `zipUtilities` to `internal/pkg/ziputil`; delete `encoding`, `encrypt` and `mapbuilder` if nothing imports them, else move them; list the moved paths in tools/scripts/check-api-surface.sh
- [ ] 4a.8 Move the 10 enums of the proposal to `types`; `bulkoperations.ListOptions.GeneralStatus []types.BulkOperationGeneralStatus` with a dry-run query test
- [ ] 4a.9 `microservice.New(Options{Host, Transport})`; remove `NewMicroservice` and `Options.HTTPClient`; move lifecycle_test.go and logging_test.go to `New`
- [ ] 4a.10 Delete each `round 4: PR 4a` entry of 4a.1 as it is fixed; the tables hold only `permanent:` entries
- [ ] 4a.11 CHANGELOG migration table (the proposal's breaking list); README and docs/API_DESIGN.md for the membership calls and the renames; `go build` of every example module

## 4a (CLI). Follow the shape (CLI PR 4a, size S to M)

- [ ] 4a.12 Copy `UserSelfLink`, `UserID`, `RoleSelfLink` and `RoleID` into `pkg/cmdparser` with table tests for each input form (id, name with `@`, self link, user document, user-reference document); point pkg/cmdparser/reference.go (:311, :324, :333, :355) at the copies
- [ ] 4a.13 Membership commands: pkg/cmd/userroles addroletogroup (:128, :138), addroletouser (:127, :137), deleterolefromuser (:101, :104), deleterolefromgroup (:108, :111); pkg/cmd/userreferences addusertogroup (:139, :149), deleteuserfromgroup (:115, :118) and listusermembership (:103); keep `c8ystream.UserWithWildcards` and pass the self link or id it gives today
- [ ] 4a.14 pkg/cmd/usergroups/getbyname_getByName.go:98 and pkg/cmd/users/getuserbyname_getUserByName.go:95
- [ ] 4a.15 Renames: pkg/cmd/inventory/list_list.go:124 and count_count.go:113 (`IDs`), pkg/cmd/identity/find_find.go:86 (`ExternalIDs`), pkg/c8ylogin/legacyflow.go:626-627 and pkg/completion/user.go:36 (`Username()`), pkg/randdata/password.go:23, pkg/cmd/measurements/getseries_getSeries.go:94 (`types.MeasurementAggregationType`), pkg/cmd/bulkoperations/list_list.go:101 (`types.BulkOperationGeneralStatus(...)`), and the import path of `remoteaccess_configurations` in 11 files
- [ ] 4a.16 Offline suites with no expectation changes; the dry-run output of the 8 membership commands is unchanged

## 4b. Docs and examples (SDK PR 4b, size M, no CLI PR)

- [ ] 4b.1 doc.go for `jsonmodels` and `jsondoc` (design.md D8) with a compiled example of `GetAs` and `Fragment[T]`; the `model` versus `jsonmodels` section
- [ ] 4b.2 Package comments for `certutil`, `microservice`, `password` and every other public package without one; one-line godoc for every exported type of `model` and `jsonmodels`; fix the copy-paste godoc errors found on the way
- [ ] 4b.3 The doc test of design.md D8 in CI
- [ ] 4b.4 `examplesetup.Env(t)`; rewrite the Example functions of the 14 files that import examplesetup (design.md D9) with a hidden `TestExample` per package
- [ ] 4b.5 README and package-doc snippets use typed accessors and check `Err`
- [ ] 4b.6 New programs `examples/create-measurement`, `examples/device-agent`, `examples/list-devices-by-query`; rename `client-simple-v2` to `client-quickstart`; remove `issue2-realtime`; rename or remove `cli-demo`; update the README list of examples
- [ ] 4b.7 docs/OFFLINE_TESTING.md: drop the pass and skip counts that drift, and say that the fake server is internal until the test package after v2.0.0 (docs/ROADMAP_AFTER_V2.md)

## 4c. Close

- [ ] 4c.1 Both PRs merged; the drift tables hold only `permanent:` entries; archive this change (the service-shape delta and the new public-surface spec become part of the main specs)
