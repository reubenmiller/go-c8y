## Context

- Measured on 2026-12-06 with Go 1.27.0 on darwin/arm64 (10 cores), go-c8y origin/v2 at 2da1f619, go-c8y-cli origin/v3 at c2d010a68. The cold CLI build is `go build -trimpath ./cmd/c8y` for linux/amd64 with `CGO_ENABLED=0`, a fresh GOCACHE, `-p 8`, and a toolexec wrapper that records the CPU time of each compile. The `-debug-actiongraph` split agrees with the toolexec split (pkg/cmd 309 of 446 CPU-s).
- The probe (pkg/c8y/internal/compilecost/probe) holds one function that reads `c.BaseURL()` from an `*api.Client`. `TestCompiledFunctionBudget` counts its `T`/`t` symbols with `go tool nm` on the export file; the budget is 4,175 today. The research counted 3,940 functions with Go 1.27.0 (the budget comments were written with earlier toolchains).
- With `-bench`, 83% of the probe's compile time is `be:compilefuncs` at 3,219 functions/s, so the number of functions and their size are what costs, not type checking.
- Where the functions come from (probe at 2da1f619): `op.Result` 2,856 functions and 813 KB of a 1.0 MB text total; `(*pagination.Iterator)` 632 and 89 KB; `(*stream.Stream)` 72; `op.ToSlice`/`WithMeta` 48; other generic code 164; non-generic 168. 106 `Result[T]` instantiations share 12 shapes; there are 43 `Iterator` instantiations.
- Mechanism (Go 1.27, `$(go env GOROOT)/src/cmd/compile/internal/noder`):
  1. Reading a named type reads its whole method set (reader.go:862). For a generic instantiation `funcExt` sets `name.Defn` (reader.go:1210: the instantiation may be new to this package, so it is compiled again), `addBody` queues every method body (reader.go:1371) and `readBodies` appends them to `target.Funcs` (unified.go:280). The per-type dictionary wrapper and the `go.shape` body are both compiled, marked dupok, and the linker drops the duplicates. `needWrapper` never trusts an imported generic (`importedDef`, the TODO at reader.go:4013), so the pointer wrappers are emitted as well.
  2. Reachability follows the type graph. `api.Client`'s fields, exported or not, are every `*svc.Service`; each service's method set is read; its signatures name `op.Result[jsonmodels.X]` and `*pagination.Iterator[X]`; each instantiation pulls all its methods; the bodies pull more generics (`Collect` pulls `ToSlice[T]`, the `Ignore*` methods pull `WithMeta[T]`).
  3. A synthetic module (10 model types, one service with 10 methods returning `Result[Mi]`, `Result` with 5 methods) gives 180 functions for an exported service field, an unexported field with an accessor, a field of an interface type, an unexported field with a package-level accessor, and a call to one method of a service obtained from a function. Only a client with no type path to the services gives 0.
- The `-dwarf=false` and per-package numbers are in the proposal's table. Prototype patches: go-c8y `r5-cost/p1-noinline` (7183040e), `r5-cost/p2-thin-methods` (19fce6cb), `r5-cost/p3-fewer-methods` (c9cff005); go-c8y-cli `r5-cost/p3-cli` (702b89254). `go test -short ./pkg/...` passes on the P3 tree and `go vet ./...` is clean in both repositories.

## Goals / Non-Goals

**Goals:**
- Cut the per-package cost of using the SDK without changing what a caller writes (PR 5a), then take the remaining method-set saving while the API can still change (PR 5b).
- Make the saving hard to lose: a removed `//go:noinline` or a new fat method fails a test with a message that names it.
- Bring the go-c8y-cli PR build (11 targets) down by more than half.

**Non-Goals:**
- Changing how services are reached (`client.Alarms.List(...)` stays). See D6.
- Merging go-c8y-cli command packages. See D6.
- Shrinking the `Iterator` and `Stream` method sets. After PR 5a they cost 417 and 63 functions but only 26 KB and 6 KB of text; the gain is 1 to 2 CPU-s at most.
- Tracking the Go compiler. If a later Go release stops recompiling imported instantiations, the budgets go down on their own and the directives stay harmless.

## Decisions

### D1 Thin generic methods (PR 5a, no API change)

