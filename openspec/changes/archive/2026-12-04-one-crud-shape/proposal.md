## Why

The services in `pkg/c8y/api` do the same things with different method shapes. On origin/v2 (b58cc85, after round 1) `Get`, `Create`, `Update` and `Delete` come in about 40 different signatures: the resource id is a positional `string`, a typed ref (`AgentRef`, `GroupRef`, ...), an `int64` or a field of the options struct; the body is a positional `any`, a field `Body` or a typed options struct with a separate `CreateRaw`; and an options struct is sometimes there and sometimes not. `ResolveID` has five shapes, references have three idioms (typed string refs, empty `Ref` structs with methods, `dtm.AssetBy*`), 51 iterator aliases repeat `pagination.Iterator[T]`, two services manage configuration dumps, option structs spell the tenant `Tenant` in 26 places and `TenantID` in 27, and the context helpers mix `WithX(ctx)` and `WithX(ctx, bool)`. A user has to look up every method, and nothing stops new services from adding more shapes.

Everything exported at v2.0.0 is frozen for the major version, so this is the last cheap moment. The user decided that these cleanups land in place before v2.0.0, without deprecated aliases or shims, and that go-c8y-cli v3 (the only known consumer) is updated in the same round with unchanged output.

Source: the SDK audit of round 1 (items api-04, api-06, api-07, api-08, api-10, api-11, api-15, api-18, api-20) and docs/maintainers/V2_STABILIZATION_REVIEW.md §5 (API consistency). Each item was checked again against origin/v2 at b58cc85; the findings are in design.md.

## What Changes

One rule for the shape of a service method, written down in docs/API_DESIGN.md and enforced by a test:

```go
func (s *Service) Verb(ctx context.Context, <identity string>..., opt VerbOptions) op.Result[T]
```

- **BREAKING** `Get`, `Create`, `Update`, `Delete`: the identity of the addressed resource is positional `string` parameters (parent first), never a field of the options struct; the last parameter is always one options struct `<Verb>Options` (value, not pointer, not variadic, zero value valid). A request body goes in `opt.Body any`, next to the typed fields of the same options. All `...Raw` methods (`CreateRaw`, `UpdateRaw`, `UpsertRaw`, `CreateTokenRaw`, `CreateCredentialsRaw`) are deleted. (api-04)
- **BREAKING** References are plain strings: an id or a resolver form (`name:`, `ext:`, `query:`, a registered prefix). The typed refs `AgentRef`, `ConfigurationRef`, `devicegroups.GroupRef`, `DeviceProfileRef`, `SmartGroupRef`, `usergroups.GroupRef`, `UserRef`, `managedobjects.DeviceRef`, `dtm.AssetRef` and the six empty `Ref` structs with `NewRef()` are deleted; `ByID`, `ByName`, `ByExternalID`, `ByQuery`, `ByVersion`, ... become package functions that return `string`. `dtm.AssetBy*` becomes `dtm.By*`. (api-07)
- **BREAKING** One resolver signature: `ResolveID(ctx, [parent string,] ref string, meta map[string]any) (string, error)` with unnamed results. The tenant scope comes from the context (`api.WithTenant`), not a parameter. The exported repository `Resolver` types and fields are unexported. A reference which matches more than one resource returns `*core.AmbiguousError` (matched by `core.ErrAmbiguous`), with the current message text; `dtm.ErrAmbiguousAssetRef` is deleted. (api-06)
- **BREAKING** The 51 iterator aliases (`ManagedObjectIterator`, `AlarmIterator`, ...) are deleted; every `ListAll` returns `*pagination.Iterator[T]`. (api-08)
- **BREAKING** Option fields: the tenant is `Tenant string` everywhere (`TenantID` is renamed); cascade flags are named after their query parameter and typed `ForceCascade *bool` (nil keeps the current default); `softwareitems.DeleteOptions.SkipCascade` is replaced; status filters use the typed enums. (api-10)
- **BREAKING** One configuration service: package `api/configuration` and `Client.Configuration` are deleted, `Client.Repository.Configuration` gains what was missing (update with body and file). The 31 unused `api/model` copies of `jsonmodels` types are deleted, and the enums `AlarmSeverity`, `AlarmStatus`, `ApplicationType`, `RetentionRuleDataType`, `TrustedCertificateStatus` move from `model` to `types`. (api-11)
- **BREAKING** Method names: a method which returns raw bytes is `Download...` (`binaries.Get`, `eventbinaries.Get`, `certificaterevocationlist.List`); `All` appears only as the `ListAll` prefix (`users.ListGroupsWithUserAll` -> `ListAllGroupsWithUser`, `usagestatistics.ListSummaryAllTenants` -> `ListTenantSummaries`); get-or-create and upsert are one shape `GetOrCreate(ctx, [parent,] ref string, opt CreateOptions)` / `Upsert(...)`, replacing the 33 `GetOrCreate*` and `Upsert*` methods in about 10 shapes (`GetOrCreateByName`, `GetOrCreateWith`, `UpsertByVersion`, `UpsertWith`, ...); `alarms.Subscribe` is deleted in favour of `SubscribeStream`. (api-15)
- **BREAKING** Context helpers: every boolean switch is `WithX(ctx, enabled bool)` with an `IsX(ctx) bool` getter (`WithNoAuth`, `WithConflictAsError`, `WithNotFoundAsError`, `WithApprovalScope` gain the bool; `ShouldRedactHeaders` becomes `IsRedactHeaders`); value getters are `XFromContext(ctx) (T, bool)` like the existing `TenantFromContext`. (api-18)
- **BREAKING** Sub-services: every nested service field is a named pointer field (`microservices.Service.BootstrapUser`, `Loggers` become pointers; `repository/firmware.Service` and `repository/software.Service` stop embedding the items service and get `Items`); the `DeviceResolver` fields of alarms, events, measurements, notification2 and operations and the 76 exported `NewService(*httpcore.Service, ...)` constructors are unexported. (api-20)
- **BREAKING** The request methods outside the core verbs (`Assign`, `Unassign`, `Enable`, `Deploy`, `ListBy*`, `UpdateBulk`, ... 142 methods, item api-21) get the same general shape `(ctx, <identity string>..., opt <Method>Options)` in a round 3 (PR 6) before v2.0.0. They are not frozen. (api-21)
- New test `pkg/c8y/api/service_shape_test.go` (reflection over every service reachable from `Client`) and `pkg/c8y/api/api_surface_rules_test.go` (go/ast over the source) which fail on any new method, type or field that breaks the rule.
- Inventory: `inventory/shapes.go` (go/ast, run in go-c8y) lists every identifier that changes; `inventory/callsites.go` (go/types, run in go-c8y-cli) counts its uses in the CLI; `inventory/report.md` joins both.

