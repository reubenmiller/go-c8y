Each numbered group is one SDK PR into `v2` and one go-c8y-cli PR into `v3` pinned to the SDK PR head (same merge and check routine as the round 4 changes). PR 5a goes first in round 5: it has no API change and the largest gain. PR 5b starts after the maintainer answers Q4 (proposal.md) and after followup-fixes PR 5d is merged (both change pkg/c8y/op, and option c relies on B8). The prototypes are the starting point: go-c8y branches `r5-cost/p1-noinline`, `r5-cost/p2-thin-methods`, `r5-cost/p3-fewer-methods`, go-c8y-cli branch `r5-cost/p3-cli`.

## 5a. Thin generic methods and guards (SDK PR 5a, size S)

- [x] 5a.1 `//go:noinline` on `Result.Items`, `First`, `Seq`, `Collect`, `Documents`; `Iterator.Seq`, `Pages`, `Collect`, `Documents`; `Stream.Items`, `Documents`; each with a one-line comment that points to pkg/c8y/internal/compilecost (from P1)
- [x] 5a.2 `//go:noinline` on `Result.Execute`, `IgnoreNotFound`, `IgnoreConflict`, `IgnoreStatusCodes`, `IsSuccess`, `RawBody`; move the body of `Result.Documents` into the unexported, non-generic, `//go:noinline` `documents(err, skip, status, value)` (from P2)
- [x] 5a.3 `TestCompiledFunctionBudget`: function budget 2,950; text budget 420 KB (arm64; 540 KB elsewhere, see the Implementation note in design.md) (`go tool nm -size`); closure-copy check per method of `Result`, `Iterator` and `Stream` against the number of `go.shape` instantiations, with a message that names the method; replace the comment history with one paragraph giving the numbers and Go version of this change
- [x] 5a.4 Negative test of the closure check on a small fixture package (a generic type whose closure-returning method has no directive)
- [x] 5a.5 Keep the `Items`/`Documents` micro-benchmark as `BenchmarkResultItems` and `BenchmarkResultDocuments` in pkg/c8y/op
- [x] 5a.6 pkg/c8y/op/doc.go: add the thin-method rule and the measured effect; same paragraph in docs/API_DESIGN.md next to the `Result` section; CHANGELOG (performance, no API change)
- [x] 5a.7 `go test -race ./pkg/...` and `TEST_MODE=offline go test ./test/c8y_api_test/...` unchanged

## 5a (CLI). Pin, release flags and guard (CLI PR 5a, size S)

- [x] 5a.8 Pin the SDK PR 5a head; build with no code change
- [x] 5a.9 `.goreleaser.yml`: add `-gcflags=all=-dwarf=false` to the `flags` of the shared build defaults; `goreleaser check` passes; confirm in a snapshot build log that the compile commands carry `-dwarf=false` (this task does not depend on the SDK and may land first)
- [x] 5a.10 Command-package budget test (`pkg/cmd/alarms`, `go list -export` plus `go tool nm`), budget = count measured in the PR plus 5%, skipped with `-short`; record the count and the cold-build CPU time of linux/amd64 (measured as in design.md Context, one build at a time) in the PR description
- [x] 5a.11 Offline suites with no expectation changes

## 5b. Fewer methods on Result (SDK PR 5b, size M) (depends on Q4)

- [ ] 5b.1 (Q4) Apply the chosen option. For option c: remove `IsError` and `IsNotFound`; add `op.IsSuccess`, `op.IsDeferred`, `op.IgnoreStatusCodes` and `op.Seq` with the behaviour of the methods; remove the four methods (P3, minus the two functions)
- [ ] 5b.2 Rewrite the SDK call sites (39 outside tests, 135 in tests and examples, 62 files on the prototype); the prototype's rewriter (tools/rewritecall in the research scratchpad) is a starting point, not a committed tool
- [ ] 5b.3 The R10 rule in `TestAPISurfaceRules` also catches `return op.IgnoreStatusCodes(...)` in an exported service method; add the `Result` method-set check of the `compile-cost` delta
- [ ] 5b.4 Lower the budgets to 2,150 functions and 330 KB
- [ ] 5b.5 Offline tests for each scenario of the `compile-cost`, `generic-helpers` and `service-shape` deltas
- [ ] 5b.6 Docs: pkg/c8y/op/doc.go (the method rule), docs/API_DESIGN.md (`IsSuccess` at :127, R10 at :577 and :797), README, CHANGELOG migration table (the six rows of proposal.md)

## 5b (CLI). Follow the method set (CLI PR 5b, size S) (depends on Q4)

- [ ] 5b.7 Rewrite the 6 call sites (four `Seq()` to `op.Seq(...)`, two `IsDeferred()` to `op.IsDeferred(...)`; files listed in proposal.md, Impact), as in `r5-cost/p3-cli`
- [ ] 5b.8 Lower the command-package budget to the new count plus 5%; record the cold-build CPU time in the PR description
- [ ] 5b.9 `go vet ./...`, tests of the touched packages, offline suites with no expectation changes

## 5x. Close

- [ ] 5x.1 Both PR pairs merged (or 5b dropped by Q4 option a); archive this change (the `compile-cost` capability becomes a main spec)