Rule: a method of a generic type is a one-line call into a `//go:noinline` function, preferably a non-generic one. A function that returns a closure is always `//go:noinline`, generic or not, because an inlined copy brings its own copy of the closure.

- `//go:noinline` on the closure-returning methods: `Result.Items`, `First`, `Seq`, `Collect`, `Documents`; `Iterator.Seq`, `Pages`, `Collect`, `Documents`; `Stream.Items`, `Documents`. Each closure is then compiled once per shape (12 for `Result`) instead of once per instantiation (106).
- `//go:noinline` on the `Result` methods with a body: `Execute`, `IgnoreNotFound`, `IgnoreConflict`, `IgnoreStatusCodes`, `IsSuccess`, `RawBody`.
- The body of `Result.Documents` moves into `func documents(err error, skip bool, status Status, value any) iter.Seq2[jsondoc.JSONDoc, error]`, unexported, not generic and `//go:noinline`. Without the directive the prototype produced 130 copies of `op.documents.func1`, because the small helper was inlined into every wrapper.
- Trivial accessors (`Unwrap`, `Iterator.Items`, `Err`, `TotalCount`) stay as they are; inlining them is cheaper than a call.

Cost: one extra heap allocation per `Items()`/`Documents()` call (the closure and the captured `Result` escape), not per item. Micro-benchmark over a 3-item collection: `Items` 1,060 to 1,140 ns/op and 28 to 30 allocs; `Documents` 319 to 333 ns/op and 10 to 11 allocs. Negligible next to an HTTP request.

Measured: probe 3,940 to 2,870 functions, text 1.0 MB to 411 KB, export archive 18.1 MB to 13.0 MB; cold CLI build 454 to 237 CPU-s, wall 66 to 35 s.

Alternative: *P1 only (directives, no helper).* Rejected: P2's extra step (thin `Execute`, `Ignore*`, `IsSuccess`, `RawBody`, non-generic `documents`) takes the CLI build from 287 to 237 CPU-s at no API cost.

### D2 Fewer methods on Result (PR 5b, BREAKING, maintainer decision Q4)

After D1, the cost left on `Result` is the dictionary wrapper of each method for each of the 106 instantiations (about 16 methods, 32 to 460 bytes each, because `Result` is a struct of about 200 bytes passed by value). A method costs every importing package about 131 functions whether it is called or not; a generic package function is only instantiated where it is called.

Recommended (Q4 option c):

| Method today | After | Why |
|---|---|---|
| `IsError()` | removed; `r.Err != nil` | same answer once every failed result has `Err` set (followup-fixes B8) |
| `IsNotFound()` | removed; `api.IsNotFound(r.Err)` | one answer, which also matches a lookup error |
| `IsSuccess()` | `op.IsSuccess(r)` | rarely called (CLI: 0 call sites) |
| `IsDeferred()` | `op.IsDeferred(r)` | rarely called (CLI: 2) |
| `IgnoreStatusCodes(codes...)` | `op.IgnoreStatusCodes(r, codes...)` | rarely called (CLI: 0); `IgnoreNotFound` and `IgnoreConflict` stay methods |
| `Seq()` | `op.Seq(r)` | rarely called (CLI: 4); `Items()` and `Collect()` are the main readers |

`Result` keeps `Unwrap`, `Items`, `First`, `Collect`, `Execute`, `IgnoreNotFound`, `IgnoreConflict`, `Documents` and `RawBody`. `Documents` and `RawBody` stay methods because go-c8y-cli reaches them through the `op.DocumentSource` and `op.RawBodySource` interfaces, which a package function cannot satisfy.

The op package doc changes from "everything a caller asks of a result is a method" to: a method is kept for what most callers ask of most results (unwrap, iterate, execute, the R10 opt-ins, the interface methods), every method stays thin (D1), and everything else is a package function. The section on compile cost stays and gains the numbers of this change.

Asymmetry accepted: `Iterator.Seq()` stays a method while `Result.Seq` becomes `op.Seq(r)`. The iterator's method set costs 26 KB after D1; renaming it for symmetry would break more code than it saves.

