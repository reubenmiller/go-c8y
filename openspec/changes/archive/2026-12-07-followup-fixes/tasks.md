Each numbered group is one SDK PR into `v2` and, where noted, one go-c8y-cli PR into `v3` pinned to the SDK PR head (same merge and check routine as the round 4 changes). All groups start after compile-cost PR 5a. 5c, 5e and 5f touch different packages and may run in parallel (at most three at a time); 5d goes before compile-cost PR 5b; 5g goes last, after compile-cost PR 5b, so the comments describe the final API. 5h exists only if Q1 is answered b or c.

## 5c. Request safety: uploads and query strings (SDK PR 5c, size S)

- [x] 5c.1 B1: `core.ErrNoUploadSource`; a pre-flight check returning `op.Failed(core.ErrNoUploadSource, false)` in the eight panicking methods, in `binaries.Update` and `eventbinaries.Update`, and in `Client.Request` for a form file without a reader; the defensive `ReaderError` in `NewMultiPartFile` and `NewMultiPartFileFields`; `applications/versions.Create` uses `File.GetReader()`
- [x] 5c.2 B1 class test `TestZeroUploadOptions` (subprocess, every method whose options hold upload fields, exception table for the documented skips); `needsUpload` no longer excludes methods from `statusProbeArgs` (the probes pass a one-byte reader)
- [x] 5c.3 B2: `users.ResetPassword` sends only `tenantId` in the query (`SetQueryParam`) and tags the body fields `url:"-"`; `url:"-"` on `applications.ListByTenantOptions.Tenant` and `ListByOwnerOptions.Tenant`
- [x] 5c.4 B2 class tests: `TestNoFieldNamesInQuery` (strict probe, including pointer, time and enum fields and the methods that resolve first) and the go/ast query-tag rule in `TestAPISurfaceRules`
- [x] 5c.5 B2 sibling: compare what v2.59.0 sent for `devicegroups list`, `smartgroups list` and `deviceprofiles list` with an empty query; add `omitempty` to their `ListOptions.Query` only if v2.59.0 did not send `query=`
- [x] 5c.6 Offline tests for every scenario of the two service-shape requirements; CHANGELOG (security fix for `ResetPassword`)

## 5c (CLI). Pin (CLI PR 5c, size S)

- [x] 5c.7 Pin the SDK PR 5c head; add a test that `c8y binaries create` without `--file` (and the other upload commands) stops with a usage error before an SDK call; confirm again that the CLI calls neither `ResetPassword` nor `ListByTenant`/`ListByOwner`
- [x] 5c.8 Offline suites with no expectation changes

## 5d. Honest failures: Retryable and Status (SDK PR 5d, size S)

- [x] 5d.1 B6: `bodydoc.Build` returns false for the `Apply` error and `core.IsTemporary(err)` for the `ResolveRef` error; internal `httpcore.FailedBefore[T]`; replace the literal `true` at the create, resolver and upload sites (about 45)
- [x] 5d.2 B6 class test (`Retryable == core.IsTemporary(Err)` over the probes plus one marshal failure per create path) and the go/ast rule against a literal `true` in `op.Failed`
- [x] 5d.3 B8: `op.FailedWithStatus`; fix `certificateauthority.Get` and `Delete`, the five literals of `applications/versions`, `ui/applicationplugins.ListPlugins` and `microservices/service_users.go:35`
- [x] 5d.4 B8: `IgnoreStatusCodes` sets `StatusDuplicate` (409) or `StatusSkipped` and `Idempotent` when it clears an error
- [x] 5d.5 B8 class tests: status probes with 404, 409 and a new 500 server (both directions of "error implies Failed or Partial" and "Failed implies error"); the go/ast rule against `op.Result` literals with `Err` outside package `op`
- [x] 5d.6 Offline tests for every scenario of the result-semantics delta; docs/API_DESIGN.md (`Retryable`, the `IgnoreStatusCodes` status); CHANGELOG
- [x] 5d.8 (follow-up PR 5d2) B6: the `ResolveBodyRefs` error of `bodydoc.Build` and of the bulk operations, notification2 and registration create calls is `Retryable == core.IsTemporary(Err)`; the go/ast rule has no `ResolveBodyRefs` exception; `TestResolverFailureRetryable` covers body references (503, refused connection, 404, 403); design D6 Implementation note

## 5d (CLI). Pin (CLI PR 5d, size S)

- [x] 5d.7 Pin the SDK PR 5d head; check whether any command prints `Result.Status` for a missing certificate authority, and if so record `OK` -> `Failed` in docs/proposals/BREAKING_CHANGE_CANDIDATES.md; offline suites with no expectation changes

## 5e. Stream close race and example results (SDK PR 5e, size S)

