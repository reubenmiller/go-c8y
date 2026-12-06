# compile-cost Specification

## Purpose
How much code the SDK forces into a package that uses it: thin generic methods, the budgets that guard them, the small method set of `op.Result` (the rest are functions of `op`), and the go-c8y-cli guards. Applied by the archived change compile-cost.
## Requirements
### Requirement: Generic methods stay thin
Every method of `op.Result[T]`, `pagination.Iterator[T]` and `stream.Stream[T]` that returns a closure, and every method of `op.Result[T]` with more than a field read or a single comparison, SHALL be a one-line call into a function marked `//go:noinline`. A function that returns a closure and is called from such a method SHALL be marked `//go:noinline`, whether it is generic or not. The logic of `Result.Documents` SHALL live in an unexported function that is not generic. No exported signature SHALL change because of this rule.

#### Scenario: Closure compiled once per shape
- **WHEN** `TestCompiledFunctionBudget` inspects the probe package's export file
- **THEN** no method of `op.Result`, `pagination.Iterator` or `stream.Stream` has more closure symbols than its type has distinct `go.shape` instantiations in the probe

#### Scenario: A directive is removed
- **WHEN** a contributor removes `//go:noinline` from `Result.Items`
- **THEN** `TestCompiledFunctionBudget` fails and its message names `op.Result.Items`, the number of closure copies and the number of shapes

#### Scenario: Callers are unchanged
- **WHEN** go-c8y-cli v3 is built against the SDK after this rule is applied, with no code change
- **THEN** it compiles, and its offline suites pass with no expectation change

### Requirement: Compile cost budgets
`TestCompiledFunctionBudget` SHALL fail when the probe package (one function that reads `c.BaseURL()` from an `*api.Client`) compiles more functions than the function budget, or more text bytes (the summed sizes of its `T` and `t` symbols) than the text budget. After PR 5a the budgets SHALL be 2,950 functions and 420 KB; after PR 5b, 2,150 functions and 330 KB. A raise SHALL be recorded in the test with the reason and the measured count.

#### Scenario: Within budget
- **WHEN** `go test ./pkg/c8y/internal/compilecost` runs without `-short` after PR 5b
- **THEN** it logs at most 2,150 functions and at most 330 KB of text, and passes

#### Scenario: A new method on Result
- **WHEN** a contributor adds a non-generic method to `op.Result[T]`
- **THEN** the function count rises by about one function per `Result` instantiation and the test fails with a message that points to the op package documentation

### Requirement: Result keeps a small method set
`op.Result[T]` SHALL have exactly these non-generic methods: `Unwrap`, `Items`, `First`, `Collect`, `Execute`, `IgnoreNotFound`, `IgnoreConflict`, `Documents` and `RawBody`, plus the generic methods `Map`, `FlatMap`, `Decode` and `IterAs`. Package `op` SHALL provide `IsSuccess[T any](r Result[T]) bool`, `IsDeferred[T any](r Result[T]) bool`, `IgnoreStatusCodes[T any](r Result[T], codes ...int) Result[T]` and `Seq[T any](r Result[T]) iter.Seq[T]` with the behaviour of the removed methods. `Result` SHALL NOT have the methods `IsError`, `IsNotFound`, `IsSuccess`, `IsDeferred`, `IgnoreStatusCodes` or `Seq`, and package `op` SHALL NOT export the functions `IsError` or `IsNotFound`. `TestAPISurfaceRules` SHALL check the method set.

#### Scenario: Removed method
- **WHEN** user code calls `res.IsError()` against the v2.0.0 release
- **THEN** it does not compile, and the CHANGELOG names `res.Err != nil` as the replacement

#### Scenario: Ignore listed status codes
- **WHEN** a caller uses `op.IgnoreStatusCodes(client.Events.Update(ctx, "999", events.UpdateOptions{}), 404, 409)` and the fake server answers 404
- **THEN** `Err` is nil, `HTTPStatus` is 404 and `Status` is `op.StatusSkipped`, as the method returns after followup-fixes PR 5d (B8)

#### Scenario: Deferred result
- **WHEN** a caller builds a deferred `Delete` with `api.WithDeferredExecution(ctx, true)`
- **THEN** `op.IsDeferred(res)` is true, `op.IsSuccess(res)` is false, and after `res.Execute(ctx)` `op.IsDeferred` is false

#### Scenario: Method set check
- **WHEN** a contributor adds the method `IsRetryable()` to `op.Result[T]`
- **THEN** `TestAPISurfaceRules` fails and names the method

### Requirement: go-c8y-cli guards its own compile cost
go-c8y-cli's GoReleaser builds SHALL pass `-gcflags=all=-dwarf=false`, and only GoReleaser SHALL pass it. go-c8y-cli SHALL have a test that counts the functions of one command package (`pkg/cmd/alarms`) with `go list -export` and `go tool nm`, and fails when the count is over a budget recorded in the test.

#### Scenario: Release build flags
- **WHEN** `goreleaser build --snapshot` runs for any of the 11 targets
- **THEN** the compile commands carry `-dwarf=false` and the link keeps `-s -w`

#### Scenario: A CLI change pulls in more generics
- **WHEN** a shared CLI type starts naming a new SDK generic type with many methods
- **THEN** the command-package budget test fails and reports the count and the budget