Measured (option b, same saving as c): probe 2,081 functions, text 315 KB, archive 10.1 MB, compile 0.62 CPU-s; cold CLI build 205.5 CPU-s (repeat 198), wall 30 s.

Alternatives:
- *Embed a non-generic metadata struct and promote its methods.* Rejected: a promoted method still costs 2 wrappers per type instead of 3 (synthetic: 20 instead of 30 for 10 types), and composite literals of `Result` change.
- *Pointer receivers.* Rejected: `client.X.Get(...).IgnoreNotFound()` stops compiling because a call result is not addressable.
- *One type-erased `Result` for all models.* Rejected: not idiomatic, and every typed accessor becomes a type assertion.

### D3 Guards (PR 5a, lowered again in PR 5b)

`TestCompiledFunctionBudget` gets three checks, all on the probe's export file:

1. **Function budget**: 2,950 after PR 5a (measured 2,870), 2,150 after PR 5b (measured 2,081). The comment history is replaced by one paragraph with the numbers of this change; later raises add a line as today.
2. **Text budget**: the sum of the sizes of the `T`/`t` symbols (`go tool nm -size`) at most 420 KB after PR 5a and 330 KB after PR 5b. A removed `//go:noinline` adds a few hundred small functions but tens of KB of text, so the function count alone barely notices it.
3. **Closure copies**: for each method of `op.Result`, `pagination.Iterator` and `stream.Stream`, the number of closure symbols (`.funcN`) attributed to it SHALL NOT exceed the number of distinct `go.shape` instantiations of its type in the probe. The failure names the method and the counts, for example `op.Result.Items: 106 closure copies for 12 shapes; is //go:noinline missing?`.

The test keeps running only without `-short` (it builds the api package). Its failure message points to the op package doc.

### D4 CLI: no DWARF in release builds (go-c8y-cli PR 5a)

Add `-gcflags=all=-dwarf=false` to the `flags` of the shared GoReleaser build defaults. The release already links with `-s -w`, which strips the DWARF the compiler produced; skipping it saves 4% at baseline and 12% on P3 (205.5 to 181 CPU-s). Stack traces use pclntab, not DWARF, so panics still print file and line. Only GoReleaser sets the flag: `go build`, `go test` and debugger builds keep DWARF. This is independent of the SDK and can land first.

### D5 CLI-side guard (go-c8y-cli PR 5a)

The SDK probe does not see CLI code that adds instantiations (a shared CLI type that names more SDK generics) or a CLI pin that skips the SDK guard. go-c8y-cli gets a test like the SDK's: it runs `go list -export` on one representative command package (`pkg/cmd/alarms`, which names `*api.Client` through the factory like every command package) and fails when its function count is over a budget set to the count measured in the PR plus 5%. It runs in the normal unit test job; with a warm cache it costs about one package compile. A wall-clock or CPU-time check in CI is rejected: the shared runners are too noisy for a stable threshold.

### D6 Rejected options

- **(d) Cut the type path from `api.Client` to the services** (`alarms.New(client).List(...)`, a CLI factory that never names `*api.Client`). Measured on P3: a package that names one service compiles 599 functions (0.21 CPU-s) against 2,081 (0.62 CPU-s), so about (0.62 - 0.22) x 128, roughly 50 CPU-s more on the CLI build. It would rewrite thousands of call sites in the SDK, its examples and the CLI, and is not how this SDK is used. Rejected.
- **(e) Merge the 128 command-group packages into 10 to 15.** After P3 the per-package SDK cost is 0.62 CPU-s, so the estimate is about 70 CPU-s, a third of what is left. Fewer, larger packages compile with less parallelism (worse wall time), incremental rebuilds get coarser, and the refactor undoes go-c8y-cli PR #777. Not prototyped; revisit only if the build is still too slow after this change. No CLI layout PR is planned.
- **(b) Shrink the `Iterator`/`Stream` method sets.** 1 to 2 CPU-s for a breaking change. Rejected.
- **Embedding, pointer receivers, a type-erased Result.** See D2.

## Risks / Trade-offs

