# After v2.0.0

This file lists the work that the round 4 assessment (2026-12-04) and the user decisions of 2026-12-05 moved out of v2.0.0, the work that was dropped, and the questions that are still open. Round 4 was the four openspec changes `client-lifecycle`, `realtime-streams`, `honest-results` and `shape-residue-and-docs`; their order is in `openspec/config.yaml`. Round 5 (`compile-cost` and `followup-fixes`, 2026-12-06) also landed before v2.0.0. Round 7 (2026-12-08: `result-semantics`, `names-types-and-surface`, `operations-and-streams`, `docs-testing-and-auth`) pulls some items of this list into v2.0.0, as the maintainer answered its Q4 with (a) on 2026-12-08; the order is in `openspec/config.yaml`. Round 8 (2026-12-09: `fake-server-fidelity`, `paging-and-composite-correctness`, `streams-and-microservice`, `names-types-and-docs`) comes from a usability test in which five new users built apps against the fake server; it adds the items marked "round 8" below. Round 8 is done and archived (2026-12-09); the re-run of the five apps (task 8z) added the items marked "round 8, 8z".

Every item under "After v2.0.0" is additive, so it can ship in a v2 minor release. An item that turns out to need a breaking change goes into docs/proposals instead.

## After v2.0.0

- **Public test package.** `pkg/c8y/c8ytest` with `NewServer(t)`, `Server.Client()`, `URL()`, `Requests()` and `Stub(method, path, status, body)`, built on the internal fake server. Decided 2026-12-05 (decision 4): it ships after v2.0.0 so its API is not frozen in a hurry. Round 4 makes the examples copyable and keeps the fake server internal.
- **Paging controls.** `PaginationOptions.MaxPages`, with the time keyset counting requests, not items; then remove the CLI workaround in pkg/c8ystream/pagination.go. Also `Iterator.First()`. (`TotalCount() (int64, bool)` moved into round 7, result-semantics, because it is breaking.)
- **ListAll twins** for `applications.ListBy*`, `usergroups.ListByUser`, `tenantoptions.ListByCategory` and the dtm lists `ListByParents` and `ListAcrossAssets` (round 7), with a test that every paged `List<X>` has a `ListAll<X>`.
- **Query parameters.** The 23 query parameters the services do not send yet (for example users `withApps`, `withGroups`, `usernameContains`, `terminateUserSessions`, `incrementCount`, `clearConflictingOptions`), and a query-parameter check in `c8ygen lint`.
- **Generated accessors** for every OAS model (today 4 models have them through the overlay), typed `IsDevice` and children accessors on `ManagedObject`, and `Measurement.Value(fragment, series)` (round 7 adds the write-side builder).
- **Resend of a POST or PATCH after a 401 renewal**, as an opt-in (`ClientOptions.ResendAfterRenewal` or similar), if the maintainer answers Q1 of followup-fixes with the recommended option a. A 401 means the server did not process the request; bodies that cannot be replayed keep the current behaviour.
- **Bulk streams.** `ContinueOnError` and a per-input `BatchResult` as an option.
- **Realtime.** Overflow policies other than the default (drop oldest, fail with `ErrSlowConsumer`), per-subscription queues, and `OnReconnect` callbacks or reconnect events. realtime-streams documents that messages sent during a reconnect are lost. Round 7 checked it again: it only bites with more than 10 pending messages and several streams on one client (Q4 (b) would pull it in).
- **Small helpers.** A generic pointer helper (`ptr.To`), and `ErrNotJSON` when a 2xx response of a typed method is not JSON (also parse a JSON error body that comes without a Content-Type).
- **Upsert for the inventory family.** `managedobjects` and `devices` have no `Upsert` to wrap (checked in round 7), so agents, device groups, device profiles and smart groups get `GetOrCreate` only in round 7; `Upsert` for all of them comes later.
- **Retry observability.** `RetryOptions.OnRetry(RetryEvent)` for metrics (round 7 logs each retry at debug level first), and a stable name per method (`alarms.Get`) next to the round 7 request template; the name needs a generator change.
- **A default `ResponseHeaderTimeout`** on the transport the SDK builds: revisit once `RetryAfterMax` and the `Timeout` docs of round 7 have shipped.
- **`core.Error` helpers.** `RequestID()` and `Temporary()` methods, so the `X-Request-ID` of a failed call is not lost in the `x, err := ...Unwrap()` form.
- **Realtime back-off settings.** The package variables `MinimumRetryInterval`, `MaximumRetryInterval` and `RetryBackoffFactor` of notification2 and realtime as fields of `ConnectionOptions`.
- **Partitioned keyset pagination** (already deferred in docs/proposals/PAGINATION_STRATEGIES.md).
- **Typed bodies for users, user groups and roles** (round 8, Q5 of names-types-and-docs). Additive typed fields next to `Body`. Before v2.0.0 the godoc lists the JSON keys; tenant-as-code worked with maps once it had them.
- **Upsert for users and user groups** (round 8), with the same rule as the inventory family above: tenant-as-code wrote get, compare and update by hand. Waits for the same reason (the `GetOrCreate` rule of round 8 lands first).
- **Typed series reads** (round 8): `Measurement.Values()` that yields fragment, series, value and unit. measurement-etl walked the JSON. The generated accessors above come first.
- **A create-if-none-open recipe for operations** (round 8): firmware-rollout needed "create an operation unless one is pending or executing". A recipe with `Operations.Count` and `op.GetOrCreateR` first; a method only if more users ask.
- **`measurements.CreateManyStream`** (round 8), for inputs larger than one request, with the batch rules of round 8. Part of the bulk streams item above.
- **Opt-in strict name lookups for the inventory family** (round 8). `name:` returns the first match (documented in round 8); a strict option that fails with `*core.AmbiguousError` is additive.
- **Realtime state callback** (round 8). The Notification 2.0 client gets `OnStateChange` in round 8; the realtime (CometD) client gets the same later, with the `OnReconnect` item above.
- **Fake server speed and aggregates** (round 8). An index for large measurement lists and the aggregated series values of `/measurement/measurements/series`. Test infrastructure with no SDK bug behind it.
- **A ready signal for a realtime subscription** (round 8, 8z). `SubscribeStream` of the realtime services returns before the subscription is active, and nothing tells the caller when it is. In the firmware-rollout re-run, operations created in that gap reached no stream, so the device simulator needs a catch-up list. A `Ready` channel on the stream, or a `SubscribeStream` that waits for the subscribe acknowledgement, is additive. It goes with the realtime state callback above.
- **The Notification 2.0 `State` values in `api/notification2`** (round 8, 8z). `OnStateChange` takes a `notification2.State` from `pkg/c8y/notification2`, so a caller that reads the state needs that package next to `api/notification2`. Re-export `State` and its four values as aliases, as round 8 did for `ErrSubscriptionRejected`.
- **The scope of `bygroupid` in the child list recipe** (round 8, 8z). The childassets package doc offers `bygroupid` to read the full objects of the assets of a group, but does not say whether it returns direct children or the whole subtree. The fake server returns the subtree (child assets, devices and additions at any depth). Check the platform with a live test, then align the doc and the fake.
- **Docs: items `ForEach` never read, and the partial outcome of a measurement collection** (round 8, 8z). `OnSkipped` reports only items that were read; with `FromSlice` a caller still compares with the slice (firmware-rollout). The `CreateMany` doc covers `Applied` none and unknown, not partial.
- **Small log fixes** (round 8, 8z). `SubscribeNotifications` logs `retryIn` as nanoseconds in a JSON log; the realtime client logs three Info lines on a normal close.

