## Context

- Checked on go-c8y origin/v2 at 2da1f619 and go-c8y-cli origin/v3 at c2d010a68. Every bug below was reproduced by a probe test against a fake or recording server; none needs a tenant except the B5 matrix.
- Round 4 added the drift tests these fixes extend: `TestNoSwallowedStatus` (reflection over every service method, pkg/c8y/api/service_shape_status_test.go), `TestServiceShape`, `TestAPISurfaceRules` (go/ast rules) and the doc rule (api_surface_docs_test.go). The class tests of this change reuse their helpers (`statusProbeServices`, `newShapeClient`, `docViolations`, `publicSourceFiles`).
- Lands after compile-cost PR 5a (both touch pkg/c8y/op). compile-cost PR 5b lands after PR 5d of this change, because option c of Q4 relies on B8.

## Goals / Non-Goals

**Goals:**
- No call can panic, leak a secret into a URL, or report success for something that failed, with any zero-value options.
- Each bug class has a test that fails for the next instance, not only for the one that was found.
- Every exported identifier of a public package has a doc comment at v2.0.0.

**Non-Goals:**
- New features from docs/ROADMAP_AFTER_V2.md.
- A lint on untagged option fields across the board: the static scan found 355 untagged exported fields, most of them body fields that never reach `QueryParameters`, so it would be noise (B2 uses a targeted rule instead).
- Exhaustive doc comments on struct fields and enum constants (a follow-up after v2.0.0 if wanted).

## Decisions

### D1 Upload without a source fails before the request (B1)

- New sentinel `core.ErrNoUploadSource` (`upload: set FilePath or Reader`).
- Each upload method checks `opt.IsZero()` (or the reader field) first and returns `op.Failed[T](core.ErrNoUploadSource, false)`; nothing is built and no request is sent. This is the typed variant of the verified central patch; it is preferred because the error is a validation error of the call, not a reader error found mid-request.
- Defence in depth: `httpcore.NewMultiPartFile` and `NewMultiPartFileFields` set `Reader = core.ReaderError{Err: core.ErrNoUploadSource}` when the options are zero, so a new upload method that forgets the check fails cleanly instead of panicking (the verified patch: 7 of 8 panics become `Failed`, HTTP 0, no request).
- `applications/versions.Create` uses `opts.File.GetReader()`, which honours `FilePath`, and fails with the same error when the options are zero.
- `binaries.Update` and `eventbinaries.Update` get the same check, so an empty PUT is never sent.
- `Client.Request` with `FormData` holding a `FormFile` with a nil reader fails the same way (client_request.go:229, `multipartFields`).
- `devices/registration.CreateBulk` takes `NewMultiPartFileFields(opt)[0]` (registration.go:330): the check runs before it.
- Unchanged: a repository `Create`, `GetOrCreate` or `Upsert` with an empty `File`, and `managedobjects.CreateWithBinary`, skip the upload on purpose (`uploadBinaryIfNeeded`); `dataprep` `Deploy` and the firmware/software `CreateVersion` already fail with a validation error.
- Class test: `TestZeroUploadOptions` finds every service method whose options hold `core.UploadFileOptions` or an `io.Reader` field (the `needsUpload` predicate), calls it with zero options against a recording server, in a subprocess so that a panic fails the test instead of killing the run, and requires `Err != nil`, `errors.Is(Err, core.ErrNoUploadSource)`, `Status == StatusFailed`, `Retryable == false` and no request seen. The methods that skip by design are an exception table with reasons. `needsUpload` stops excluding these methods from `statusProbeArgs`; the 404/409 probes give them a one-byte `Reader`.

### D2 Only tagged fields reach the query (B2)