- [A later edit drops a `//go:noinline`] -> D3 check 3 names the method; check 2 catches a fat method that has no closure.
- [The Go compiler changes how it imports generics] -> the budgets are upper bounds, so a better compiler passes; a worse one fails the test, which is what it is for. The comment in the test records the Go version of each measurement.
- [The predicates read less fluently as functions (PR 5b)] -> only the rarely used ones move (CLI: 6 call sites); the R10 opt-ins that chain most (`IgnoreNotFound`, `IgnoreConflict`) stay methods.
- [Measurements on a shared machine] -> about ±3% noise in CPU-s; the budgets are function counts and text bytes, which are deterministic for a given toolchain.

## Test strategy

- PR 5a: `go test ./pkg/c8y/internal/compilecost` (function budget 2,950, text budget 420 KB, closure check); a negative test of the closure check on a small fixture package that has a closure-returning generic method without the directive; `go test -race ./pkg/...` and the offline suite unchanged (no behaviour change); the benchmark of `Items`/`Documents` kept as a `Benchmark` in pkg/c8y/op.
- PR 5b: the budgets lowered to 2,150 and 330 KB; a compile test in pkg/c8y/op that the removed methods are gone (a `go vet`-style check in `TestAPISurfaceRules` over the method set of `Result`, listing the nine allowed methods plus the generic ones); offline tests for each scenario of the deltas.
- CLI PR 5a: the new command-package budget test; GoReleaser `check` in CI; the offline suites unchanged.
- CLI PR 5b: build, `go vet ./...`, the tests of the six touched packages, offline suites unchanged.

## Implementation note (PR 5a)

- The text budget depends on the architecture. The 420 KB figure was measured on darwin/arm64; on linux/amd64 and windows/amd64 the same 2,870 functions are 517,454 and 517,490 bytes (CI of PR 5a), so `TestCompiledFunctionBudget` uses 420,000 bytes on arm64 and 540,000 bytes everywhere else. The function budget (2,950) and the closure check do not depend on the architecture. PR 5b scales its 330 KB the same way (about 26% more on amd64, so 420 KB there).
- The function count of `pkg/cmd/alarms` in the CLI test is 3,098 (not the probe's 2,870), so the command-package budget is 3,253.
- Go's test cache does not see what the `go list` and `go tool nm` run by the test read, and the test binary does not depend on the SDK, so a cached pass hid a change of the SDK (also in CI, which restores the build cache). The test therefore stats every Go file, go.mod and go.sum of the module (`statModule`): go test records those, and a changed file invalidates the cached result. The CLI test does the same.
- The closure check matches the symbols of pointer methods in the form Go writes them, `pkg.(*Iterator[...]).Seq.func1`, so it covers `Iterator` and `Stream` and not only `Result`; the fixture has a type with pointer receivers (`PtrBox`) to keep it so. Removing the directive of `Stream.Items` stays under the function budget (2,879), so only this check catches it.

## Implementation note (PR 5b)

- Measured on darwin/arm64 with Go 1.27.0: the probe compiles 2,081 functions and 314,592 bytes of text, as on the prototype, so the budgets are 2,150 and 330 KB (arm64), and 420 KB elsewhere (the amd64 text is about 26% larger).
- The call sites were rewritten with the prototype's rewriter, driven by the type checker: 144 calls of `op.IsSuccess`, `op.IsDeferred`, `op.Seq` and `op.IgnoreStatusCodes` and the `IsError` calls (as `r.Err != nil`, or `assert.NoError` / `assert.Error` in tests) and the one `IsNotFound` call across 68 Go files. `op.Combine`, `Result.Map` and `Result.FlatMap` use `r.Err != nil` too.
- The R10 rule of `TestAPISurfaceRules` already matched any call named `IgnoreStatusCodes` in a `return`, qualified or not, so `return op.IgnoreStatusCodes(...)` is caught with no change to the rule; only its comment and its unit test (`TestAPISurfaceRules_FindsSwallowedStatus`) name the function. The method-set check is the new `TestAPISurfaceRules_ResultMethodSet` (reflection over `op.Result[int]`, so the generic methods are not part of it).
- `TestResultStatusAgreesWithErr` called `IgnoreStatusCodes` by reflection. A generic function cannot be called that way, so it now checks the two opt-ins that are methods (`IgnoreNotFound` for a 404, `IgnoreConflict` for a 409); `TestIgnoreStatusCodesStatus` covers the function directly.
