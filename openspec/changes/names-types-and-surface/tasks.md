This change is second in round 7 (openspec/config.yaml). It starts after the result-semantics PRs are merged. Each numbered group is one SDK PR into `v2` and, where noted, one go-c8y-cli PR into `v3` pinned to the SDK PR head. Tasks marked (Q3) wait for the maintainer's answer in proposal.md; the other tasks of 7c do not.

## 7c. Renames, enums, field types (SDK PR 7c, size M)

- [ ] 7c.1 `Versions.GetByVersion` and `GetByTag` with `GetByVersionOptions` and `GetByTagOptions` (design.md D1); R7 sentence in docs/API_DESIGN.md; the go/ast rule in `TestAPISurfaceRules` (a `List...` method that is not `ListAll...` reads a collection) with a negative fixture
- [ ] 7c.2 (Q3) With answer (a): `DeleteMany` and `DeleteManyOptions` (alarms, events, measurements, operations), `alarms.UpdateMany`, `measurements.CreateMany`, `trustedcertificates.CreateMany` (with their options; `trustedcertificates.CreateManyOptions` keeps being defined from `CreateOptions`); R7 rule; the name rule in `TestAPISurfaceRules` with a negative fixture (design.md D2). With (b): only `CreateMultiple` -> `CreateList` and the R7 sentence. With (c): skip
- [ ] 7c.3 Typed enums (design.md D3): `Application.Type()`, `BulkOperation.Status()` and `GeneralStatus()`; `types.ApplicationAvailability` and `types.MeasurementAggregationFunction`; the option fields, with `applications.ListOptions.Type` and `plugins.ListOptions.Type` as `[]types.ApplicationType` with `url:"type,comma,omitempty"`; remove `registration.AuthTypeBasic`, `AuthTypeCertificates` and `plugins.ApplicationTypeHosted`; update the SDK call sites
- [ ] 7c.4 The typed-getter rule in `TestAPISurfaceRules` (a `Status`, `Severity`, `Type` or `GeneralStatus` method of a `jsonmodels` type returns a named type of package `types`), its exception table with reasons for the free-form types (`ManagedObject.Type()` and the others the first run lists), and a pinned list of the typed option fields
- [ ] 7c.5 `notification2.CreateTokenOptions.ExpiresIn time.Duration` and the unexported `minTokenLifetime`; `devicestatistics.ListMonthlyOptions.Date time.Time` with the zero-value validation error (design.md D4); update examples that set `ExpiresInMinutes`
- [ ] 7c.6 `restrictedroles.ListOptions`; `configurations.Detect(ctx, device, opt)` without `DetectOptions.ManagedObjectID`, and remoteaccess_resolve_test.go:59 updated; the 53 `ListAll` parameters renamed `opt`, plus the `opt` parameter-name rule in `TestAPISurfaceRules` (design.md D5)
- [ ] 7c.7 Offline tests for every scenario of the service-shape delta and of the result-semantics delta: dry-run golden tests that every renamed method and every retyped option sends the same request bytes as before (record the golden files before the rename, in the first commit of the PR); `ExpiresIn` 90 s and 0; `Date` in UTC+13 near midnight and zero; `Detect` with a `name:` device; `TestCompiledFunctionBudget` unchanged
- [ ] 7c.8 Docs: godoc of every renamed method and retyped field; docs/API_DESIGN.md R1, R5, R6 and R7; README and package docs that name the old methods; CHANGELOG migration table (old name or type -> new, with the one-line change a caller makes); `go test -race ./pkg/...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`, `task check-examples`

## 7c (CLI). Follow the renames (CLI PR 7c, size S-M)

- [ ] 7c.9 Pin the SDK PR 7c head. `ListByVersion` and `ListByTag` -> `GetByVersion` and `GetByTag` (pkg/cmd/applications/versions/get_get.go:102, :104; pkg/cmd/ui/plugins/versions/get_get.go:104, :106)
- [ ] 7c.10 (Q3) With answer (a): the 4 `DeleteList` calls and their option literals (alarms, events, measurements, operations deletecollection), `alarms.UpdateList` (updatecollection:110, :132), `measurements.CreateList` (createBulk.manual.go:123). With (b) or (c): nothing
- [ ] 7c.11 Enums: applications list (list_list.go:114, :121; `Type` as a one-element slice when `--type` is set, so `EXTERNAL,HOSTED` is sent as before), ui plugins list (list_list.go:126, `types.ApplicationTypeHosted`), microservices create (create.manual.go:101), the hosted application create (createHostedApplication.manual.go:118), registerBulk/utils.go:30 and its 3 callers (`types.BulkRegistrationAuthType`), pkg/completion/application.go:117, :134, :211 (`string(item.Type())`)
- [ ] 7c.12 `ExpiresIn: time.Duration(n) * time.Minute` (subscribe.manual.go:147, `--expiresInMinutes` unchanged); `Date: in.TimeValue("date")` (devices/statistics/list_list.go:124, no format call); `Detect(ctx, device, configurations.DetectOptions{})` (rasession.go:45)
- [ ] 7c.13 Offline suites with no expectation changes; add dry-run tests that `c8y applications list --type EXTERNAL,HOSTED`, `c8y devices statistics list --date 2026-03-01` and `c8y notification2 tokens create --expiresInMinutes 90 --dry` send the v2.59.0 requests

## 7d. Removals and additive helpers (SDK PR 7d, size S-M)

- [ ] 7d.1 Remove the v1 measurement builders (model/measurements.go:248-389), `api.DecodeJSON*`, `api.StatsMap`, `NewStatsMap`, `CountRequests` and `CountByMethodAndPath`, and `notification2.ActionType` with its values and its surface exception entry; unexport `NewBasicAuthString` (test helper), `KeyringName` and `HeaderAuthorization` (design.md D6); examples/pipeline counts with its own middleware
- [ ] 7d.2 Doc sentences for the kept symbols (`SetDebug`, `SetDebugWithAuth`, `SetBaseURL`, `DefaultBrowserOpen`); the true `RequestOptions.Body` doc (checked against client_request.go); `core.NewError` and the pkg/c8y cache doc without resty and without the undefined `NewLoggingTransport`
- [ ] 7d.3 `model.MeasurementFragment`, `MeasurementValue` and `Series` (design.md D7); the README quick start, the measurements package doc and Example, and examples/create-measurement use it
- [ ] 7d.4 `jsondoc.JSONDoc.String` and `LogValue` (design.md D8); `stream.ActionCreate`, `ActionUpdate` and `ActionDelete`, used in the realtime and notification2 package docs
- [ ] 7d.5 Offline tests for every scenario of the public-surface delta: the builder (one series, two series and reuse, a key with a quote, NaN fails before the request), `fmt.Sprint` and `slog.JSONHandler` of a view, the action filter on a realtime test stream; `tools/scripts/check-api-surface.sh` and the surface snapshot show the removals; `TestCompiledFunctionBudget` unchanged; CHANGELOG lists each removal with its replacement

## 7d (CLI). Check only (no CLI PR unless 7d.6 finds a use)

- [ ] 7d.6 Against the SDK PR 7d head: the CLI builds (no use of a removed symbol; grep for each name first), and a test pins that the `toBytes` fallback of pkg/c8ystream/runner.go:771 prints a view as JSON with the new `String` method; offline suites with no expectation changes

## 7z. Close

- [ ] 7z.2 Both PR pairs merged (or 7d with its check only); exception tables hold only `permanent:` entries; archive this change