- `users.ResetPassword`: send `tenantId` with `SetQueryParam` and the body with `SetBody(opt)`; tag `Token`, `Email`, `NewPassword` and `PasswordStrength` with `url:"-"` as well, so a later `QueryParameters(opt)` cannot bring them back. The request then matches v2.59.0 (body only).
- `applications.ListByTenantOptions.Tenant` and `ListByOwnerOptions.Tenant`: `url:"-"` (the value is a path segment).
- Class test 1, `TestNoFieldNamesInQuery`: the reflection probe made strict. It fills every string, int, bool and `[]string` field of the options of every service method with a marker, calls the method against a recording server and fails when a query key equals a Go field name. It also covers pointer, `time.Time` and enum fields, and runs the methods that fail early on a resolver with a client whose resolver answers from the fake server. An exception table with reasons, empty today.
- Class test 2, a go/ast rule in `TestAPISurfaceRules`: in every function that calls `httpcore.QueryParameters(x)` where `x` has a struct type declared in the same package, every exported field of that type has a `url` tag (embedded `PaginationOptions` and `GetOptions` are exempt). A new untagged field fails the build of the test, not a probe at run time.
- Sibling: `devicegroups`, `smartgroups` and `deviceprofiles` `ListOptions.Query` is `url:"query"` without `omitempty`, so an empty value sends `query=`. Task 5c.5 compares with what v2.59.0 sent for the same commands and adds `omitempty` only if v2.59.0 did not send an empty `query`.

### D3 Close wins over the cancel it causes (B3)

In `core.step`, both `ctxErr` branches become:

```go
if err := s.ctxErr(); err != nil {
    if s.isClosed() {
        return nil, nil, false
    }
    s.finish(err)
    return nil, err, true
}
```

This is sound because `close()` closes `s.closed` before it cancels `s.ctx`: an error caused by `Close` always finds `isClosed()` true on the re-check, and a caller cancel that races with `Close` resolves to `Close`, which is the documented order. `Documents()` already swallows `Canceled` and is unaffected. The hook-context test (a context whose `Err()` calls `Close` once) becomes a permanent deterministic test next to the 200-run loop, and a second one covers the branch after the source reports a closed channel. Task 5e.3 checks pkg/c8y/notification2 and pkg/c8y/api/realtime for their own copies of the close-then-cancel order.

Implementation note (5e): `pkg/c8y/api/realtime` and `pkg/c8y/notification2` have no close-then-cancel order of their own: both build their streams with `stream.New`, whose `close()` closes `s.closed` before it runs the cleanup that cancels the subscription context (`patternSubscription.close` cancels the stream context after the release and unsubscribe calls). The `isClosed()` re-check in `core.step` covers both, so task 5e.3 found nothing to fix. The Example rule resolves a selector chain rooted at the client variable against the type of `api.Client` with reflection instead of loading type information with go/types: it is exact for calls on the client and needs no extra dependency; a Go block of a Markdown file is parsed as a file or as a function body and a fragment that is neither is skipped.

### D4 Doc comments everywhere (B4)

- Write the 168 doc comments, largest packages first (pagination, api/notification2, api/core, microservices: 71 of them), and the 76 var/const comments (types 20, dtm 10, notification2 6, logintokens 4, op 4).
- Then invert the rule: `docRequiredDirs` becomes "every public directory" with an allow-list that starts empty, and the assertion "model, jsonmodels and jsondoc take no exception" becomes "no exceptions". `undocumentedDecls` is extended to exported vars and consts (a comment on the declaration or its group counts).
- Done in one or a few docs-only PRs (by package group), after compile-cost PR 5b, so that the comments describe the final API. An exception table of 168 entries is not kept; the comments are written instead.

### D5 Inventory filters and `q` (B5)

