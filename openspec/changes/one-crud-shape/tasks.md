Each numbered group is one SDK PR into `v2` and one go-c8y-cli PR into `v3` pinned to the SDK PR head (see design.md, "Order of PRs"). In every group: regenerate `inventory/report.md` first and work from its rows; add the CHANGELOG migration table (old -> new); update godoc and the docs the group touches; delete the group's entries from the exception tables; run `go vet ./...`, `GOOS=windows go vet ./...`, `go test ./...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`, check-api-surface.sh and check-doc-examples.sh in the SDK, and in the CLI `go build ./...`, `GOOS=windows go vet ./...` and the offline suites (`test-go-offline`, `test-cli-offline`, `-realtime`, `-manual`, `-extensions`) with no expectation changes.

## 0. Drift tests and the rule

- [ ] 0.1 Add `pkg/c8y/api/service_shape_test.go` `TestServiceShape` (reflection over every service reachable from `Client`) as described in design.md, with `shapeExceptions` holding every current violation (reason `round 2: PR <n>`) and the 133 request methods outside the core verbs (reason `beyond core verbs`)
- [ ] 0.2 Add `pkg/c8y/api/api_surface_rules_test.go` `TestAPISurfaceRules` (go/ast) with its exception table
- [ ] 0.3 Both tests fail on an exception entry which matches nothing (unit test with a fake entry)
- [ ] 0.4 docs/API_DESIGN.md: replace "Method Patterns", "Naming conventions" and "Options Pattern" with rules R1 to R9, marked "target, being applied in round 2"

## 1. Names and aliases (api-08, api-18, api-15 renames, api-20 without embedding)

- [ ] 1.1 Delete the 51 iterator aliases; `ListAll*` return `*pagination.Iterator[T]`; list the iterator methods once in `pagination/doc.go`
- [ ] 1.2 `WithNoAuth`, `WithConflictAsError`, `WithNotFoundAsError`, `WithApprovalScope` take `enabled bool`; add `IsNoAuth`, `IsConflictAsError`, `IsNotFoundAsError`, `IsApprovalScope`, `IsNoAccept`; rename `ShouldRedactHeaders` -> `IsRedactHeaders`, `ProcessingMode` -> `ProcessingModeFromContext`, `ExtraHeaders` -> `ExtraHeadersFromContext`, `ExtraQueryParams` -> `ExtraQueryParamsFromContext`; tests for each setter/getter pair
- [ ] 1.3 Rename `binaries.Get` and `eventbinaries.Get` -> `Download`, `certificaterevocationlist.List` -> `Download`, `users.ListGroupsWithUserAll` -> `ListAllGroupsWithUser`, `usagestatistics.ListSummaryAllTenants` -> `ListTenantSummaries`; delete `alarms.Subscribe`
- [ ] 1.4 `microservices.Service.BootstrapUser` and `Loggers` become pointers; unexport the `DeviceResolver` fields of alarms, events, measurements, notification2, operations; unexport the 76 `NewService` constructors (`newService`)
- [ ] 1.5 CLI: about 14 edits (VersionIterator, context helpers, Download, ListAllGroupsWithUser, ListTenantSummaries)

## 2. References and resolvers (api-07, api-06, api-20 embedding)

- [ ] 2.1 Delete the typed refs and the `Ref` structs with `NewRef`; `By*` become package functions returning `string`; `dtm.AssetBy*` -> `dtm.By*`; option fields typed `managedobjects.DeviceRef` become `string`
- [ ] 2.2 `ResolveID(ctx, [parent,] ref string, meta map[string]any) (string, error)` everywhere; `usergroups` and `trustedcertificates` read the tenant from the context; unexport the repository `Resolver` types and fields
- [ ] 2.3 Add `core.ErrAmbiguous`, `*core.AmbiguousError`, `api.IsAmbiguous`; return them from `internal/refresolve` and dtm with the current texts; delete `dtm.ErrAmbiguousAssetRef`; document in API_DESIGN.md "Checking errors"; tests pin the texts
- [ ] 2.4 `repository/firmware.Service` and `repository/software.Service` get `Items` instead of embedding
- [ ] 2.5 CLI: about 125 edits (drop the ref conversions, `NewRef()` calls, `Repository.Firmware/Software.Items`, `api.WithTenant` at the 11 usergroups and trustedcertificates resolver calls)

