// Package op holds the result type of every SDK call, op.Result, and helpers
// for get-or-create, upsert and desired-state operations.
//
// # Methods and functions
//
// Read a result with a method, build one with a function:
//
//   - Everything a caller asks of a result is a method: r.IsError(),
//     r.IsSuccess(), r.IgnoreNotFound(), r.Items(), r.First(), r.Execute(ctx),
//     and so on.
//   - Everything that builds or prepares a result is a package function:
//     op.WithMeta(r, k, v), op.WithHTTPStatus(r, s), op.ExecuteOrDefer(ctx, r),
//     and so on. Mostly the SDK services call these, not their users.
//
// The split is not only a matter of style. Go compiles every method of a
// generic type for each of its instantiations, in every package that refers
// to them. The SDK has over a hundred Result instantiations reachable from
// api.Client, so each method on Result adds over a hundred functions to every
// package that imports the SDK, whether it calls the method or not. A package
// function is only compiled where it is called. The test in
// pkg/c8y/internal/compilecost keeps the count within a budget.
//
// # Thin methods
//
// A method of a generic type (Result, pagination.Iterator, stream.Stream) is a
// one-line call into a function marked //go:noinline, preferably one which is
// not generic. A function which returns a closure is always //go:noinline,
// generic or not: the shape body of such a method is small enough to be
// inlined into the wrapper of every instantiation, and each inlined copy
// brings its own copy of the closure, so the closure is compiled once per type
// (over a hundred times) instead of once per shape (12). This is why
// Result.Documents calls the unexported function documents, which is not
// generic. Trivial accessors (Unwrap, Err, TotalCount) stay as they are:
// inlining them is cheaper than a call.
//
// Measured with Go 1.27.0: a package which only reads c.BaseURL() from an
// *api.Client compiled 3,940 functions and 1.0 MB of code before this rule,
// and 2,870 functions and 411 KB (arm64; 517 KB on amd64) after it. The cost is one more heap
// allocation per call of Items or Documents (the closure), not per item;
// BenchmarkResultItems and BenchmarkResultDocuments measure it. The test
// fails with the name of the method when a directive is removed or a method
// with a body is added.
//
// Generic methods (r.Map, r.Decode[U] and so on) are not part of the method
// set, so they cost nothing until they are called.
package op