All of this, including round 3, must land before v2.0.0. Decisions of 2026-11-30: typed refs are deleted (strings), the body goes in the options struct, round 3 covers the remaining request methods, `Count` for events, measurements and operations comes after v2.0.0, and the software and firmware annotations become `opt.Annotations`. The CLI keeps its output, request shape, headers and exit codes.

## Capabilities

### New Capabilities
- `service-shape`: the signature rule of service methods (identity, options, body, results), references and resolvers, method names, iterator types, option field names, context helpers, sub-service fields, and the test that keeps new code to the rule.

### Modified Capabilities
<!-- none: request-context-options keeps its requirements; the getters added here extend it without changing an existing scenario -->

## Impact

- About 785 exported identifiers in `pkg/c8y/api/...` (see inventory/report.md): 177 methods for api-04, 41 for api-06, 107 for api-07, 106 for api-08, 43 fields for api-10, 64 for api-11, 39 for api-15, 14 for api-18, 85 for api-20, 142 methods for api-21.
- Not generated: every service is hand-written. Only `zz_generated_options.go` (option structs of alarms, auditrecords, binaries, events, loginoptions, measurements, notification2, operations, tenants) comes from `tools/c8ygen`, so the changes there (`loginoptions` `TenantID`, the `model.AlarmStatus` filter of alarms) are made in `docs/c8y-oas.overlay.yml` or the c8ygen type map and regenerated. The CLI's code generator (`internal/codegen`) emits `r.RequestCall` and no SDK service calls, so no CLI template changes.
- go-c8y-cli v3: 617 uses of changed identifiers, of which 413 stop compiling and are edited by hand (per item in design.md). Its offline suites are the behaviour guard.
- Docs: `docs/API_DESIGN.md` (method patterns, naming conventions, options pattern), `README.md`, `docs/V2.md`, `docs/DEVICE_RESOLVER_PATTERN.md`, `docs/maintainers/IMPLEMENTATION_PATTERNS.md`, `docs/DEFERRED_EXECUTION.md`, examples; CHANGELOG migration tables per PR.
