# After v2.0.0

This file lists the work that the round 4 assessment (2026-12-04) and the user decisions of 2026-12-05 moved out of v2.0.0, the work that was dropped, and the questions that are still open. Round 4 was the four openspec changes `client-lifecycle`, `realtime-streams`, `honest-results` and `shape-residue-and-docs`; their order is in `openspec/config.yaml`. Round 5 (`compile-cost` and `followup-fixes`, 2026-12-06) also lands before v2.0.0; its order is in `openspec/config.yaml`.

Every item under "After v2.0.0" is additive, so it can ship in a v2 minor release. An item that turns out to need a breaking change goes into docs/proposals instead.

## After v2.0.0

- **Public test package.** `pkg/c8y/c8ytest` with `NewServer(t)`, `Server.Client()`, `URL()`, `Requests()` and `Stub(method, path, status, body)`, built on the internal fake server. Decided 2026-12-05 (decision 4): it ships after v2.0.0 so its API is not frozen in a hurry. Round 4 makes the examples copyable and keeps the fake server internal.
- **Waiting for an operation.** `Operations.Wait(ctx, id, WaitOptions{Status: ...})`.
- **Count** for events, measurements and operations (already decided).
- **Paging controls.** `PaginationOptions.MaxPages`, with the time keyset counting requests, not items; then remove the CLI workaround in pkg/c8ystream/pagination.go. Also `Iterator.First()` and `TotalCount() (int64, bool)`.
- **ListAll twins** for `applications.ListBy*`, `usergroups.ListByUser` and `tenantoptions.ListByCategory`.
- **Query parameters.** The 23 query parameters the services do not send yet (for example users `withApps`, `withGroups`, `usernameContains`, `terminateUserSessions`, `incrementCount`, `clearConflictingOptions`), and a query-parameter check in `c8ygen lint`.
- **Generated accessors** for every OAS model (today 4 models have them through the overlay), and typed `IsDevice` and children accessors on `ManagedObject`.
- **Resend of a POST or PATCH after a 401 renewal**, as an opt-in (`ClientOptions.ResendAfterRenewal` or similar), if the maintainer answers Q1 of followup-fixes with the recommended option a. A 401 means the server did not process the request; bodies that cannot be replayed keep the current behaviour.
- **Auth helpers.** `authentication.Basic`, `Bearer`, `Certificate` and `FromTokenSource` constructors; OAuth2 and TFA examples.
- **Observability.** `api.OperationFromContext` for middleware and tracing; docs/OBSERVABILITY.md (an otelhttp recipe); docs/TESTING.md (interfaces defined by the consumer, httptest).
- **Bulk streams.** `ContinueOnError` and a per-input `BatchResult` as an option.
- **Realtime.** Overflow policies other than the default (drop oldest, fail with `ErrSlowConsumer`), and `OnReconnect` callbacks or reconnect events. realtime-streams documents that messages sent during a reconnect are lost.
- **Small helpers.** A generic pointer helper (`ptr.To`), `ErrNotJSON` when the response Content-Type is not JSON, and `Upsert`/`GetOrCreate` for agents, device groups and smart groups (or correct the sentence at docs/API_DESIGN.md:549).
- **Partitioned keyset pagination** (already deferred in docs/proposals/PAGINATION_STRATEGIES.md).

## Dropped

- **A collection type for List.** `List*` keeps returning `op.Result[T]` with `Data` as the page array (decision 3, 2026-12-05). A new type would touch about 100 methods, the `pagination.Iterator` type parameter and 108 CLI call sites. `Items()`, `Collect()` and `ListAll` already cover the use; honest-results documents them.
- **Per-service interfaces in the SDK.** Consumers define the interface they need; docs/TESTING.md will show it.
- **Breakers keyed by path segment.** An opt-in client-wide breaker is enough (client-lifecycle).
- **Replacing resty with net/http before v2.0.0.** Once `Client.Resty()` is gone (client-lifecycle), resty is an internal dependency and can change in any minor release.
- **Reshaping pagination and results for style.** A nested `Walk` struct in `PaginationOptions`, a flat `PageSize` on every `ListOptions`, renaming `Result.Unwrap`, moving the `op` constructors to internal: churn with little gain for users.
- **Splitting `AuthOptions.Certificate`** into file and PEM fields, and renaming the `pkg/c8y/api` import path to fix the stutter.
- **Replacing destel/rill with errgroup.** It is internal and can change at any time.
- **Deleting the `model` copies** of `ManagedObject`, `Application`, `Feature`, `Firmware`, `Microservice` and `Operation`. They are request types kept by the round 2 decision (one-crud-shape); shape-residue-and-docs documents when to use `model` and when `jsonmodels`.
- **Deleting `users.GetByUsername` and `usergroups.GetByName`.** `Get` with a name reference sends two requests where the CLI sends one; the methods stay with a positional name (shape-residue-and-docs).
- **Always adding `has(c8y_IsDevice)` to a `Devices.List` query.** The platform's `q` parameter already limits the result to devices, and the CLI request of v2.59.0 must not change. honest-results only replaces an empty `q`.
- **Services built per package** (`alarms.New(client).List(...)`) to cut the type path from `api.Client` to every service. It would save about 50 CPU-s more on the go-c8y-cli build after compile-cost and rewrite thousands of call sites (compile-cost D6).
- **Merging go-c8y-cli command packages** into 10 to 15 packages. About 70 CPU-s after compile-cost, at the cost of build parallelism and the layout of go-c8y-cli PR #777 (compile-cost D6). Revisit only if the build is still too slow.
- **Doc drift as separate work.** The `StatusNoMatch` example for `Get` and similar errors are fixed inside honest-results and shape-residue-and-docs.

## Open questions

Round 5 took over the open questions of round 4:

- **Resend of a POST after a 401**: Q1 of `followup-fixes` (recommended: keep for v2.0.0, opt-in afterwards, listed above).
- **Exit code of a terminal realtime error in the CLI**: Q2 of `followup-fixes` (recommended: exit code 100).
- **`q` combined with other device filters**: answered for `type` and `fragmentType` by the round 4 live test (ignored, so `Devices.List` folds them); `followup-fixes` PR 5f measures the other filters with a live matrix and applies the fold to `agents.List` and `managedobjects.List`.

New in round 5: Q3 of `followup-fixes` (the no-reference upserts as permanent exceptions to R7) and Q4 of `compile-cost` (which `Result` methods become package functions).
