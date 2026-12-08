## Why

Round 4 left a set of bugs that probes against the fake server confirmed on origin/v2 at 2da1f619. Some change what a call returns or sends, so they land before v2.0.0; the rest are cheap now and would otherwise ship in the frozen release. Each one is fixed together with a test for its whole class, not only the instance that was found.

1. **B1 Zero upload options panic.** Eight methods that take `core.UploadFileOptions` (or a reader field) panic with SIGSEGV in a resty goroutine when neither `FilePath` nor `Reader` is set, so the caller cannot recover: `applications.Upload`, `applications/versions.Create`, `binaries.Create`, `devices/registration.CreateBulk`, `events/eventbinaries.Create` and `Upsert`, `microservices.Upload`, `trustedcertificates/certificaterevocationlist.AddFile`. `binaries.Update` and `eventbinaries.Update` do not panic but send an empty PUT and return `Updated`. Cause: `httpcore.NewMultiPartFile` and `NewMultiPartFileFields` (pkg/c8y/internal/httpcore/multipart.go) build a multipart field with an empty path and a nil reader. `applications/versions/api.go:154` passes `opts.File.Reader` straight on and ignores `opts.File.FilePath`. `TestNoSwallowedStatus` skips these methods (`needsUpload`, service_shape_status_test.go:83).
2. **B2 Option fields leak into the query string, including a new password.** `httpcore.QueryParameters(opt)` encodes a field without a `url` tag under its Go name. `users.ResetPassword` encodes the whole `ResetPasswordOptions` as query and body (users/api.go:405-406), so the one-time `Token`, the `Email`, the `NewPassword` and the `PasswordStrength` are sent in the URL, where access logs and the SDK's own request log keep them. `applications.ListByTenant` and `ListByOwner` send `?Tenant=<id>` next to the path parameter (applications/api.go:186 and :210). A reflection probe over every service method found no other case.
3. **B3 A stream can end with `context.Canceled` after `Close`.** The realtime-streams spec says `Items` ends without an error when the consumer calls `Close`, from any goroutine. `core.close` closes `s.closed` and then cancels `s.ctx`; `step()` checks `isClosed()` and then, in a separate statement, `ctxErr()` (pkg/c8y/stream/stream.go:213 and :227). A `Close` between the two yields `context.Canceled`. This is the `TestClose_FromAnotherGoroutine` flake seen on Windows; a context whose `Err()` calls `Close` reproduces it every time.
4. **B4 168 exported types, functions and methods have no doc comment** in 40 packages outside `model`, `jsonmodels` and `jsondoc` (plus 76 vars and consts). The doc rule only covers those three directories (`docRequiredDirs`, api_surface_docs_test.go:26). The largest are pagination 20, api/notification2 16, api/core 15 and microservices 12.
5. **B5 `q` makes the platform ignore other inventory filters, and only `Devices.List` knows it.** Round 4 measured that `type` and `fragmentType` are ignored when `q` is set, and `Devices.List` folds them into `q`. `agents.List` (agents/api.go:68-75) and `managedobjects.List` and `Count` (`DeviceQuery` is `url:"q"`, managedobjects/api.go:130-155) still send them next to `q`. Whether `text`, `owner`, `onlyRoots`, the child filters and `ids` survive `q`, and whether any filter survives the `query` parameter, is not measured; the `text` subtest of the live test only logs.
6. **B6 `Retryable` is true for errors that fail the same way again.** A fragment that cannot be marshalled (`model.Frag("c8y_X", math.Inf(1))`) gives `Retryable == true` from `Operations.Create` and `Update`. `bodydoc.Build` returns `true` for a merge error (internal/bodydoc/doc.go:62) and for any resolver error (:54); 45 `op.Failed(err, true)` sites in non-test code hard-code it after `json.Marshal`, `MergeFragments`, `ResolveID` and uploads. `Result.Retryable` is documented as `api.IsTemporary(Err)`.
7. **B7 Five Example functions drop the result of their setup calls** (alarms, operations and pagination `ManagedObjects.Create`, users `Users.Create` twice). `op.Result` is a struct, so errcheck and vet do not see it, and a failed setup only shows as a confusing output difference.
8. **B8 Some failed results say `Status == OK` or an empty status.** `TrustedCertificates.CertificateAuthority.Get` and `Delete` on a tenant without a CA return a 404 error with `Status == OK`, copied from an earlier successful call (certificateauthority/api.go:79-87, :202). `applications/versions` builds five `op.Result{Err: ...}` literals with an empty status (api.go:177-213). `ui/applicationplugins.ListPlugins` forwards the status of another call and loses `Retryable` and `Request` (api.go:172). Found while writing this design: `Result.IgnoreStatusCodes` clears `Err` but leaves `Status == StatusFailed` (op/result.go:265), so `IsError()` is still true and `IsSuccess()` false after the opt-in, unlike `IgnoreNotFound` and `IgnoreConflict`.

