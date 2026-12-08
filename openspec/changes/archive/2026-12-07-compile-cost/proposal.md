## Why

The SDK makes every package that uses it slow to compile, and go-c8y-cli has 128 command packages that each pay that cost. The go-c8y-cli PR build keeps all 11 GoReleaser targets (user decision), so the build time has to come down at the source. Measured on 2026-12-06 with Go 1.27.0 on darwin/arm64, go-c8y origin/v2 at 2da1f619 and go-c8y-cli origin/v3 at c2d010a68 (which pins 2da1f619):

1. **A cold CLI build costs 454 CPU-s, and 73% of it is the command packages.** `go build -trimpath ./cmd/c8y` for linux/amd64 (CGO_ENABLED=0, fresh GOCACHE, `-p 8`) took 454 CPU-s (repeat 445) and 66 s wall. pkg/cmd: 128 packages, 306 CPU-s, median 2.47 CPU-s per package. The SDK's own 124 packages: 48 CPU-s. Each command package pays about 2.2 CPU-s just for naming `*api.Client`.
2. **The probe package compiles 3,940 functions for one line of code.** pkg/c8y/internal/compilecost/probe only reads `c.BaseURL()`. 3,772 of its functions are generic: `op.Result` 2,856 functions and 813 KB of 1.0 MB of text, `pagination.Iterator` 632, `stream.Stream` 72. There are 106 `Result[T]` instantiations but only 12 shapes.
3. **Root cause: the importer compiles every method of every reachable instantiation again.** Go 1.27's unified-IR importer reads a named type's whole method set eagerly and, for a generic instantiation, queues every method body for compilation in the importing package (cmd/compile/internal/noder reader.go:862, :1210, :1371). Reachability follows the type graph: `api.Client` names every service, every service method names its `op.Result[X]` and `*pagination.Iterator[X]`, and each of those pulls all of its methods. A synthetic module shows that unexported fields, accessors and interfaces between client and services do not cut the path.
4. **Inlining copied the expensive part once per type instead of once per shape.** `Items`, `Seq` and `Documents` only return a closure, so their shape bodies are inlined into the per-type wrapper, and each inlined copy brings its own copy of the closure: `Items.func1` 371 copies, `Documents.func1` 260, `Seq.func1` 263. That is 894 functions and 41% of the probe's text for 12 shapes.

Source: the compile-cost research of 2026-12-06 (prototype branches `r5-cost/p1-noinline`, `r5-cost/p2-thin-methods`, `r5-cost/p3-fewer-methods` in go-c8y and `r5-cost/p3-cli` in go-c8y-cli; raw measurements and scripts in the session scratchpad). docs/maintainers/V2_STABILIZATION_REVIEW.md §6 (generic methods, Go 1.27) adopted generic methods; this change keeps their cost in check. pkg/c8y/op/doc.go already explains why `Result` methods are expensive.

## What Changes

- Not breaking: every closure-returning method of `op.Result`, `pagination.Iterator` and `stream.Stream`, and every `Result` method with a non-trivial body, becomes a one-line call into a `//go:noinline` function, non-generic where possible. A helper that returns a closure is `//go:noinline` too. No signature changes; 0 call sites change in the SDK or the CLI.
- **BREAKING** (before v2.0.0; maintainer decision Q4): `Result` loses six methods. Recommended: `IsError` and `IsNotFound` are removed (one answer each: `r.Err != nil` and `api.IsNotFound(r.Err)`), and `IsSuccess`, `IsDeferred`, `IgnoreStatusCodes` and `Seq` become generic package functions `op.IsSuccess(r)`, `op.IsDeferred(r)`, `op.IgnoreStatusCodes(r, codes...)` and `op.Seq(r)`. `Result` keeps nine methods: `Unwrap`, `Items`, `First`, `Collect`, `Execute`, `IgnoreNotFound`, `IgnoreConflict`, `Documents` and `RawBody` (plus the generic methods `Map`, `FlatMap`, `Decode` and `IterAs`, which cost nothing until called).
- Guards in pkg/c8y/internal/compilecost: the function budget goes from 4,175 to 2,950 (after PR 5a) and 2,150 (after PR 5b); a new text-size budget (420 KB, then 330 KB); a new check that fails when the closure of a generic method is compiled more times than there are shapes, and names the method.
- pkg/c8y/op/doc.go: the rule "everything a caller asks of a result is a method" becomes "a method only when callers need it on most results, and every method stays thin".
- go-c8y-cli: `-gcflags=all=-dwarf=false` in .goreleaser.yml (the release already links with `-s -w`), and a test that keeps the function count of one command package within a budget.

## Measured effect