## Pulled into v2.0.0 by round 7 (done)

The maintainer answered Q4 of operations-and-streams with (a) on 2026-12-08, so these items of the list above ship in v2.0.0. All of them are done in round 7:

- [x] Waiting for an operation: `Operations.Wait` (PR 7e).
- [x] `Count` for events, measurements and operations (PR 7e).
- [x] `GetOrCreate` for agents, device groups, device profiles and smart groups (PR 7e).
- [x] The Notification 2.0 terminal error `notification2.ErrSubscriptionRejected` and `StreamClient` (PR 7f).
- [x] The auth constructors `authentication.Password`, `Basic`, `Bearer`, `Certificate` and `FromTokenSource`, with the OAuth2 and TFA example programs (PR 7g).
- [x] docs/TESTING.md (PR 7g).
- [x] docs/OBSERVABILITY.md and the request template `api.RequestTemplateFromContext`, named `OperationFromContext` in the earlier plan (PR 7g).
- [x] `TotalCount() (int64, bool)`, which is in round 7 whatever the answer, because it is breaking (PR 7a).

With (c) they would have come back to the list above, except docs/TESTING.md and the OAuth2 and TFA example programs, which ship in v2.0.0 with every answer.

## Done in round 8 (before v2.0.0)

Round 8 (2026-12-09) fixed these findings of the usability test; task 8z re-ran the five apps against them (scores in openspec prepare-v2-release task 4.4):