Source: the follow-up bug research of 2026-12-06 (probes `r5_upload_probe_test.go`, `r5_urltag_probe_test.go`, `r5_stress_test.go`, `r5_docs_probe_test.go`, `r5_status_probe_test.go` and the B1 patch in the session scratchpad), docs/maintainers/V2_STABILIZATION_REVIEW.md §5 (the error contract must be settled before v2.0.0), and the open questions of docs/ROADMAP_AFTER_V2.md.

### Corrections to the research

- B2: go-c8y-cli v3 (c2d010a68) calls neither `Users.ResetPassword` nor `Applications.ListByTenant`/`ListByOwner` (`applications list` uses `ListAll`), so no CLI request changes. The leak affects SDK users only; it is still treated as a security fix.
- B5: the CLI's `agents list` already folds `--type` and `--fragmentType` into its own query and passes only `Query` (pkg/cmd/agents/list_list.go:185), and `inventory list` and `count` never set `Query` or `DeviceQuery`. A fold in the SDK therefore changes no CLI request.
- B6: the CLI reads `Result.Retryable` nowhere, so no CLI behaviour depends on the fix.

## What Changes

- Behaviour fix (B1): an upload with neither `FilePath` nor `Reader` fails before any request with `Status == op.StatusFailed`, `Retryable == false` and an error for which `errors.Is(err, core.ErrNoUploadSource)` is true, in all eight methods, in `binaries.Update` and `eventbinaries.Update`, and in `Client.Request` for a `FormFile` without a reader. `applications/versions.Create` honours `File.FilePath`. A repository `Create`, `GetOrCreate` or `Upsert` with an empty `File` keeps skipping the upload (documented in `uploadBinaryIfNeeded`). New `core.ErrNoUploadSource`.
- Security fix (B2): `users.ResetPassword` sends only `tenantId` in the query; the token, email, password and strength go only in the body, as v2.59.0 did. `applications.ListByTenant` and `ListByOwner` no longer send `Tenant` as a query parameter. Two class tests keep it that way.
- Behaviour fix (B3): `Close` always wins over the cancel it causes; `Items` ends without an error after `Close` in every interleaving. A deterministic regression test joins the 200-run loop.
- Docs (B4): every exported type, function and method of every public package has a doc comment, and the doc rule applies to every public directory with no exception table. Exported vars and consts follow in the same PRs.
- Behaviour fix (B5): a live matrix test records which inventory filters survive `q` and `query`. `agents.List` folds `Type` and `FragmentType` into `q` like `Devices.List`, and so do `managedobjects.List` and `Count` when `DeviceQuery` is set. Filters the matrix shows as ignored and that cannot be folded fail with a validation error instead of being sent and silently dropped. **BREAKING** only if the matrix shows `text` is ignored with `q`: `devices.ListOptions.Text` is then removed before v2.0.0.
- Behaviour fix (B6): a failure before the request is sent has `Retryable == core.IsTemporary(err)`: false for marshal, merge, validation and not-found errors, true for a resolver lookup that failed on the network or with a 5xx.
- Examples (B7): the five setup calls check their result, and `TestAPISurfaceRules` rejects an Example statement that drops an `op.Result`.
- Behaviour fix (B8): every result with `Err != nil` has `Status` `Failed` (or `Partial` for a batch), and every `Failed` result has `Err` set. New `op.FailedWithStatus[T](err error, httpStatus int, retryable bool) Result[T]`. `IgnoreStatusCodes` sets `Status` to `Skipped` (`Duplicate` for 409) and `Idempotent`, like the other two opt-ins. A go/ast rule forbids `op.Result` literals with an `Err` field outside package `op`.

## Capabilities

### New Capabilities
- (none)

### Modified Capabilities
- `service-shape`: upload methods fail without a source (B1); option fields never reach the query string unless tagged (B2); a `List` that sends `q` does not send filters the platform ignores with it (B5).
- `result-semantics`: `Retryable` of a failure before the request (B6); status and error agree (B8).
- `realtime-streams`: `Close` wins over the cancel it causes (B3).
- `public-surface`: doc comments in every public package (B4); Example functions check every result (B7).

## Impact