| | probe functions | probe text | probe compile | cold CLI build (linux/amd64) | wall | pkg/cmd median |
|---|---|---|---|---|---|---|
| baseline (2da1f619) | 3,940 | 1.0 MB | 2.1 CPU-s | 454 CPU-s | 66 s | 2.47 CPU-s |
| P1 noinline closures | 2,894 | 0.51 MB | 1.13 CPU-s | 287 CPU-s (-37%) | 44 s | 1.31 CPU-s |
| P2 = P1 + thin methods (PR 5a) | 2,870 | 411 KB | 0.85 CPU-s | 237 CPU-s (-48%) | 35 s | 0.99 CPU-s |
| P3 = P2 + six methods gone (PR 5b) | 2,081 | 315 KB | 0.62 CPU-s | 205.5 CPU-s (-55%; repeat 198) | 30 s | 0.77 CPU-s |
| P3 + `-dwarf=false` (CLI PR 5a) | | | 0.53 CPU-s | 181 CPU-s (-60%) | | |

The DWARF flag alone saves 4% at baseline (454 to 435) and 12% on P3 (205.5 to 181). Across the 11 GoReleaser targets of a PR build that is roughly 454 x 11, about 5,000 CPU-s, down to about 2,000 CPU-s. The machine was shared during the later runs (load average 12-36), so CPU-seconds carry about ±3% noise.

## API before and after (PR 5b, recommended option)

| Before | After |
|---|---|
| `if res.IsError() {` | `if res.Err != nil {` |
| `if res.IsNotFound() {` | `if api.IsNotFound(res.Err) {` (also true for a not-found lookup error) |
| `if res.IsSuccess() {` | `if op.IsSuccess(res) {` |
| `res.Request != nil \|\| res.IsDeferred()` | `res.Request != nil \|\| op.IsDeferred(res)` |
| `client.Events.Update(ctx, id, o).IgnoreStatusCodes(404, 409)` | `op.IgnoreStatusCodes(client.Events.Update(ctx, id, o), 404, 409)` |
| `for o := range loginOptions.Seq() {` | `for o := range op.Seq(loginOptions) {` |

`IgnoreNotFound()` and `IgnoreConflict()` stay methods, so the common opt-ins of rule R10 still chain. `Iterator.Seq()` stays a method: after PR 5a the whole `Iterator` method set costs 26 KB of text, so removing it would save 1 to 2 CPU-s.

## Capabilities

### New Capabilities
- `compile-cost`: how much code the SDK forces into a package that uses it: thin generic methods, the budgets that guard them, and the CLI-side guard.

### Modified Capabilities
- `generic-helpers`: `Seq` of a result becomes the package function `op.Seq` (PR 5b).
- `service-shape`: rule R10 names `op.IgnoreStatusCodes(r, ...)` instead of the method (PR 5b).

## Impact

- SDK PR 5a: pkg/c8y/op (result.go, result_generic.go, documents.go, raw_body.go, doc.go), pkg/c8y/api/pagination (iterator.go, documents.go), pkg/c8y/stream/stream.go, pkg/c8y/internal/compilecost. No exported API change.
- SDK PR 5b: pkg/c8y/op and the call sites: 39 outside tests and 135 in tests and examples, 62 files (counted on the prototype). docs/API_DESIGN.md (the `IsSuccess` paragraph at :127, R10 at :577 and :797), README, CHANGELOG migration table.
- go-c8y-cli PR 5a: pin bump with no code change, `.goreleaser.yml` (one flag), a new compile-cost test. PR 5b: 6 call sites in 6 files (pkg/c8ylogin/legacyflow.go, pkg/c8ystream/adapt.go, pkg/cmd/inventory/parents/get_get.manual.go, pkg/cmd/sessions/create/create.manual.go, pkg/repodetails/versionlookup.go, pkg/testing/mocksession/mocksession.go: four `Seq()` and two `IsDeferred()`). No CLI request, output or exit code changes.
- Not changed: the go-c8y-cli package layout (one package per command group, go-c8y-cli PR #777) and the `client.Alarms.List(...)` style of the SDK.

## Questions for the maintainer

Answered on 2026-12-07: **Q4 (c)**.

**Q4. Which `Result` methods become package functions or go away (PR 5b)?** Each method removed saves about 131 functions per importing package and about 5 CPU-s on the cold CLI build; the six together take the build from 237 to 205.5 CPU-s.

- (a) Keep all methods (PR 5a only). No API change; the CLI build stays at about 237 CPU-s (-48%).
- (b) The six as prototyped: `op.IsDeferred`, `op.IsSuccess`, `op.IsError`, `op.IsNotFound`, `op.IgnoreStatusCodes`, `op.Seq`. Measured 205.5 CPU-s.
- (c) Recommended: as (b), but remove `IsError` and `IsNotFound` outright instead of adding functions. `IsError` is `Err != nil || Status == StatusFailed`; after followup-fixes PR 5d every failed result has `Err` set (B8), so it is `Err != nil`. `IsNotFound` checks only `HTTPStatus == 404` while `api.IsNotFound(r.Err)` also matches a lookup error; two answers to one question is what honest-results removed for `IsRetryable`. Same saving as (b), two exported functions fewer.

Tasks 5b.* depend on the answer. With (a), PR 5b and the two MODIFIED deltas (`generic-helpers`, `service-shape`) are dropped, and the budgets stay at the PR 5a values.
