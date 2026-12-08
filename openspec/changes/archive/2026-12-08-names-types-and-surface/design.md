## Context

- Checked on go-c8y origin/v2 at 6d290d0f and go-c8y-cli origin/v3 at 046836d8b. The removal list was checked symbol by symbol against the SDK (non-test and test code), the example modules under examples/ and the CLI; the counts are in proposal.md.
- `TestServiceShape` (reflection) and `TestAPISurfaceRules` (go/ast) in pkg/c8y/api enforce R1 to R10; their exception tables hold only `permanent:` entries (`TestExceptionTablesArePermanent`). The rename rules of this change are added there, so the next method cannot reintroduce the old names.
- This change lands after result-semantics (round 7 order). It has two SDK PRs: 7c (renames, enums, field types; one CLI PR) and 7d (removals and the additive helpers; no CLI PR after the checks of task 7d.6).

## Goals / Non-Goals

**Goals:**
- One name per concept at v2.0.0: `Get` for one item, `List` for a page, `...Many` for a write on many items, `...Bulk` for the platform's bulk endpoints.
- Typed enums wherever `types` has the values, on the read side and on the filter side.
- No exported symbol that the SDK does not support for the whole major version.
- `fmt` and `slog` print a view as JSON; a measurement can be built without nested maps.

**Non-Goals:**
- Typed request models (`plugins.Plugin.Type` and `Availability` are body fields of a request type, used by the CLI as a body): unchanged.
- Generated accessors for every OAS model, `Measurement.Value(fragment, series)`, `ManagedObject.IsDevice`: after v2.0.0 (additive).
- `ListAll` twins for the `ListBy*` methods and the two dtm lists: after v2.0.0 (additive).
- The enums of `logintokens.CreateOptions.GrantType` and `datahub.ListLatestJobsOptions.JobType`: their OAS values were not checked in this round; listed as not taken.

## Decisions

### D1 A single lookup is a Get

`Versions.GetByVersion(ctx, applicationID, version string, opt GetByVersionOptions)` and `GetByTag(ctx, applicationID, tag string, opt GetByTagOptions)`. The requests are unchanged. No separate `Versions.Get` is added: `GetByVersion` is that lookup, and `GetByTag` the other selector. R7 gets one sentence: a method that returns one item is `Get` or `GetBy<Noun>`; `ListBy<Noun>` returns a page. `TestAPISurfaceRules` (go/ast) checks that the body of a method whose name starts with `List` and that is not `ListAll...` reads a collection (it calls `ExecuteCollection`), so `ListByVersion` would fail.

### D2 Collection verbs (Q3)

With answer (a):

| Before | After | What it is |
|---|---|---|
| `alarms.DeleteList`, `events.DeleteList`, `measurements.DeleteList`, `operations.DeleteList` | `DeleteMany` (`DeleteManyOptions`) | DELETE on the collection, by filter |
| `alarms.UpdateList` | `UpdateMany` (`UpdateManyOptions`) | PUT on the collection, by filter |
| `measurements.CreateList` | `CreateMany` (`CreateManyOptions`) | POST of several measurements in one body |
| `trustedcertificates.CreateMultiple` | `CreateMany` (`CreateManyOptions`) | POST of several certificates in one body |
| `managedobjects.CreateBulk`, `UpdateBulk`, the `...Stream` variants, `registration.CreateBulk`, `trustedcertificates.CreateBulk` | unchanged | the platform's bulk endpoints |
| `UnassignMany` of the child services | unchanged | already the rule |

R7 gets the rule: a write on many items in one request is `<Verb>Many`; `<Verb>Bulk` is only for an endpoint the platform calls bulk. `TestAPISurfaceRules` fails for an exported method whose name ends in `List` and is not `List`. With answer (b), only `CreateMultiple` becomes `CreateList` and R7 documents the `...List` writes; with (c), nothing changes.

The return type of `alarms.UpdateMany` stays `op.Result[jsonmodels.Alarm]`: whether PUT /alarm/alarms answers with a body was not checked in this round, and the CLI prints the response as it is.

### D3 Typed enums on the read and filter sides