- Live matrix test in test/c8y_api_test (next to devices_list_query_live_test.go, run by the `test-live` job of the PR; nothing is run against a tenant by hand): create two devices that differ in type, fragment, name and owner; for each parameter P in {`type`, `fragmentType`, `text`, `owner`, `onlyRoots`, `childDeviceId`, `ids`} and each query parameter Q in {`q`, `query`}, send the raw GET /inventory/managedObjects with P and Q through `client.Request` and record which devices come back. Assert the known outcome (`type` and `fragmentType` ignored with `q`) so a platform change fails the job loudly, and log the rest into the PR description of PR 5f.
- `text` becomes deterministic: first poll `ManagedObjects.List{Text: name}` (no `q`) with `require.Eventually` (up to 60 s) until it returns the device, which proves the full-text index is ready; then require that `Devices.List{Text: name}` eventually returns exactly that device (applied) or every device (ignored).
- One fold helper (`model.AndFilter` plus `HasFragment`, as `Devices.List` uses) applied in `agents.List`, and in `managedobjects.List` and `Count` when `DeviceQuery` is set. The platform behaviour for `type` and `fragmentType` with `q` is already measured on the same endpoint, so these folds do not wait for the matrix.
- Outcome rules for the parameters the matrix measures:
  - applied with `q` (or `query`): keep sending it; turn any log into an assertion; document it in the options godoc;
  - ignored and foldable into the inventory query language (`owner`, `type`, `fragmentType`): fold it;
  - ignored and not foldable (`text`, which has no operator in the query language; `onlyRoots`, the child filters, `ids` unless the matrix shows a fold): the `List` returns `op.Failed(..., false)` with a validation error naming both fields, instead of sending a filter the platform drops. For `managedobjects.List`, where `Query` and `DeviceQuery` have different meanings, the validation error is the honest answer whenever the matrix shows a filter is ignored with `query`.
  - `devices.ListOptions.Text`: if `text` is ignored with `q`, **BREAKING** remove the field before v2.0.0 (no alias; the godoc of `devices.ListOptions` points to `ManagedObjects.List` with `FragmentType: "c8y_IsDevice"` and `Text`). If it is applied or index dependent, keep it and document it as best effort.
- CLI: none of `agents list`, `inventory list`, `inventory count` and `inventory find` passes a filter together with `Query` or `DeviceQuery` today (proposal, Corrections), so no request changes. CLI PR 5f adds a test that pins this.

**Implementation note (PR 5f).** The matrix ran in the test-live job of PR 5f (three devices A, B, C where C is a child of A; each request also restricts itself to the test devices with a name filter in the query; "ignored" is A,B,C, "applied" the subset the filter selects):

| parameter | with `q` | with `query` | outcome |
|---|---|---|---|
| `type` | ignored | ignored | fold |
| `fragmentType` | ignored | ignored | fold |
| `owner` | ignored | ignored | fold |
| `text` | applied | applied | keep, document |
| `onlyRoots` | applied | applied | keep, document |
| `childDeviceId` | ignored | ignored | validation error |
| `ids` | ignored | ignored | validation error |

`Devices.List{Text}` with its own `q` returns exactly the device (after the full-text index has it), so task 5f.4 does not apply: `devices.ListOptions.Text` stays. Choices the design left open: `owner` is folded (`(owner eq 'x')`), and the live test asserts that the folded query selects the right device with `q` and with `query`, so the fold into `query` of `managedobjects.List` is checked on the platform; when both `Query` and `DeviceQuery` are set each gets the conditions; `Devices.List` always sends `q`, so its `IDs` is rejected (error naming `IDs` and `Query`); `ChildAdditionID` and `ChildAssetID` are not in the matrix and are sent as before. The fold helper is the internal package `pkg/c8y/internal/inventoryfold` (`Fold`, `Reject`). The workflow runs the matrix test once more with `-v` as its own step, because `go test ./test/...` prints no log of a passing test. Review: the test waits for the full-text index (`ManagedObjects.List{Text}` without a query) before the matrix, so the `text` row does not depend on indexing time; `devices.Find` (not in D5) sends its options as they are and its godoc says so.

### D6 Retryable of a failure before the request (B6)

