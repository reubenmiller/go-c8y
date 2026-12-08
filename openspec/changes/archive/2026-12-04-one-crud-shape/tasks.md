Each numbered group is one SDK PR into `v2` and one go-c8y-cli PR into `v3` pinned to the SDK PR head (see design.md, "Order of PRs"). In every group: regenerate `inventory/report.md` first and work from its rows; add the CHANGELOG migration table (old -> new); update godoc and the docs the group touches; delete the group's entries from the exception tables; run `go vet ./...`, `GOOS=windows go vet ./...`, `go test ./...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`, check-api-surface.sh and check-doc-examples.sh in the SDK, and in the CLI `go build ./...`, `GOOS=windows go vet ./...` and the offline suites (`test-go-offline`, `test-cli-offline`, `-realtime`, `-manual`, `-extensions`) with no expectation changes.

## 0. Drift tests and the rule

- [x] 0.1 Add `pkg/c8y/api/service_shape_test.go` `TestServiceShape` (reflection over every service reachable from `Client`) as described in design.md, with `shapeExceptions` holding every current violation (reason `round 2: PR <n>`) and the 142 request methods outside the core verbs (reason `round 3`, temporary)
- [x] 0.2 Add `pkg/c8y/api/api_surface_rules_test.go` `TestAPISurfaceRules` (go/ast) with its exception table
- [x] 0.3 Both tests fail on an exception entry which matches nothing (unit test with a fake entry)
- [x] 0.4 docs/API_DESIGN.md: replace "Method Patterns", "Naming conventions" and "Options Pattern" with rules R1 to R9, marked "target, being applied in round 2"

## 1. Names and aliases (api-08, api-18, api-15 renames, api-20 without embedding)

- [x] 1.1 Delete the 51 iterator aliases; `ListAll*` return `*pagination.Iterator[T]`; list the iterator methods once in `pagination/doc.go`
- [x] 1.2 `WithNoAuth`, `WithConflictAsError`, `WithNotFoundAsError`, `WithApprovalScope` take `enabled bool`; add `IsNoAuth`, `IsConflictAsError`, `IsNotFoundAsError`, `IsApprovalScope`, `IsNoAccept`; rename `ShouldRedactHeaders` -> `IsRedactHeaders`, `ProcessingMode` -> `ProcessingModeFromContext`, `ExtraHeaders` -> `ExtraHeadersFromContext`, `ExtraQueryParams` -> `ExtraQueryParamsFromContext`; tests for each setter/getter pair
- [x] 1.3 Rename `binaries.Get` and `eventbinaries.Get` -> `Download`, `certificaterevocationlist.List` -> `Download`, `users.ListGroupsWithUserAll` -> `ListAllGroupsWithUser`, `usagestatistics.ListSummaryAllTenants` -> `ListTenantSummaries`; delete `alarms.Subscribe`
- [x] 1.4 `microservices.Service.BootstrapUser` and `Loggers` become pointers; unexport the `DeviceResolver` fields of alarms, events, measurements, notification2, operations; unexport the 76 `NewService` constructors (`newService`; each package registers it in `pkg/c8y/internal/servicefactory` from `init`, because the `api` package and parent services construct services of other packages)
- [x] 1.5 CLI: about 14 edits (VersionIterator, context helpers, Download, ListAllGroupsWithUser, ListTenantSummaries)

## 2. References and resolvers (api-07, api-06, api-20 embedding)

- [x] 2.1 Delete the typed refs and the `Ref` structs with `NewRef`; `By*` become package functions returning `string`; `dtm.AssetBy*` -> `dtm.By*`; option fields typed `managedobjects.DeviceRef` become `string`
- [x] 2.2 `ResolveID(ctx, [parent,] ref string, meta map[string]any) (string, error)` everywhere; `usergroups` and `trustedcertificates` read the tenant from the context; unexport the repository `Resolver` types and fields
- [x] 2.3 Add `core.ErrAmbiguous`, `*core.AmbiguousError`, `api.IsAmbiguous`; return them from `internal/refresolve` and dtm with the current texts; delete `dtm.ErrAmbiguousAssetRef`; document in API_DESIGN.md "Checking errors"; tests pin the texts
- [x] 2.4 `repository/firmware.Service` and `repository/software.Service` get `Items` instead of embedding
- [x] 2.5 CLI: 77 source files (drop the ref conversions, `NewRef()` calls, `Repository.Firmware/Software.Items`, `api.WithTenant` at the 11 usergroups and trustedcertificates resolver calls)

## 3. Option fields and one home per concept (api-10, api-11)