- SDK: pkg/c8y/internal/httpcore (multipart.go, a `FailedBefore` helper), pkg/c8y/api/core (`ErrNoUploadSource`), the ten upload methods, pkg/c8y/api/client_request.go, users/api.go, applications/api.go, pkg/c8y/stream/stream.go, pkg/c8y/internal/bodydoc, the create paths of events, operations, alarms and measurements, the resolver and upload sites (45), certificateauthority, applications/versions, ui/applicationplugins, pkg/c8y/op (`FailedWithStatus`, `IgnoreStatusCodes`), agents, managedobjects and devices list options, the tests in pkg/c8y/api (service_shape_status_test.go, api_surface_*_test.go), test/c8y_api_test (live matrix), doc comments in 40 packages, five example_test.go files, docs/API_DESIGN.md, CHANGELOG.
- go-c8y-cli v3: pin bumps; a test that `binaries create` without `--file` stops with a usage error before the SDK; a test that `agents list`, `inventory list`, `inventory count` and `inventory find` never pass a filter together with a query; the Q2 change if the answer is exit code 100. CLI requests, output and exit codes stay those of v2.59.0 except where Q2 says otherwise. If the JSON output of a CLI command shows `Result.Status` for a missing certificate authority (B8), the change from `OK` to `Failed` goes into docs/proposals/BREAKING_CHANGE_CANDIDATES.md of the CLI.

## Questions for the maintainer

Answered on 2026-12-07: **Q1 (a)**, **Q2 (a)**, **Q3 (a)**. PR 5h is not part of round 5; the opt-in resend is listed in docs/ROADMAP_AFTER_V2.md.

**Q1. Should a POST or PATCH be sent again after a 401 that renewed the token?** Today `tokenRenewalRetry` (pkg/c8y/api/client.go:2262) returns before the renewal logic for any method outside `idempotentMethods` (:2285), so a POST that hit an expired token returns 401 (documented at docs/API_DESIGN.md:726 and docs/ROADMAP_AFTER_V2.md). A 401 means the server did not process the request, so a single resend is safe when the body can be sent twice. go-c8y v1, and so v2.59.0, returned the 401.

- (a) Recommended: keep the behaviour for v2.0.0, and add an opt-in after v2.0.0 (for example `ClientOptions.ResendAfterRenewal`), which is additive. The CLI keeps v2.59.0 behaviour with no change.
- (b) Resend once by default before v2.0.0: drop the `idempotentMethods` gate for the 401 branch only (network errors keep going through `shouldRetry` and `RetryNonIdempotent`), keep the `Attempt > 1` guard, the context-credentials branch and `ErrTokenRevoked`; keep the gate for bodies that cannot be replayed (an `io.Reader` body or a multipart reader). The CLI would have to opt out to keep v2.59.0 behaviour, or record the change as a breaking-change candidate.
- (c) Add the opt-in before v2.0.0 (off by default). Same code as (b) behind a switch; no CLI change.

Task 5h.1 depends on the answer; with (a) it moves to docs/ROADMAP_AFTER_V2.md.

**Q2. Which exit code does a CLI subscribe command return for a terminal realtime error after it connected?** go-c8y-cli maps only `*realtime.ConnectError` to exit code 100 (`realtimeConnectError`, pkg/c8ystream/realtime.go:82, applied once at :142). An error yielded later by `Documents()` (`realtime.ErrHandshakeFailed` after a reconnect, `realtime.ErrServerNoReconnect`) keeps the default exit code of an unknown error. v2.59.0 never ended this way (it reconnected without limit), so there is no parity to keep.

- (a) Recommended: exit code 100 for `ErrHandshakeFailed` and `ErrServerNoReconnect` too (not `ErrClientClosed`, not context errors), with a message of its own for a stream that failed after connecting, and the same mapping applied to the error yielded in the `Documents()` loop. Recorded in the CLI breaking-change candidates as a v3 difference.
- (b) Keep the default exit code and only add a test that pins it.

No SDK change either way. Task 5e.6 depends on the answer.

**Q3. Do the three no-reference upserts stay permanent exceptions to rule R7?** `dtm.DefinitionService.GetOrCreate` and `Upsert` (dtm/definitions_write.go:232, :270) read the identifier (and, for property definitions, the contexts) from `opt.Body`, and `smartresttemplates.Upsert` (api.go:282) takes `opt.Name` as the external id. All three are in the `shapeExceptions` table with `permanent:` reasons (service_shape_exceptions_test.go:11, :13, :14) and are described as permanent in docs/API_DESIGN.md R7 (:571).

- (a) Recommended: keep them permanent. No code change; task 5g.4 only checks that the API_DESIGN.md sentence and the exception reasons agree.
- (b) Conform to R7: `GetOrCreate(ctx, ref, opt)` with the identifier as `ref` (and the contexts in a new option or an `id@context` form), and `smartresttemplates.Upsert(ctx, name, opt)` with `CreateOptions.Name` dropped or required to equal `ref`. Breaking for the SDK and for the CLI call sites, which change in the same round.

Task 5g.4 depends on the answer.