- [x] Time keyset `ListAll` order of measurements, operations and events, with the fake server ordered as the platform (PR 8b).
- [x] Get-or-create reads in a dry run and creates only on not found; `Devices.Create` adds `c8y_IsDevice` (Q2); `IgnoreConflict` on faked errors; alarm count filters as one list (PR 8c).
- [x] The cause of a retry in a deadline error; bulk requests retried like a POST (PR 8d).
- [x] The pipeline contract: the context error wins, no call after a cancel, `OnSkipped` and `Stats.Skipped` (Q4, PR 8e).
- [x] Fake server fidelity: Notification 2.0 delivery, signed tokens, `withSourceAssets`, child reference names, stored memberships and roles, measurement validation (PR 8a).
- [x] Notification 2.0 re-exports and `OnStateChange`; `SubscribeNotifications` creates the subscription and reports a rejection; `AddHealthCheck` (PR 8f).
- [x] The user role and group packages moved (Q3); child list docs and recipe (Q1); `CreateManyOptions.Items`; ambiguity docs on `ByName`; the dry-run log (PR 8g).
- [x] The doc gate on doc comments and Markdown; README install line and import table; TESTING.md fakes; the JSON keys of identity bodies (Q5) (PR 8h).

## Dropped

- **A collection type for List.** `List*` keeps returning `op.Result[T]` with `Data` as the page array (decision 3, 2026-12-05). A new type would touch about 100 methods, the `pagination.Iterator` type parameter and 108 CLI call sites. `Items()`, `Collect()` and `ListAll` already cover the use; honest-results documents them.
- **Per-service interfaces in the SDK.** Consumers define the interface they need; docs/TESTING.md shows it.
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
- **Operation status helpers** (`Operations.SetStatus`, `Executing`, `Succeed`; round 7). `UpdateOptions` with `types.OperationStatus` is clear once seen; `Wait` and the device-agent docs cover the gap.
- **Moving `WithDeferredExecution`, `IsDeferredExecution`, `DialWebsocket` and `WebsocketDialer` to internal** (round 7). The first two back the documented deferred execution (`op.Result.Execute`); the others implement `wsdial.Connector`, which notification2 and the CLI's connector use.
- **Removing `api.ErrHasStatus`** (round 7). Two CLI uses and little gain; `StatusCode` is documented as the preferred form.
- **Moving the get-or-create, upsert and desired-state helpers off the `op` package page** (round 7). Same family as the dropped move of the `op` constructors, with no new evidence.
- **Renaming `realtime.StreamData` or `notification2.StreamData`** and unifying their `NewStream` signatures (round 7). Churn with no gain for users.
- **Failing fast on "connection refused"** (round 7). A refused connection is temporary during restarts; README and TESTING.md document the retry defaults and how to turn them off. Asked again in round 8; round 8 instead keeps the cause in the error when a timeout ends a retry wait.
- **A typed `Cascade` for managed objects** (round 7). `cascade` and `forceCascade` are two platform parameters; the godoc says so.
- **Single-consumer enforcement on streams** and a typed one-value severity filter shortcut (round 7). The godoc says a stream has one reader; `[]types.AlarmSeverity{...}` stays the one filter form.
- **Doc drift as separate work.** The `StatusNoMatch` example for `Get` and similar errors are fixed inside honest-results and shape-residue-and-docs.
- **Renaming `ManagedObjects.CreateBulk` and `TrustedCertificates.CreateBulk` to `CreateMany`** (round 8). Round 7 decided that `*Bulk` names a platform bulk endpoint; the docs of `CreateMany` link the two.
- **A list page size other than 2,000 by default** (round 8). The report said `ListAll` asked for 5 items per page; a probe sent `pageSize=2000`. The default is documented instead.
- **A silent realtime operations channel on the fake server** (round 8). Not reproduced: an operation created after `SubscribeStream` arrives. The re-run of firmware-rollout (8z) confirmed it against the c8y-fakeserver binary: the channel delivers once the subscription is active (see the ready signal item above).
- **Retries logged at Info** (round 8, asked again). They stay at Debug (round 7); `OnRetry` above is the hook.
- **Merging the two `StreamData` types** (round 8, asked again). Both already have `RealtimeAction` and `GetJSONDoc`; round 8 documents the shared interface.