- [x] 3.1 `TenantID` -> `Tenant` in 27 fields (loginoptions through docs/c8y-oas.overlay.yml and regeneration)
- [x] 3.2 `ForceCascade *bool` in the repository delete options; replace `softwareitems.DeleteOptions.SkipCascade` (nil keeps `forceCascade=true`); tests for the zero-value query of each
- [x] 3.3 Typed status fields: `bulkoperations.ListOperationsOptions.Status`, `certificateauthority.CreateOptions.Status`, `registration.UpdateOptions.Status`
- [x] 3.4 `remoteaccess` `ManagedObjectID` fields resolve resolver forms like `Source`; offline test with `name:`
- [x] 3.5 Port `UpdateOptions{Body, File}` and the name lookup of `api/configuration` to `repository/configuration`; add a test comparing the dry-run requests of both services for the 8 CLI call sites; then delete `api/configuration` and `Client.Configuration`
- [x] 3.6 Delete the 31 unused `api/model` copies of jsonmodels types; move `AlarmSeverity`, `AlarmStatus`, `ApplicationType`, `RetentionRuleDataType`, `TrustedCertificateStatus` to `types` (c8ygen type map for the generated alarms filter)
- [x] 3.7 CLI: about 65 edits (configuration commands on `Repository.Configuration`, `Tenant:` fields, cascade, `types.AlarmSeverity`/`AlarmStatus`)

## 4a. CRUD shape, inventory family (api-04, api-15 GetOrCreate/Upsert)

- [x] 4a.1 managedobjects, devices, agents, devicegroups, deviceprofiles, smartgroups, childadditions, childassets, childdevices, repository/*: R1 signatures; `CreateOptions`/`UpdateOptions` with `Body` and the typed fields `Name`, `Type`, `Fragments`; delete the `Raw` methods
- [x] 4a.2 `GetOrCreate` and `Upsert(ctx, [parent,] ref, opt CreateOptions)`; delete the `GetOrCreateBy*`, `GetOrCreateWith`, `UpsertBy*`, `UpsertWith` variants and the four devices copies
- [x] 4a.3 Offline tests: raw body byte-identical to before, typed fields over `Body`, references in a raw body resolved, get-or-create sends one create
- [x] 4a.4 CLI: 30 files edited (go-c8y-cli#861)

## 4b. CRUD shape, time series and files (api-04)

- [x] 4b.1 alarms, events, measurements, operations, binaries, eventbinaries, bulkoperations, auditrecords: R1 signatures; `CreateOptions.Body` replaces `CreateRaw`; `alarms.Upsert(ctx, opt)` (the platform matches on type and source, so there is no `ref`)
- [x] 4b.2 Offline tests as 4a.3 for the typed time-series options
- [x] 4b.3 `Count` for events, measurements and operations is not part of this change (after v2.0.0, additive). Deferred on purpose: it follows after v2.0.0 as an additive change, which needs no change of an existing signature.
- [x] 4b.4 CLI: 32 files edited (go-c8y-cli#862)

## 4c. CRUD shape, the rest (api-04)

- [x] 4c.1 Identity out of options for users, usergroups, userroles, trustedcertificates, tenantoptions, systemoptions, identity, remoteaccess configurations (19 methods)
- [x] 4c.2 Options struct on every other core verb (tenants/*, applications/*, microservices/*, loginoptions/*, ui/*, notification2, features, retentionrules, smartresttemplates, databroker, datahub, dataprep, dtm); `applications/versions.Update` tags and `applicationplugins.Delete` plugins move into the options
- [x] 4c.3 Offline tests for each moved identity (path built from positional parameters, tenant from options)
- [x] 4c.4 CLI: 82 files edited (go-c8y-cli#863)

## 6. Round 3: remaining request methods (api-21)

- [x] 6.1 Regenerate `inventory/report.md` and work from the api-21 rows (142 methods); the CLI edit count is 77 (upper bound)
- [x] 6.2 Identity out of options for the 21 `identity-in-options` methods (for example `applications.DeployHosted`); identity stays positional `string` in path order
- [x] 6.3 Add `<Method>Options` to the 80 `no-options` methods (empty struct allowed) and rename the 25 `options-name` types (`UploadFileOptions` -> `UploadOptions`, ...); move the options parameter last in the 14 `options-not-last` methods
- [x] 6.4 Body parameters (21 `body-param`) move into `opt.Body`; typed fields are applied over it as in R1
- [x] 6.5 Delete the `round 3` entries of `shapeExceptions`; the test now covers every request method (only `ResolveID`, `Subscribe*` and the entries with a permanent reason stay out)
- [x] 6.6 Offline tests: one request-equality test per changed family (path, query, body before and after); CHANGELOG migration table (old -> new); docs and examples
- [x] 6.7 CLI: about 77 edits; the offline suites pass with no expectation changes
- [x] 6.8 Merge before v2.0.0 is tagged

## 5. Close

- [x] 5.1 `shapeExceptions` and the go/ast exception table hold only permanent entries, each with a reason; no entry has the reason `round 3` (PR 6 is merged first; at the close every entry is permanent: no `round 2` or `round 3` entry is left)
- [x] 5.2 docs/API_DESIGN.md states R1 to R9 as the rule; README, docs/V2.md, docs/DEVICE_RESOLVER_PATTERN.md, docs/maintainers/IMPLEMENTATION_PATTERNS.md, docs/DEFERRED_EXECUTION.md and examples use the new shapes
- [x] 5.3 CHANGELOG: one "Service shape" section that links the per-PR migration tables
- [x] 5.4 Regenerate `inventory/report.md`: every row is done or listed as a permanent exception; archive this change