- `jsonmodels.Application.Type() types.ApplicationType`, `BulkOperation.Status() types.BulkOperationStatus`, `BulkOperation.GeneralStatus() types.BulkOperationGeneralStatus`.
- New in `types`: `ApplicationAvailability` (`ApplicationAvailabilityMarket` "MARKET" and `ApplicationAvailabilityPrivate` "PRIVATE" from the OAS application schema, and `ApplicationAvailabilityShared` "SHARED", which the OAS does not list but the platform takes as a filter: ui/applicationplugins/api.go:46 and the CLI's pkg/completion/uiPlugin.go:16 send it; the private constant of applicationplugins is replaced by it) and `MeasurementAggregationFunction` (`min`, `max`, `avg`, `sum`, `count`, `stdDevPop`, `stdDevSamp`, from `queryParam_measurement_aggregationFunction`).
- Option fields: `applications.ListOptions.Type []types.ApplicationType` with the tag `url:"type,comma,omitempty"` (the platform takes a comma-separated list, applications/api.go:119, and the alarm filters already use this form) and `.Availability types.ApplicationAvailability`; the same two in `ui/plugins.ListOptions`; `applications.DeployHostedOptions.Availability` and `microservices.DeployOptions.Availability types.ApplicationAvailability`; `registration.RegisterOptions.AuthType types.BulkRegistrationAuthType` (the untyped `registration.AuthTypeBasic` and `AuthTypeCertificates` are removed: R6, one home per concept); `measurements.ListSeriesOptions.AggregationFunction []types.MeasurementAggregationFunction`. `plugins.ApplicationTypeHosted` (plugins/api.go:41) and the mutable `var`s `applications.TypeMicroservice` and `TypeHosted` (applications/api.go:38, :41; used by microservices and deploy_hosted.go) are removed in favor of `types.ApplicationTypeHosted` and `types.ApplicationTypeMicroservice` (R6). The CLI filter lines become `Type: []types.ApplicationType{types.ApplicationTypeHosted}`, and the body field `plugins.Plugin.Type`, which stays a `string`, takes `string(types.ApplicationTypeHosted)`. The CLI passes the `--type` text of the user as one element (`[]types.ApplicationType{types.ApplicationType(s)}` when `s` is not empty), so `EXTERNAL,HOSTED` is sent as before: the comma join of one element is the element, and both forms encode the comma as `%2C`.
- The url and json encoding of a string type is its value, so every request is byte-identical. A golden dry-run test of each changed option pins it.
- `TestAPISurfaceRules` gets a rule: a method named `Status`, `Severity`, `Type` or `GeneralStatus` of a `jsonmodels` type returns a named type of package `types` (exception table with reasons, for example a `Type()` that is a free-form platform type such as `ManagedObject.Type()`). The option fields are pinned by a list in the test, not by an OAS scan: the scan is in `c8ygen lint` after v2.0.0 (query parameter check).

### D4 Durations and dates

- `notification2.CreateTokenOptions.ExpiresIn time.Duration` with `json:"-"`; the SDK writes `expiresInMinutes` as `ceil(ExpiresIn / time.Minute)` when `ExpiresIn > 0`, raised to the minimum of 1 minute that `MinTokenMinutes` set; 0 leaves it out, as today. `MinTokenMinutes` becomes the unexported constant `minTokenLifetime = time.Minute`. The CLI keeps its `--expiresInMinutes` flag and sets `ExpiresIn: time.Duration(n) * time.Minute`, so the body is the same.
- `devicestatistics.ListMonthlyOptions.Date time.Time` (`ListDailyOptions` keeps being the same type). The SDK formats it with `Date.Format("2006-01-02")` in the location of the value, with no conversion to UTC, which is what the CLI does today (`in.TimeValue("date").Format("2006-01-02")`). A zero `Date` leaves the `{date}` path parameter empty, so it fails before the request with `core.ErrEmptyID` (result-semantics D1, which lands first). Today an empty string is sent as `.../monthly/`. The CLI sends `0001-01-01` today when `--date` does not parse (`in.TimeValue` returns the zero time); task 7c.13 checks that case against v2.59.0.

### D5 Shape residue

- `restrictedroles.ListOptions` replaces `Options` (R1: `<Verb>Options`).
- `configurations.Detect(ctx context.Context, device string, opt DetectOptions) (jsonmodels.RemoteAccessConfiguration, error)`: the device moves out of `DetectOptions.ManagedObjectID` (R5), resolved as before. The return shape is unchanged: it is a helper that may send several requests, and `TestServiceShape` checks the general shape only for methods with one `op.Result` or iterator result (service_shape_test.go:365), so `Detect` needs no exception entry. Because the shape test does not see it, the positional device is pinned by its own test (remoteaccess_resolve_test.go:59 is updated).
- The parameter `opts` of the 54 `ListAll` methods, `identity.Search`, `versions.Create`, `enrollment.WriteBanner` and `enrollment.PollEnroll` is renamed `opt`; `TestAPISurfaceRules` checks that an options struct parameter of an exported service method is named `opt`. Variadic functional options (`opts ...password.PasswordOption`) are not an options struct and keep their name.

### D6 Removals

| Symbol | Uses found | Action |
|---|---|---|
| `model.SimpleMeasurementOptions`, `MeasurementRepresentation`, `ValueFragmentType`, `ValueFragmentSeries`, `ErrInvalidMeasurementValueType` | 0 (SDK, examples, CLI) | delete |
| `api.DecodeJSONBytes`, `DecodeJSONFile`, `DecodeJSONReader` | only each other | delete |
| `api.NewBasicAuthString` | tests | unexported test helper |
| `api.KeyringName` | client.go:691, :1038 | unexported |
| `api.HeaderAuthorization` (a `var`) | 1 test | unexported constant |
| `api.StatsMap`, `NewStatsMap`, `CountRequests`, `CountByMethodAndPath` | tests, examples/pipeline | delete; the example defines its own counting `api.Middleware`; the tests use a local helper |
| `notification2.ActionType`, `ActionTypeCreate`, `ActionTypeUpdate`, `ActionTypeDelete` (`var`s) | 0 (one surface exception entry) | delete with the exception entry |

Kept, with a doc sentence: `Client.SetDebug`, `SetDebugWithAuth`, `SetBaseURL` (examples and tests use them; `ClientOptions` is the way to configure a new client), `DefaultBrowserOpen`, `ErrHasStatus` (2 CLI uses), `WithDeferredExecution`, `DialWebsocket` (dropped from removal in the synthesis already). The CHANGELOG lists each removal with its replacement.

Docs: `RequestOptions.Body` says what is true (a value that marshals to JSON, a `string`, `[]byte` or an `io.Reader`; checked against `client_request.go` before writing); `core.NewError` drops the resty sentence (the `*resty.Response` case stays as an internal detail until httpcore stops calling it with one); the pkg/c8y cache doc shows `ClientOptions.Transport` with `NewCachedTransport` and no undefined `NewLoggingTransport`.

### D7 A measurement value builder

```go
// MeasurementFragment is a measurement fragment with one or more series. It is a Fragment.
type MeasurementFragment struct { /* key and ordered series, unexported */ }

func MeasurementValue(fragment, series string, value float64, unit string) MeasurementFragment
func Series(fragment string) MeasurementFragment
func (m MeasurementFragment) Value(series string, value float64, unit string) MeasurementFragment
func (m MeasurementFragment) FragmentKey() string
func (m MeasurementFragment) MarshalJSON() ([]byte, error)
```

`Value` returns a copy, so a builder can be reused. It marshals to `{"<series>":{"value":v,"unit":"u"}}` with `encoding/json` (escaping included); an empty unit is left out; a NaN or infinite value fails at marshal time, so the create fails before the request with `Retryable == false` (followup-fixes rule). Non-generic. The README quick start, the measurements package doc and examples/create-measurement use it.

### D8 Views print as JSON; action constants

- `func (d JSONDoc) String() string` returns the raw JSON (`""` for an empty document), and `func (d JSONDoc) LogValue() slog.Value` returns `slog.AnyValue(json.RawMessage(...))`, so a JSON handler embeds the document and a text handler prints it. Every view embeds `jsondoc.Facade`, which embeds `JSONDoc`, so both are promoted. No view declares a `String` method today (checked). `core.NoContent` is unchanged.
- `stream.ActionCreate = "CREATE"`, `ActionUpdate = "UPDATE"`, `ActionDelete = "DELETE"`, untyped `const`s next to `stream.Options.Actions`, so `Actions: []string{stream.ActionCreate}` and `msg.Action == stream.ActionCreate` compile for both the realtime and the Notification 2.0 streams.

## Implementation notes

- **7c: more getters are typed than task 7c.3 lists.** The rule of D3 (a `Status`, `Severity` or `Type` getter returns a named type of package `types`) found five more getters that have an enum in `types` and no use in go-c8y-cli: `Deployment.Status()` (`types.DeploymentStatus`), `DeploymentTargetState.Status()` (`types.TargetStateStatus`), `TrustedCertificate.Status()` (`types.TrustedCertificateStatus`), `DeviceRequest.Status()` (`types.DeviceRequestStatus`) and `RemoteAccessCredentials.Type()` (`types.RemoteAccessCredentialsType`). `Microservice.Type()` and `UIPlugin.Type()` are `types.ApplicationType`. They are typed in 7c instead of being exception entries with a reason that would not be true. The other `Status` and `Type` getters are listed in `typedGetterExceptions` as free-form. `Application.Availability()` stays a `string` (the rule names `Status`, `Severity`, `Type` and `GeneralStatus` only).
- **7c: the `List...` rule needs an exception table.** Twelve `List...` methods read one JSON document (a list, a summary or a set of series) that the platform does not page (`restrictedroles.List`, `measurements.ListSeries`, `ListSupportedSeries`, ...). They are permanent entries of `surfaceExceptions` with that reason. A body that calls `ExecuteCollection`, or another `List` or `list` method that is not a request builder (a name that ends in `B`), passes.
- **7c: the `opt` rule covers 60 methods.** Besides the 58 of item 6 it renamed `SubscribeStream` (`so`) and `currentuser.UpdatePassword` (`body`), which the rule found.
- **7c: `RenewToken` keeps its old arithmetic.** It took the lifetime of a still-matching token as `ExpiresAt - IssuedAt` in seconds and used the number as minutes. With `ExpiresIn` it is `time.Duration(seconds) * time.Minute`, so the body of the new token is the same as before. This looks like a unit bug (the token lives 60 times longer than the old one); it is not changed in 7c because it would change a request body, and it is noted for the maintainer.
- **7c: `alarms.UpdateMany` keeps `op.Result[jsonmodels.Alarm]`.** The OAS (`putAlarmCollectionResource`) documents 200 and 202 without a response body, and the fake server answers 200 with an empty body. A `core.NoContent` result would describe that better, but the real platform may answer with a body and the CLI prints whatever comes back, so the type is not clearly wrong and is kept. A live check can settle it after v2.0.0.

- **7c: one shared `ListAll` body for the inventory services.** The `opts` to `opt` rename touched six identical `ListAll` bodies, and SonarCloud counted the changed lines as duplicated new code (3.9%, limit 3%). The body moved to `managedobjects.ListAllByCursor` (non-generic, it calls the existing `PaginateWith` instantiation), so each service keeps six lines. Requests are unchanged. The page callback copies the options of the service for every page: with `PaginationOptions.Concurrency` > 1 the offset pages are fetched in parallel, and a callback that wrote the paging into the shared options raced and asked for wrong pages (`TestListAll_ParallelPagesKeepTheirOptions`, with `-race`).
- **7d: `MeasurementRepresentationCollection` goes with the builders.** It embedded the removed `MeasurementRepresentation`, has no use in the SDK, the examples or go-c8y-cli, and is not in the table of D6. It is removed with the others.
- **7d: the Basic header helper lives in the tests.** `api.NewBasicAuthString` is unexported by moving it into a `_test.go` helper of package `api`; `pkg/remoteaccess` tests have their own copy, because a test cannot call an unexported function of another package. Non-test code uses `basicAuthorization`.
- **7d: `HeaderAuthorization` is a test constant.** Only one test used it, so the unexported constant is declared in that test package instead of in the client code (an unexported constant that only a test reads would be flagged as unused).
- **7d: `JSONDoc.LogValue` of an empty document is the empty string.** `json.RawMessage(nil)` would be written as `null` by a JSON handler, so an empty document logs `""`, like `String`.
- **7d: the README has a measurement snippet.** The quick start lists alarms and has no measurement, so a short snippet with `model.MeasurementValue` follows it instead of changing the quick start.

## Risks / Trade-offs

- [A string variable no longer assigns to a typed field] -> a conversion at the call site; string literals and untyped constants still compile; listed in the CHANGELOG migration table.
- [`String()` changes what a caller's `%v` prints] -> it prints JSON instead of byte numbers; the CLI was checked (proposal, Corrections) and gets a test for its one `%v` fallback.
- [Removing a symbol someone uses] -> each was checked in the SDK, the examples and the CLI; no external consumer is known before v2.0.0.
- [The renames make the go-c8y-cli diff noisy] -> one CLI PR, mechanical, with the dry-run golden tests unchanged.
- [Compile cost] -> no new generic instantiation.

## Test strategy

- 7c: `TestServiceShape` and `TestAPISurfaceRules` with the new rules (collection verbs, `GetBy`, typed accessors, `opt` parameter name), each with a negative fixture; dry-run golden tests that the requests of every renamed method and every retyped option are byte-identical; `ExpiresIn` (90 s sends 2 minutes, 0 sends nothing); `Date` (a time in UTC+13 near midnight keeps its local date); `Detect` with a positional `name:` device.
- 7d: compile-only checks that the removed symbols are gone (the surface snapshot of `tools/scripts/check-api-surface.sh`); the builder (one series, two series, escaping of a key with a quote, NaN); `fmt.Sprint(alarm)` and a `slog.JSONHandler` record print the JSON; `stream.ActionCreate` with a realtime test stream; examples/pipeline builds and counts with its own middleware (`task check-examples`).
- All offline. CLI: offline suites with no expectation changes.