## 3. Option fields and one home per concept (api-10, api-11)

- [ ] 3.1 `TenantID` -> `Tenant` in 27 fields (loginoptions through docs/c8y-oas.overlay.yml and regeneration)
- [ ] 3.2 `ForceCascade *bool` in the repository delete options; replace `softwareitems.DeleteOptions.SkipCascade` (nil keeps `forceCascade=true`); tests for the zero-value query of each
- [ ] 3.3 Typed status fields: `bulkoperations.ListOperationsOptions.Status`, `certificateauthority.CreateOptions.Status`, `registration.UpdateOptions.Status`
- [ ] 3.4 `remoteaccess` `ManagedObjectID` fields resolve resolver forms like `Source`; offline test with `name:`
- [ ] 3.5 Port `UpdateOptions{Body, File}` and the name lookup of `api/configuration` to `repository/configuration`; add a test comparing the dry-run requests of both services for the 8 CLI call sites; then delete `api/configuration` and `Client.Configuration`
- [ ] 3.6 Delete the 31 unused `api/model` copies of jsonmodels types; move `AlarmSeverity`, `AlarmStatus`, `ApplicationType`, `RetentionRuleDataType`, `TrustedCertificateStatus` to `types` (c8ygen type map for the generated alarms filter)
- [ ] 3.7 CLI: about 65 edits (configuration commands on `Repository.Configuration`, `Tenant:` fields, cascade, `types.AlarmSeverity`/`AlarmStatus`)

## 4a. CRUD shape, inventory family (api-04, api-15 GetOrCreate/Upsert)

- [ ] 4a.1 managedobjects, devices, agents, devicegroups, deviceprofiles, smartgroups, childadditions, childassets, childdevices, repository/*: R1 signatures; `CreateOptions`/`UpdateOptions` with `Body` and the typed fields `Name`, `Type`, `Fragments`; delete the `Raw` methods
- [ ] 4a.2 `GetOrCreate` and `Upsert(ctx, [parent,] ref, opt CreateOptions)`; delete the `GetOrCreateBy*`, `GetOrCreateWith`, `UpsertBy*`, `UpsertWith` variants and the four devices copies
- [ ] 4a.3 Offline tests: raw body byte-identical to before, typed fields over `Body`, references in a raw body resolved, get-or-create sends one create
- [ ] 4a.4 CLI: 42 edits

## 4b. CRUD shape, time series and files (api-04)

- [ ] 4b.1 alarms, events, measurements, operations, binaries, eventbinaries, bulkoperations, auditrecords: R1 signatures; `CreateOptions.Body` replaces `CreateRaw`; `alarms.Upsert(ctx, ref, opt)`
- [ ] 4b.2 Offline tests as 4a.3 for the typed time-series options
- [ ] 4b.3 Decide and, if yes, add `Count` to events, measurements, operations (additive)
- [ ] 4b.4 CLI: 29 edits

## 4c. CRUD shape, the rest (api-04)

- [ ] 4c.1 Identity out of options for users, usergroups, userroles, trustedcertificates, tenantoptions, systemoptions, identity, remoteaccess configurations (19 methods)
- [ ] 4c.2 Options struct on every other core verb (tenants/*, applications/*, microservices/*, loginoptions/*, ui/*, notification2, features, retentionrules, smartresttemplates, databroker, datahub, dataprep, dtm); `applications/versions.Update` tags and `applicationplugins.Delete` plugins move into the options
- [ ] 4c.3 Offline tests for each moved identity (path built from positional parameters, tenant from options)
- [ ] 4c.4 CLI: 69 edits

## 5. Close

- [ ] 5.1 `shapeExceptions` and the go/ast exception table hold only permanent entries, each with a reason
- [ ] 5.2 docs/API_DESIGN.md states R1 to R9 as the rule; README, docs/V2.md, docs/DEVICE_RESOLVER_PATTERN.md, docs/IMPLEMENTATION_PATTERNS.md, docs/DEFERRED_EXECUTION.md and examples use the new shapes
- [ ] 5.3 CHANGELOG: one "Service shape" section that links the per-PR migration tables
- [ ] 5.4 Regenerate `inventory/report.md`: every row is done or listed as a permanent exception; archive this change