## Open questions

Round 5 took over the open questions of round 4:

- **Resend of a POST after a 401**: Q1 of `followup-fixes` (recommended: keep for v2.0.0, opt-in afterwards, listed above).
- **Exit code of a terminal realtime error in the CLI**: Q2 of `followup-fixes` (recommended: exit code 100).

New in round 5: Q3 of `followup-fixes` (the no-reference upserts as permanent exceptions to R7) and Q4 of `compile-cost` (which `Result` methods become package functions).

Round 7 (2026-12-08) asked four questions in its proposals, answered by the maintainer on 2026-12-08 with "Yes, use defaults" (Q1 (a), Q2 (b), Q3 (a), Q4 (a)): Q1 what `Result.Retryable` means and Q2 the zero values of `RetryOptions` (result-semantics), Q3 the collection verbs (names-types-and-surface), and Q4 which additive items go into v2.0.0 (operations-and-streams).

- Q1 Answer (2026-12-08): (a) Recommended.
- Q2 Answer (2026-12-08): (b) Recommended.
- Q3 Answer (2026-12-08): (a) Recommended; `types.ApplicationAvailabilityShared` is added and `applications.TypeMicroservice`, `applications.TypeHosted` and `plugins.ApplicationTypeHosted` are removed, as proposed.
- Q4 Answer (2026-12-08): (a) Recommended.

It also left these points for the maintainer, with these answers:

- **`alarms.ListOptions.Resolved bool`** (and the other `bool` filters with `omitempty`) cannot send `false`, while the platform treats `false` as a filter. A `*bool` would freeze better, but the CLI sets `Resolved: in.Bool("resolved")` and must keep the v2.59.0 request; this needs a v2.59.0 parity check before v2.0.0. Answer (2026-12-08): it stays as it is (no type change).
- **The return type of `alarms.UpdateList`** (`UpdateMany` after round 7) stays `op.Result[jsonmodels.Alarm]`. The round 7 check did not confirm whether `PUT /alarm/alarms` answers with a body; if it does not, `core.NoContent` is the honest type and the change is breaking. Answer (2026-12-08): 7c checks the return type against the OAS and the fake server, and keeps it unless it is clearly wrong.
- Not taken in round 7, and not planned: sentinels for 408, 410 and 504 (`IsTimeout` covers 408 and 504), a new signature of `core.ErrTokenRevoked`, enums for `logintokens` `GrantType` and datahub `JobType` (their OAS values were not checked), and renaming the options of `managedobjects.Count` to `CountOptions`.

Round 8 (2026-12-09) asked five questions in its proposals, answered by the maintainer on 2026-12-09 with "Yes, use defaults" (Q1 (b), Q2 (a), Q3 (a), Q4 (a), Q5 (a)); the dependent tasks are marked in each tasks.md:

- Q1 the type of child list items (names-types-and-docs; recommended (b): docs, a recipe and a live check, no new type).
  - Answer (2026-12-09): (b) no new type; the godoc and package docs name the set fields, a recipe reads the full objects, and a live test checks the fields.
- Q2 whether `Devices.Create` adds `c8y_IsDevice` (paging-and-composite-correctness; recommended (a): yes, for map and typed bodies).
  - Answer (2026-12-09): (a) `Devices.Create` adds `c8y_IsDevice` to map and typed bodies; raw bodies are sent unchanged.
- Q3 the names of the user role and group packages (names-types-and-docs; recommended (a): the CLI aliases).
  - Answer (2026-12-09): (a) the packages move to roleusers, rolegroups, groupusers and inventoryroles.
- Q4 the pipeline error and cancel contract (paging-and-composite-correctness; recommended (a): the context error wins, skipped items reported).
  - Answer (2026-12-09): (a) the context error wins, skipped items are reported with `OnSkipped` and `Stats.Skipped`.
- Q5 typed bodies for users, groups and roles (names-types-and-docs; recommended (a): after v2.0.0, JSON keys in the godoc now).
  - Answer (2026-12-09): (a) typed bodies come after v2.0.0; the godoc lists the JSON keys now.