- `bodydoc.Build`: the `Apply` error returns `retryable = false`; the `ResolveRef` error returns `core.IsTemporary(err)`; the `ResolveBodyRefs` error stays `false` (changed by the Implementation note of 5d2 below: it returns `core.IsTemporary(err)`).
- New internal helper `httpcore.FailedBefore[T](err error) op.Result[T]`, which is `op.Failed[T](err, core.IsTemporary(err))`. The 45 `op.Failed(err, true)` sites in non-test code use `op.Failed(err, false)` after `json.Marshal` and `MergeFragments`, and `FailedBefore(err)` after `ResolveID`, `uploadBinaryIfNeeded`, `resolveSource` and `resolveDevice`.
- Class test: for every `Failed` result without an HTTP status produced by the probes of `TestNoSwallowedStatus` (404, 409, 500, unreachable server) plus one marshal-failure case per create path, `Retryable == core.IsTemporary(Err)`. A go/ast rule rejects a literal `true` as the second argument of `op.Failed` in non-test code (use `FailedBefore`).

### D7 Examples check what they create (B7)

The five setup calls become `res := client.ManagedObjects.Create(...); if res.Err != nil { log.Fatal(res.Err) }`, like the other examples. A go/ast rule in `TestAPISurfaceRules`: in an `Example*` function of a `_test.go` file, an expression statement whose call returns `op.Result` (found with go/types, or as a selector chain rooted at the client variable when type information is not loaded) is a violation, with no allow-list. The same scan runs over examples/ and the Go code blocks of README.md and docs/.

### D8 Status and error agree (B8)

- New `op.FailedWithStatus[T](err error, httpStatus int, retryable bool) Result[T]` next to `op.Failed` (a package function, so it costs nothing where it is not called).
- `certificateauthority.Get` and `Delete` build the 404 with `FailedWithStatus` and copy `Attempts`, `Duration`, `RequestID` and `Meta` from the list call. `applications/versions` uses `op.Failed(err, false)` for the temp-file, copy, seek and open errors and `FailedBefore` for the download error. `ui/applicationplugins.ListPlugins` returns the application result with its data type swapped, keeping `Retryable` and `Request`. `microservices/service_users.go:35` uses `op.Failed` instead of a hand-built literal (correct today).
- `Result.IgnoreStatusCodes`: when it clears an error it sets `Status` to `StatusDuplicate` for 409 and `StatusSkipped` otherwise, and `Idempotent = true`, like `IgnoreNotFound` and `IgnoreConflict`. Today it leaves `StatusFailed`, so `IsError()` stays true after the opt-in.
- Class test, extending the probes of `TestNoSwallowedStatus` (404, 409 and a new 500 server): every result with `Err != nil` has `Status` `Failed` or `Partial`; every result with `Status == Failed` has `Err != nil`; `IgnoreNotFound`, `IgnoreConflict` and `IgnoreStatusCodes` leave `Skipped` or `Duplicate`. A go/ast rule: no `op.Result` composite literal with an `Err` field in non-test code outside package `op`, with no allow-list.
- docs/API_DESIGN.md:795 already states the rule; it gains the `IgnoreStatusCodes` status.

**Implementation note (PR 5d).** The class tests found sites beyond the 45 single-line ones: eleven multi-line `op.Failed(fmt.Errorf(...), true)` in `managedobjects/service.go` and the firmware and software version services, the typed path of `alarms.Create` (`buildAlarmBody` returned `retryable = true` for a marshal failure; it now returns the flag) and the lookup failure of `repoitem.GetOrCreate` and `Upsert` (`false` for a network error; now `FailedBefore`). The wrapped step errors of the composite methods use `FailedBefore`, which follows the cause with `errors.Is`. The probes of `TestResultStatusAgreesWithErr` and `TestRetryableMatchesIsTemporary` call every method whose name starts with Get, List, Create, Update, Delete, Assign, Unassign, Subscribe or Unsubscribe (not only the verbs of `TestNoSwallowedStatus`), and the unreachable server is a closed local port. The `Err` fields of the two success-path literals in `configuration`, `firmwareitems` and `certificateauthority` (always nil there) are removed so that the literal rule has no allow-list. Review: 83 more lookup sites returned `op.Failed(err, false)` after `ResolveID`, `ResolveUser`, `ResolveGroup`, `ResolveRole`, the `lookup.Family` resolver and the `dtm` pair resolvers, so a lookup that met a 503 was not retryable, against the requirement; the probes did not reach them because they pass plain ids. They use `FailedBefore`, a third go/ast rule in `TestAPISurfaceRules_FailedResults` rejects `op.Failed(err, false)` when `err` comes from a call named `Resolve...` or `resolve...` (`ResolveBodyRefs` kept `false`, as decided above; PR 5d2 removed that exception), and `TestResolverFailureRetryable` also covers `Applications.Get` and `Agents.Get` by name.