- [x] 5e.1 B3: re-check `isClosed()` in both `ctxErr` branches of `core.step`
- [x] 5e.2 B3: deterministic hook-context tests for both branches next to the 200-run loop; `go test -race -count=3 ./pkg/c8y/stream/...`
- [x] 5e.3 B3: check pkg/c8y/notification2 and pkg/c8y/api/realtime for their own close-then-cancel order; fix and test the same way if found
- [x] 5e.4 B7: check the result of the five setup calls (alarms, operations, pagination, users x2); the go/ast Example rule over pkg, examples/ and the Go blocks of README.md and docs/, with a negative fixture
- [x] 5e.5 Offline tests for the realtime-streams and public-surface (examples) scenarios

## 5e (CLI). Pin and the realtime exit code (CLI PR 5e, size S)

- [x] 5e.6 (depends on Q2) With answer a: extend `realtimeConnectError` with `ErrHandshakeFailed` and `ErrServerNoReconnect`, map the error yielded in the `Documents()` loop (pkg/c8ystream/realtime.go:165), test with the fake realtime server that rejects the handshake after a reconnect (exit code 100), add the case to test-cli-realtime, record it in docs/proposals/BREAKING_CHANGE_CANDIDATES.md. With answer b: only a test that pins the default exit code
- [x] 5e.7 Pin the SDK PR 5e head; offline suites with no other expectation changes

## 5f. Inventory filters with a query (SDK PR 5f, size M)

- [x] 5f.1 B5: the live matrix test (parameters x {`q`, `query`}) and the deterministic `text` check in test/c8y_api_test; it runs in the PR's `test-live` job (no manual run against a tenant); copy its log into the PR description
- [x] 5f.2 B5: one fold helper; `agents.List`, and `managedobjects.List` and `Count` with `DeviceQuery`, fold `Type` and `FragmentType` into `q`; dry-run tests
- [x] 5f.3 B5: apply the outcome rules of design.md D5 to every parameter the matrix measures (fold, keep, or validation error); turn the `text` log into an assertion
- [x] 5f.4 B5 (depends on the matrix): if `text` is ignored with `q`, remove `devices.ListOptions.Text` (**BREAKING**) and point its godoc users to `ManagedObjects.List`; otherwise document it
- [x] 5f.5 Offline tests for the service-shape list scenarios; docs/API_DESIGN.md (inventory family) and the options godoc; CHANGELOG; docs/ROADMAP_AFTER_V2.md drops the `q` open question

## 5f (CLI). Pin (CLI PR 5f, size S)

- [x] 5f.6 Pin the SDK PR 5f head; a test that `agents list`, `inventory list`, `inventory count` and `inventory find` never pass a filter together with `Query` or `DeviceQuery`; if 5f.4 removed `devices.ListOptions.Text`, confirm the CLI never set it; offline suites with no expectation changes

## 5g. Doc comments everywhere (SDK PR 5g, size M, docs only; may be split by package group)

- [x] 5g.1 B4: doc comments for the 168 exported types, functions and methods (pagination, api/notification2, api/core and microservices first) and the 76 vars and consts
- [x] 5g.2 B4: invert the doc rule (every public directory, allow-list empty, vars and consts included) with a negative fixture
- [x] 5g.3 Read the godoc of the packages touched by round 5 once more (compile-cost PR 5b and 5c-5f) so the comments describe the final API
- [x] 5g.4 (depends on Q3) With answer a: check that docs/API_DESIGN.md R7 and the three `permanent:` reasons in service_shape_exceptions_test.go agree. With answer b: a separate SDK and CLI PR pair that moves the identifier to `ref` and updates the CLI call sites, the exception table and the docs

## 5h. Resend after a 401 renewal (SDK PR 5h, size M) (only if Q1 is answered b or c; Q1 was answered a, so there is no PR 5h)

- [x] 5h.1 (depends on Q1) The 401 branch of `tokenRenewalRetry` without the `idempotentMethods` gate (behind a `ClientOptions` switch for answer c), keeping the `Attempt` guard, the context-credentials branch, `ErrTokenRevoked` and the gate for bodies that cannot be replayed; the tests of design.md D9; docs/API_DESIGN.md:726, docs/ROADMAP_AFTER_V2.md, CHANGELOG
- [x] 5h.2 (depends on Q1) CLI: with answer b, keep v2.59.0 behaviour (switch it off) or record the change in docs/proposals/BREAKING_CHANGE_CANDIDATES.md, as the maintainer decides; with answer c, no CLI change

## 5z. Close

- [x] 5z.1 All PR pairs merged; the exception tables hold only `permanent:` entries; archive this change (the deltas become part of the main specs)
