## Context

- Checked on origin/v2 at b58cc85 (round 1 merged: #251 client construction, #252 deprecated surface, #253 internals). go-c8y-cli counts are from origin/v3 at 416c911f1, which pins go-c8y b58cc85.
- Every service in `pkg/c8y/api` is hand-written. `tools/c8ygen` generates only `pkg/c8y/api/spec` (paths, untyped enum aliases), `model/zz_generated_fragments.go`, `jsonmodels/zz_generated_*` and `zz_generated_options.go` in nine packages. So the rule is applied by hand, except for fields of generated option structs, which change in `docs/c8y-oas.overlay.yml` or the c8ygen type map.
- go-c8y-cli v3 calls the SDK from hand-written commands only. `internal/codegen` emits `r.RequestCall` (raw requests) and no service calls, so no CLI template changes; every CLI edit is a hand edit, counted below.
- `inventory/report.md` is the exact list. It is generated, not edited: `shapes.go` (go/ast, SDK) writes `changes.tsv` and `report.md`; `callsites.go` (go/types via golang.org/x/tools/go/packages, run in the CLI) writes `cli-uses.tsv`. "CLI uses" counts every use of a changed identifier in non-test CLI files; "CLI edits" counts the uses which stop compiling. One CLI line can be counted twice (for example `agents.AgentRef(x)` in a `Get` call is an api-07 and an api-04 edit), so the totals are upper bounds.

| Item | Changes | CLI uses | CLI edits |
|---|---:|---:|---:|
| api-04 CRUD shape | 177 | 153 | 146 |
| api-06 ResolveID and ambiguity | 41 | 114 | 13 |
| api-07 references are strings | 107 | 113 | 88 |
| api-08 iterator aliases | 106 | 57 | 2 |
| api-10 option fields | 43 | 33 | 23 |
| api-11 one configuration service, model, enums | 64 | 44 | 44 |
| api-15 method names | 39 | 4 | 4 |
| api-18 context helpers | 14 | 8 | 8 |
| api-20 sub-services and constructors | 85 | 31 | 25 |
| api-21 request methods outside the core verbs (round 3) | 142 | 77 | 77 |
| All (each identifier once) | 785 | 617 | 413 |

## Goals / Non-Goals

**Goals:**
- One rule a user can learn once: `Verb(ctx, <identity string>..., opt VerbOptions) op.Result[T]`.
- The same concept has the same name and type everywhere (references, tenant, cascade, status, iterators, getters).
- A test that fails when new code breaks the rule.
- go-c8y-cli v3 builds after every PR pair and its output does not change.

**Non-Goals:**
- `Count` for events, measurements and operations (additive, after v2.0.0; see Decisions).
- Behaviour changes. Every rename keeps the request (method, path, query, headers, body) byte for byte; the only additions are new getters, `core.AmbiguousError` and name resolution of `ManagedObjectID` (opt-in through a resolver form).
- Generic bulk methods (`CreateBulk([]T)`, V2_STABILIZATION_REVIEW item 7).

## Decisions

Decided by the user and the maintainers on 2026-11-30 (these were the open questions of the review):

1. **References are plain strings (R2), accepted.** The typed `Ref` types are deleted.
2. **The body goes in the options struct (R1), accepted:** `Create(ctx, CreateOptions{Body: ...})`, no `...Raw` methods, with typed `Name`, `Type` and `Fragments` fields on the managed-object family.
3. **The request methods outside the core verbs get the same general shape in a round 3 before v2.0.0 (PR 6).** `Assign`, `Unassign`, `Enable`, `Deploy`, `ListBy*`, `UpdateBulk`, ... become `(ctx, <identity string>..., opt <Method>Options)`. They are not frozen; in the drift test their exception reason is `round 3`, not permanent.
4. **`Count` for events, measurements and operations comes after v2.0.0** (additive; no PR of this change adds it).
5. **The software and firmware annotation variadics become `opt.Annotations`**, as designed in R7.

### R1 Shape of Get, Create, Update, Delete (api-04)

```go
Get(ctx context.Context, <identity string>..., opt GetOptions) op.Result[T]
Create(ctx context.Context, <parent string>..., opt CreateOptions) op.Result[T]
Update(ctx context.Context, <identity string>..., opt UpdateOptions) op.Result[T]
Delete(ctx context.Context, <identity string>..., opt DeleteOptions) op.Result[core.NoContent]
```

- **Identity is positional.** The parameters between `ctx` and `opt` name the resource in the URL path, outermost first: `tenantoptions.Get(ctx, category, key, opt)`, `accessmappings.Get(ctx, typeOrID, id, opt)`, `remoteaccess Configurations.Get(ctx, device, configurationID, opt)`, `identity.Get(ctx, externalType, externalID, opt)`. Identity is never an options field: `users.GetOptions{ID}`, `usergroups`, `trustedcertificates` (`Fingerprint`), `tenantoptions`/`systemoptions` (`Category`, `Key`), `identity.IdentityOptions`, `remoteaccess` (`ManagedObjectID`, `ConfigurationID`) and `userroles` move their identity out (19 methods, reason `identity-in-options` in the report). Singletons (`Users.Current`, `Applications.Current`, `Microservices.Current`, `Tenants.Current`, `TrustedCertificates.CertificateAuthority`) have no identity.
- **Tenant is scope, not identity.** It stays `opt.Tenant` and defaults to the client tenant or `api.WithTenant`.
- **Identity parameters are `string`** (R2). `userroles/inventory` already takes string ids after round 1.
- **Exactly one options struct, always last,** named `<Verb>Options`, declared in the service's package (an alias such as `type GetOptions = managedobjects.GetOptions` is allowed), passed by value, not variadic, zero value means defaults. An empty struct is fine: it lets a later v2.x add a field without breaking callers. 109 methods have no options struct today (reason `no-options`).
- **The body is `opt.Body any`.** It is sent as today (any JSON value, `json.RawMessage`, a jsonmodels value, a map). Typed fields of the same options struct (`Source`, `Type`, `Text`, `Severity`, `Fragments`, `File`, ...) are applied over `Body`: `Body` is the base document, typed non-zero fields set their keys, `Fragments` are deep-merged. When only `Body` is set the request body is exactly what `Create(ctx, body)` sends today. This already exists in `configuration.CreateOptions{Body, File}` and `remoteaccess UpdateOptions{Body}`.
- **No `...Raw` methods.** `CreateRaw`, `UpdateRaw`, `UpsertRaw`, `CreateTokenRaw`, `CreateCredentialsRaw` (13 methods) are deleted: `Create(ctx, CreateOptions{Body: body})` is the raw form, and references in the body (`source.id`, `groupId`) are still resolved.

Alternatives considered:
- *`Create(ctx, body any, opt CreateOptions)`* (body positional). Shorter for the 28 `Create` methods which take a body today, but it needs a second rule for the services whose body is typed fields (alarms, events, measurements, operations, firmware and software versions, binaries, registration), or a type switch on `body`, and keeps `...Raw`. Rejected: two shapes again.
- *Variadic `opts ...GetOptions`* (what docs/API_DESIGN.md:508 shows). Rejected: it allows several structs and hides that options exist; the audit found it nowhere in code.
- *Keep the per-service shapes and only document them.* Rejected: the point of the change.

Cost: callers of the 28 `Create(ctx, [parent,] body)` methods write `Create(ctx, managedobjects.CreateOptions{Body: body})`. To make the common case short, the managed-object family (managedobjects, devices, agents, devicegroups, deviceprofiles, smartgroups) gets the typed fields `Name`, `Type` and `Fragments` in `CreateOptions`/`UpdateOptions`, like alarms already has.

### R2 References are strings (api-07)

A reference is a `string`: an id, or a resolver form (`name:`, `ext:<type>:<id>`, `query:`, or a prefix registered with `RegisterResolver`). Package functions build them and return `string`: `managedobjects.ByName`, `ByExternalID`, `ByQuery`, `ByID`; `agents.ByName`; `firmwareversions.ByVersion(version, firmwareID)`; `dtm.ByName` (was `dtm.AssetByName`). The typed refs and the `Ref struct{}` + `NewRef()` stubs are deleted; option fields typed `managedobjects.DeviceRef` (`Source`, `DeviceID`, `AgentID`, 21 fields) become `string`.

Why not typed refs, as the audit proposed: every typed-ref use in go-c8y-cli (41 of 41) is a conversion of a string variable, `agents.AgentRef(c8ystream.NameOrID(...))`, and two go back the other way, `string(devicegroups.ByName(v))`. An SDK user who has `mo.ID()` would write `managedobjects.DeviceRef(mo.ID())` for every call. The type adds no check (any string converts) and splits one concept into nine types, two of them named `GroupRef`. The godoc of each identity parameter and `By*` function documents the accepted forms instead.

Alternative: one shared `type Ref string` in `core`. Rejected for the same conversion cost.

### R3 One resolver signature and one ambiguity error (api-06)

```go
ResolveID(ctx context.Context, <parent string>..., ref string, meta map[string]any) (string, error)
```

- Parameter named `ref`, unnamed results (25 methods use named results `_ string, resolveErr error`, which godoc shows).
- `usergroups` and `trustedcertificates` drop the `tenant` parameter and read the tenant from the context (`api.WithTenant`, else the client tenant), and gain `meta`. `remoteaccess` keeps the device as parent and gains `meta`. `managedobjects.DeviceResolver.ResolveID` takes `string`. The six repository `Resolver` types and `Service.Resolver` fields are unexported (no CLI use).
- `source.Resolver` (the plug-in interface `ResolveID(ctx) (ResolveResult, error)`) keeps its shape; it is the extension point, not a service method.
- New `core.ErrAmbiguous` and `*core.AmbiguousError{Resource, Reference string; Matches []string}` with `Is(ErrAmbiguous)`, returned by `internal/refresolve.Select` (today an untyped `fmt.Errorf`) and by dtm (today `ErrAmbiguousAssetRef`, deleted, no CLI use). `Error()` returns the current text (`ambiguous <kind> "<ref>": <n> matches (<ids>)`, and the dtm text) so the CLI output is unchanged. `api` re-exports `IsAmbiguous(err)` next to `IsLookupError`; API_DESIGN.md "Checking errors" documents it. The error is wrapped in the existing `core.LookupError`.
- CLI edits: 13 (6 usergroups, 4 trustedcertificates, 2 remoteaccess, 1 shared), the other 101 uses keep compiling.

### R4 Iterators (api-08)

`ListAll` and every `ListAll<Noun>` return `*pagination.Iterator[T]`. The 51 aliases are deleted (they are `=` aliases, so no value changes type). `pagination/doc.go` lists the iterator methods once. CLI edits: 2 (`versions.VersionIterator`).

### R5 Option fields (api-10)

- Tenant: `Tenant string` everywhere (27 `TenantID` fields renamed: trustedcertificates 12, userroles 6, usergroups 3, applications 2, and one each in loginoptions (generated), microservices, devicestatistics and devicepermissions). Same query or path value.
- Device filters: `Source`, `DeviceID`, `AgentID` keep the REST parameter names and become `string` (R2). `ManagedObjectID` (7 fields in remoteaccess) keeps its type and is resolved like `Source`, so `name:` works.
- Cascade: fields are named after the query parameter and typed so that nil means the current default: `Cascade bool` (`cascade`, default false) and `ForceCascade *bool` (`forceCascade`). The five repository `ForceCascade bool` become `*bool`; `softwareitems.DeleteOptions.SkipCascade` (sends `forceCascade=!SkipCascade`) becomes `ForceCascade *bool` with nil meaning `true`, so the request is unchanged; `dtm.DeleteOptions.Cascade` keeps its bit set (`CascadeSubAssets`, `CascadeDevices`: the DTM delete removes several kinds of children) and is documented.
- Status: `bulkoperations.ListOperationsOptions.Status` becomes `types.OperationStatus`; `certificateauthority.CreateOptions.Status` becomes `types.TrustedCertificateStatus`; `devices/registration` status becomes `types.DeviceRequestStatus`.
- Kept on purpose and documented: `alarms.ListOptions.Type []string` versus `Type string` in events and measurements (only the alarm API accepts a list).

### R6 One home per concept (api-11)

- Package `api/configuration` (`Client.Configuration`, 23 identifiers) is deleted. `Client.Repository.Configuration` keeps its name and gains `UpdateOptions{Body, File}` (the file upload of the deleted `Update`), and the lookup by name of the deleted package. Before the CLI switches, a request-equality test compares both services for the 8 CLI call sites (list, get, create, update with file, delete, send).
- `api/model` keeps fragments, enums, `ServiceUser`, `InventoryQuery` and the 5 request types which are used (`Application`, `Feature`, `ManagedObject`, `Microservice`, `Operation`), and loses the 31 struct copies of jsonmodels types with no use outside the package and no use in the CLI.
- Typed enums live in `types`; `spec` keeps its generated untyped aliases and constants. `model.AlarmSeverity`, `AlarmStatus`, `ApplicationType`, `RetentionRuleDataType`, `TrustedCertificateStatus` move to `types` (16 CLI edits, all `model.AlarmSeverity`/`model.AlarmStatus`). The generated `alarms.ListOptions.Status` follows through the c8ygen type map.

### R7 Method names (api-15)

- Raw bytes: `Download` or `Download<Noun>` (`binaries.Get` -> `Download`, `eventbinaries.Get` -> `Download`, `certificaterevocationlist.List` -> `Download`; `applications.DownloadBinary` and `dataprep Download` already follow). `Get` keeps meaning "the JSON resource". `measurements.Export` and `dataprep.Export` stay: they convert the format.
- `All` appears only as the `ListAll` prefix: `users.ListGroupsWithUserAll` -> `ListAllGroupsWithUser`, `usagestatistics.ListSummaryAllTenants` -> `ListTenantSummaries` (it is not an iterator). Every `ListAll<Noun>` has a `List<Noun>` with the same options.
- Get-or-create and upsert:

  ```go
  GetOrCreate(ctx context.Context, <parent string>..., ref string, opt CreateOptions) op.Result[T]
  Upsert(ctx context.Context, <parent string>..., ref string, opt CreateOptions) op.Result[T]
  ```

  `ref` is the lookup (R2 forms, e.g. `managedobjects.ByName("dev01")`, `firmwareversions.ByVersion("1.0", fw)`), `opt` is what `Create` would send; `Upsert` updates the match with the same body. This replaces the 33 `GetOrCreate*`/`Upsert*` methods (`GetOrCreateByName`, `ByFragment`, `ByExternalID`, `With`, `Version`, `Patch`, `UpsertByName`, `ByVersion`, `ByVersionAndDependency`, `With`, and the annotation variadics). `devices` keeps its own two methods (they add the device fragment) and drops the four copies. CLI uses: 0. `alarms.Upsert(ctx, opt)` has no `ref`: the platform endpoint matches an active alarm by the type and source of the body, so the SDK has nothing to look up (step 4b).
- `alarms.Subscribe(ctx, id, chan)` is deleted (0 CLI uses); `SubscribeStream` is the realtime method of alarms, events, measurements and operations.
- `Count(ctx, [parent,] opt)` for events, measurements and operations is additive and comes after v2.0.0 (decision 4); no PR of this change adds it.

### R8 Context helpers (api-18)

- A boolean switch is `WithX(ctx, enabled bool)` and has `IsX(ctx) bool`: `WithNoAuth`, `WithConflictAsError`, `WithNotFoundAsError`, `WithApprovalScope` gain `enabled`; new `IsNoAuth`, `IsConflictAsError`, `IsNotFoundAsError`, `IsApprovalScope`, `IsNoAccept`; `ShouldRedactHeaders` -> `IsRedactHeaders`.
- A value a wrapper needs to read back has `XFromContext(ctx) (T, bool)`, like `TenantFromContext`: `ProcessingMode` -> `ProcessingModeFromContext`, `ExtraHeaders` -> `ExtraHeadersFromContext`, `ExtraQueryParams` -> `ExtraQueryParamsFromContext`. Hooks, handlers and progress callbacks have no public getter.
- The four `WithProcessingModeX(ctx)` shortcuts stay and are documented as shortcuts of `WithProcessingMode`.
- CLI edits: 8.

### R9 Sub-services and constructors (api-20)

- A nested service is an exported named field of pointer type: `microservices.Service.BootstrapUser` and `Loggers` become pointers (method calls keep compiling). `repository/firmware.Service` and `repository/software.Service` stop embedding and get `Items *firmwareitems.Service` / `Items *softwareitems.Service` next to `Versions` and `Patches`; `client.Repository.Firmware.Get(...)` becomes `client.Repository.Firmware.Items.Get(...)` (25 CLI edits).
- No exported field exposes a helper: the `DeviceResolver` fields of alarms, events, measurements, notification2 and operations are unexported (0 CLI uses).
- The 76 exported `NewService(*httpcore.Service, ...)` are unexported (`newService`); `httpcore` is internal, so no outside code can call them. `api.NewClient` is the entry point. Tests inside each package keep using `newService`. The `api` package and the parent services (for example `repository`, `tenants`) still build the services of other packages, which Go cannot do with an unexported function, so each service package registers its constructor with `pkg/c8y/internal/servicefactory` in an `init` function and the callers use `servicefactory.New[*pkg.Service](common)` (`New1` when the service takes another service, such as the managed objects service).

### Drift test (service_shape)

Two tests in package `api`, both offline and without a server:

1. `service_shape_test.go`, by reflection. It builds a client (`newShapeClient` exists), walks `Client` and every exported pointer-to-struct field below it, and collects each service type once (about 85). For every exported method it checks:
   - Core verbs `Get`, `Create`, `Update`, `Delete`, `List`, `ListAll`, `Count`, `GetOrCreate`, `Upsert`, `Download` and their `<Verb><Noun>` forms: `In(1)` is `context.Context`; the parameters between it and the last are `string` (`Kind() == reflect.String && PkgPath() == ""`); the last is a struct whose name ends in `Options`, not a pointer and not variadic; the only result is `op.Result[...]`, or `*pagination.Iterator[...]` for `ListAll*`.
   - `ResolveID`: `(context.Context, string..., map[string]any) (string, error)`.
   - Method names: no `Raw` suffix; a result of `op.Result[core.BinaryResponse]` only on `Download*` and `Export`; `All` only as the `ListAll` prefix; `GetOrCreate*`/`Upsert*` only as the two exact names.
   - Fields: every exported field of a service struct is a pointer to a struct with methods (a sub-service); no anonymous (embedded) exported fields; no exported field of type `*managedobjects.DeviceResolver` or `*Resolver`.

   A table `shapeExceptions map[string]string` (key `pkg.Type.Method` -> reason) lists what may differ. It starts with the inventory's violations, each with the reason `round 2: PR <n>`, and every PR of this change deletes its entries; the test also fails on an entry which no longer matches anything, so the table cannot grow stale. When the change is done only permanent entries remain (e.g. `SubscribeStream`, `CreateBulk`, realtime `Client` methods), each with a reason. The reason `round 3` is not permanent.

2. `api_surface_rules_test.go`, by go/ast over `pkg/c8y/api/...` (non-test files; reflection cannot see aliases, unexported constructors or field names of unused types):
   - no `type X = pagination.Iterator[...]`;
   - no exported type whose name ends in `Ref` and no exported func `NewRef`;
   - no exported func `NewService` or `New...Service` whose parameters mention `httpcore`;
   - in exported structs named `*Options`: no field `TenantID`; a field `ForceCascade` is `*bool`; no field `SkipCascade`;
   - in `context_options.go`: every `WithX(ctx, bool)` has `IsX`; no exported `Should*`;
   - no package `api/configuration`.

   It has the same exception table and stale-entry check.

The request methods outside the core verbs (142 in `inventory/report.md`, item api-21) are checked by the same reflection test against the general shape `(ctx, <identity string>..., opt <Method>Options)`: every method which returns `op.Result[T]` or `*pagination.Iterator[T]` has `ctx`, `string` identity parameters and a last options struct, except `ResolveID` and `Subscribe*`. Until PR 6 lands they are listed in `shapeExceptions` with the reason `round 3` (a temporary reason, like `round 2: PR <n>`); PR 6 deletes those entries. A new method outside the core verbs must follow the general shape or add an entry, which a reviewer sees.

### Order of PRs and estimate

Every step is an SDK PR into `v2` plus a CLI PR into `v3` pinned to the SDK PR head. Merge the SDK PR, re-pin the CLI PR to the merge commit, run the CLI offline suites (`task test-go-offline`, `test-cli-offline`, `-realtime`, `-manual`, `-extensions`), merge. Both repos build at every merge. Each SDK PR adds its CHANGELOG migration table (old -> new) and updates the docs it touches; check-doc-examples.sh and check-api-surface.sh run in each. Estimates are working days for one agent, including the CLI suites (about 1.5 hours per full run on this machine).

| # | PR | Items | SDK identifiers | CLI edits | Estimate |
|---|---|---|---:|---:|---:|
| 0 | Drift tests with the full exception table; API_DESIGN.md rules R1 to R9 as "target, being applied" | test only | 0 | 0 | 0.5 d |
| 1 | Names and aliases: iterator aliases, context helpers, `Download`, `ListAllGroupsWithUser`, `ListTenantSummaries`, `alarms.Subscribe`, sub-service pointers, unexport `NewService` and `DeviceResolver` fields | api-08, api-18, api-15 (renames), api-20 (no embedding) | about 210 | about 14 | 1 d |
| 2 | References and resolvers: string refs, `By*` functions, `ResolveID`, `core.AmbiguousError`, repository `Items` field | api-07, api-06, api-20 (embedding) | about 150 | about 125 | 1.5 d |
| 3 | Option fields, one configuration service, model and enums | api-10, api-11 | about 105 | about 65 | 1.5 d |
| 4a | CRUD shape, inventory family: managedobjects, devices, agents, devicegroups, deviceprofiles, smartgroups, child services, repository/*, `GetOrCreate`/`Upsert` | api-04, api-15 | 69 methods | 42 | 1.5 d |
| 4b | CRUD shape, time series and files: alarms, events, measurements, operations, binaries, eventbinaries, bulkoperations, auditrecords | api-04 | 30 methods | 29 | 1 d |
| 4c | CRUD shape, the rest: tenants/*, users/*, usergroups, userroles/*, trustedcertificates/*, identity, loginoptions/*, applications/*, microservices/*, ui/*, remoteaccess, notification2, features, retentionrules, smartresttemplates, databroker, datahub, dataprep, dtm | api-04 | 111 methods | 75 | 2 d |
| 6 | Round 3, remaining request methods: general shape for the api-21 methods, in the families of 4a to 4c | api-21 | 142 methods | 77 | 2.5 d |
| 5 | Close: exception table holds only permanent entries; API_DESIGN.md says "rule" not "target"; README and examples; CHANGELOG grouped | docs | 0 | 0 | 0.5 d |

Total about 12 agent days (PR 6 is about 2.5). 1 to 3 can run one after the other quickly because their CLI edits are mechanical; 4a to 4c touch different packages and can be prepared in parallel, but must merge one by one (CHANGELOG, `service_shape_test.go` exceptions and the CLI go.mod pin conflict otherwise). Steps 2 and 4a both touch the repository packages, so 4a starts after 2 is merged.

PR 6 (round 3) follows the same pairing (SDK PR into `v2`, CLI PR into `v3`). It applies the rule to the request methods which are not core verbs, with the same options pattern: the identity moves out of options (21 methods, reason `identity-in-options`) or stays positional, the 80 methods without options (counted when the inventory was first generated) get `<Method>Options` (empty struct allowed), 25 options types are renamed to `<Method>Options` (`options-name`, e.g. `Upload(ctx, id, UploadFileOptions)` -> `UploadOptions`), 14 options-not-last and 21 `body-param` cases move the body into `opt.Body`, and 12 typed-ref cases are already removed by PR 2. By package (methods): dtm 14, applications 8, inventory/managedobjects 7 (`ListSupportedMeasurements`, ...), users/devicepermissions 7, features/tenantoverrides 7, users 6, trustedcertificates 6, microservices 6, applications/versions 5, users/currentuser/totp 4, devices 4, and 1 to 3 in 34 more packages. The CLI edit count (77) is from `inventory/callsites.go` run over origin/v3 at 416c911f1 (the existing `cli-uses.tsv` already holds the uses of every SDK identifier; no new run was needed) and is an upper bound; the 142 are also counted under api-07, api-06 and api-08 where one identifier has several reasons, so the total of all items is 785 identifiers and 617 uses (413 edits). PR 6 starts after PR 4c is merged because both touch the same packages, and it must merge before v2.0.0 is tagged.

Why this order: the cheap, nearly compile-compatible changes first, then the type changes which 4 builds on (1 breaks about 14 CLI lines; 2 removes the typed refs which 4 would otherwise have to carry into the new signatures; 3 removes the configuration package so 4 does not convert it), and the big signature change last, split by package family so each CLI PR stays reviewable.

## Risks / Trade-offs

- [Typed fields merged over `opt.Body` could change a request body] -> Requirement: with only `Body` set, the body is byte-identical to today's `Create(ctx, body)`; offline tests compare the dry-run body of each changed `Create`/`Update` before and after, and the CLI suites check every command.
- [`Client.Repository.Configuration` may send different requests than `Client.Configuration` for the same CLI command] -> PR 3 adds the missing behaviour first and a test that compares the dry-run requests of both services for the 8 CLI call sites; the CLI switches in the same PR pair.
- [Removing `ForceCascade bool`/`SkipCascade` could flip a default] -> nil keeps each package's current default (`forceCascade=true` for software items); one test per package checks the query of a zero `DeleteOptions`.
- [Moving the tenant out of `ResolveID` parameters changes lookups of another tenant] -> the CLI passes the tenant through `api.WithTenant` at the 11 call sites; a test resolves a user group in tenant t2 through the context.
- [The ambiguity error text is part of the CLI output] -> `AmbiguousError.Error()` returns the current strings; a test pins them.
- [Large PRs conflict with other lanes] -> one family per PR, merged one by one; the exception table makes each PR's scope visible.
- [A bigger `Create` call for the most common case] -> the managed-object family gains `Name`, `Type`, `Fragments` in `CreateOptions`; docs show the typed form first.
- [Request methods outside the core verbs keep mixed shapes at v2.0.0] -> PR 6 (round 3) applies the general shape before v2.0.0; until then the entries are marked `round 3` in the exception table, so v2.0.0 cannot be tagged with them.

## Open Questions

None. The four questions of the review are decided (see Decisions). Remaining detail for PR 6: whether a method which today takes a few scalar arguments (for example `Assign(ctx, deviceID, assetID)`) keeps them positional, which it does when they name resources in the path, or moves them into `opt` when they are body fields; the rule of R1 decides (path identity is positional, body fields go in options).

## Decisions at close (2026-12-04)

- `alarms.Upsert(ctx, opt)` keeps no reference string: the platform matches the alarm by source and type in the body, so there is nothing to look up. It is a permanent entry of `shapeExceptions`, as are the `GetOrCreate` and `Upsert` of the digital twin definitions (found by the identifier and contexts in `opt.Body`) and `smartresttemplates.Upsert` (found by its external id, `opt.Name`). The shape test now checks that `GetOrCreate` and `Upsert` take a `ref`, so these entries are needed; a package of a single resource has none.
- `dtm.DefinitionService` keeps `GetDefinitionOptions`, `UpdateDefinitionOptions` and `DeleteDefinitionOptions` (permanent): the asset services of the same package declare `GetOptions`, `UpdateOptions` and `DeleteOptions` with other fields, so the plain names are taken.
- The rules, not the exceptions, change for three methods. A method whose name ends in `Stream` may return `*pagination.Iterator[T]` (`CreateBulkStream`, `UpdateBulkStream`), and must return one unless it is a `Subscribe*`; no other non-`ListAll` method may. `All` may be in the name of a method which is not a list (not named `List...`, no iterator result) when it is the name of a platform operation (`Users.LogoutAllUsers`); the lists keep the `ListAll` prefix. Neither rule is a name allowlist.
- The inventory report has a `Status` column read from `shapeExceptions`, and its generator fails while a row is open.