**Implementation note (PR 5d2).** The spec says a failure before the request has `Retryable == core.IsTemporary(Err)` and that a resolver lookup which fails on the network or with a 5xx is retryable; keeping `false` for `ResolveBodyRefs` broke that rule for the references inside a body. The maintainer decided that the spec wins, one rule everywhere. `bodydoc.Build` returns `core.IsTemporary(err)` for the `ResolveBodyRefs` error (the `Apply` error stays `false`), and the three call sites (`bulkoperations.Create`, `devices/registration.Create`, `notification2.Create`) use `httpcore.FailedBefore`. The go/ast rule no longer exempts `ResolveBodyRefs`, and `TestResolverFailureRetryable` covers a body reference whose lookup gets 503 or a refused connection (retryable) and 404 or 403 (not retryable) in the alarms, events, measurements, operations, bulk operations, notification2 and registration create calls.

### D9 Answers that change tasks (Q1, Q2, Q3)

- Q1 (recommended a): no code in round 5; docs/ROADMAP_AFTER_V2.md lists the opt-in under "After v2.0.0". With b or c, PR 5h does the change described in proposal.md with these tests in client_retry_test.go and auth_handling_test.go: POST and PATCH with 401 then 200 after renewal (body sent twice, one renewal, `Attempts == 2`); POST with a reader body (not resent, 401 returned); POST with basic auth and 401 (not resent); two concurrent 401s (one token fetch); dry run unaffected.
- Q2 (recommended a): CLI PR 5e extends `realtimeConnectError` with `errors.Is(err, realtime.ErrHandshakeFailed)` and `errors.Is(err, realtime.ErrServerNoReconnect)`, runs the error yielded in the `Documents()` loop (pkg/c8ystream/realtime.go:165) through it, and adds a test with the fake realtime server that rejects the handshake after a reconnect and expects exit code 100; the test-cli-realtime suite gets the same case. With b, only the pinning test.
- Q3 (recommended a): no code; task 5g.4 checks API_DESIGN.md R7 and the three `permanent:` reasons agree.

## Risks / Trade-offs

- [The upload check rejects a call that worked by accident] -> a zero upload panicked or sent an empty body; nothing worked. The CLI always sets `FilePath` or `Reader` (CLI test 5c.7).
- [The query-tag rule is too strict for a future options type] -> it only looks at types passed to `QueryParameters` in the same package; a field that really is a query parameter needs a tag anyway.
- [B5 validation errors break a caller who set both fields] -> the platform ignored the field already, so the caller got a wrong result; the error says which field to drop. Recorded in the CHANGELOG.
- [B5 depends on a live run] -> as in round 4, the matrix runs in the `test-live` job of the PR; the folds for `type` and `fragmentType` do not wait for it.
- [168 doc comments in one go are hard to review] -> split by package group; docs only.
- [Changing `Retryable` changes a caller's retry loop] -> only for errors that fail the same way again, which a retry cannot fix.

## Test strategy

- B1 `TestZeroUploadOptions` (subprocess, all upload methods); offline tests for `binaries.Create` and `binaries.Update` with zero options and for `applications/versions.Create` with only `FilePath`.
- B2 `TestNoFieldNamesInQuery` and the go/ast query-tag rule; a recording-server test that `ResetPassword` sends only `tenantId` in the query and the password only in the body.
- B3 the deterministic hook-context tests for both `ctxErr` branches; the 200-run loop with `-race`.
- B4 the inverted doc rule, with a negative test (an undocumented exported function in a fixture package fails).
- B5 the live matrix (test-live job) and dry-run tests of the folded queries of `agents.List`, `managedobjects.List` and `Count`; validation-error tests for every non-foldable pair the matrix finds.
- B6 the `Retryable == core.IsTemporary(Err)` probe and the go/ast rule; marshal-failure tests for operations, events, alarms and measurements create.
- B7 the Example rule with a negative fixture.
- B8 the status probes (404, 409, 500) and the literal rule; offline tests for `CertificateAuthority.Get` and `Delete` without a CA and for `IgnoreStatusCodes`.
- All offline except the B5 matrix; `go test -race ./pkg/...` and `TEST_MODE=offline go test ./test/c8y_api_test/...`. CLI: offline suites with no expectation changes.

## Implementation notes

### PR 5c (request safety)

- `core.UploadFileOptions.Validate` (a value-receiver method returning `ErrNoUploadSource`) is the pre-flight check, so the eight methods share one line instead of repeating `IsZero` and `op.Failed`. `applications.Upload` and `microservices.Upload` check before the reference is resolved, so no lookup request is sent either.
- `applications/versions.Create` reads the file through `File.GetReader()`, but an explicit `Reader` still wins over `FilePath`: `CreateFromFile` sets `FilePath` to the URL it downloaded from, which must not be opened as a path.
- `TestZeroUploadOptions` accepts two kinds of exception: methods that succeed without a file by design (`skips`: the repository `Create`, `GetOrCreate` and `Upsert`, `managedobjects.CreateWithBinary`) and methods that fail with a validation error of their own on the parent reference (`CreatePatch`, `CreateVersion`, `DeleteAndCreate`, `dataprep` `Deploy`). `DeleteAndCreate` sends its lookup request before it fails, so the table does not require "no request" for that kind.
- `TestNoFieldNamesInQuery` only compares query keys with Go field names. The probe of the design that also failed on a `url:"-"` value found in any query key was dropped: `logintokens.Create` sends its `Tenant` (tagged `url:"-"`) deliberately as `tenant_id`. `users.ResetPassword` joins the `url:"-"` shape exceptions (`TestServiceShape`) as a body-field exception.
- Giving the upload methods a one-byte reader in `statusProbeArgs` made `TestDryRunSendsNothing` reach them. It found that `configuration.Create` and `firmwareitems.Create` dropped `DryRun` and `Request` when they converted the managed object result, so a dry run of a create with a file was reported as `Skipped` without `DryRun`. Both conversions keep the two fields now. `configuration.Update` uploads the file for real in a dry run (`repoitem.UploadAndSetURL`, documented there) and is a permanent `dryRunExceptions` entry.
- 5c.5: go-c8y-cli v2.59.0 builds the query of `devicegroups list`, `smartgroups list` and `deviceprofiles list` from a static filter (`has(c8y_IsDeviceGroup)`, `type eq 'c8y_DynamicGroup'`, `type eq 'c8y_Profile'`) and the flags, so it never sent an empty `query=`. `omitempty` is added to the three `ListOptions.Query` fields.
- 5c.7: the CLI upload commands stop with exit 101 `--file is required` before an SDK call (`tests/offline/common/upload_without_file.yaml`). go-c8y-cli v2.59.0 had no such check (it sent the request without the file, or panicked for `binaries update` and `events updateBinary`); the difference predates 5c and is listed in the CLI breaking-change candidates.

## Implementation notes

- PR 5g: the count in the probe was 168 types, functions and methods and 76 vars and consts. The rule as written finds 167 and 85: the probe counted a trailing comment (`StatusOK Status = "OK" // ...`) as a doc comment, which godoc does not show, and the rule does not either. All 252 have a doc comment now. Package `spec` (generated from the OpenAPI document) and `internal` directories stay outside the rule, as in the other surface rules.
- PR 5g: the doc comment of `Client.SetBaseURL` sat on the unexported `registerMiddleware`; it was moved, not copied.
- PR 5g: `TestExceptionTablesArePermanent` was added for 5z.1, because `uploadExceptions` is the one table which is not run through `checkExceptions`. Task 5g.4 (Q3 answer a) needed only the wording of R7 ("four methods, three reasons"): the reasons of the shape test and the text of the doc agree.
