# After v2.0.0

This file lists the work that the round 4 assessment (2026-12-04) and the user decisions of 2026-12-05 moved out of v2.0.0, the work that was dropped, and the questions that are still open. Round 4 was the four openspec changes `client-lifecycle`, `realtime-streams`, `honest-results` and `shape-residue-and-docs`; their order is in `openspec/config.yaml`. Round 5 (`compile-cost` and `followup-fixes`, 2026-12-06) also landed before v2.0.0. Round 7 (2026-12-08: `result-semantics`, `names-types-and-surface`, `operations-and-streams`, `docs-testing-and-auth`) pulls some items of this list into v2.0.0, as the maintainer answered its Q4 with (a) on 2026-12-08; the order is in `openspec/config.yaml`. Round 8 (2026-12-09: `fake-server-fidelity`, `paging-and-composite-correctness`, `streams-and-microservice`, `names-types-and-docs`) comes from a usability test in which five new users built apps against the fake server; it adds the items marked "round 8" below. Round 8 is done and archived (2026-12-09); the re-run of the five apps (task 8z) added the items marked "round 8, 8z". Round 9 (2026-12-10: `realtime-readiness`, `lookups-and-fast-failure`, `types-docs-and-logs`) takes the items that kept those apps at 8 into v2.0.0, because the maintainer set the goal of 10/10 before v2.0.0; they are listed under "Pulled into v2.0.0 by round 9" below. Round 9 is done and archived (2026-12-10); its usability test (task 9z) found the items under "Round 9 usability test (9z)" below, each marked before or after v2.0.0. Round 10 (2026-12-11: `fake-series-and-hooks`, `scoped-lists-and-connect-errors`, `docs-before-v2`) takes the 9z items that are not deferred by decision into v2.0.0; they are listed under "Pulled into v2.0.0 by round 10" below. Round 10 is done and archived (2026-12-18); its usability test (task 10z) found the items under "Round 10 usability test (10z)" below, each marked before or after v2.0.0. Round 11 (designed 2026-12-18: `versions-without-patches-and-docs`) takes the before items of 10z that the maintainer chose (N1, the doc of N2, and the doc items N6 to N9, N11 and N12); they are listed under "Pulled into v2.0.0 by round 11" below. The fake server gaps, the log levels and the helpers of 10z stay after v2.0.0 by decision (2026-12-18). Round 11 is done and archived (2026-12-18); its re-check (task 11z) found the items under "Round 11 re-check (11z)" below, none of them before v2.0.0.

Every item under "After v2.0.0" is additive, so it can ship in a v2 minor release. An item that turns out to need a breaking change goes into docs/proposals instead.

## After v2.0.0

- **MQTT, steps 4 and 5** of the MQTT and SmartREST proposal (go-c8y-cli PR 930): SmartREST template collections (custom templates) and the Messaging Service (Pulsar). The maintainer chose steps 0 to 3 on 2026-12-23.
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
- **Typed bodies for users, user groups and roles, with Upsert and GetOrCreate for users and user groups** (round 8, Q5 of names-types-and-docs; designed in round 9 as the openspec change `typed-identity-bodies`, not scheduled). Write types `model.User`, `model.UserGroup` and `model.InventoryRole` that go into `Body`. Before v2.0.0 the godoc lists the JSON keys; tenant-as-code worked with maps once it had them.
- **Typed series reads** (round 8): `Measurement.Values()` that yields fragment, series, value and unit. measurement-etl walked the JSON. The generated accessors above come first, so this stays a roadmap entry (round 9, Q5).
- **An `Operations.CreateUnlessOpen` method** (round 8): firmware-rollout needed "create an operation unless one is pending or executing". Round 9 (PR 9f) adds the recipe to the operations docs; a method only if more users ask, so this stays a roadmap entry (round 9, Q5).
- **`measurements.CreateManyStream`** (round 8; designed in round 9 as the openspec change `measurement-create-stream`, not scheduled), for inputs larger than one request, in the shape of `managedobjects.CreateBulkStream`. Round 9 (PR 9f) documents a chunking recipe first. Part of the bulk streams item above.
- **Fake server speed** (round 8). An index for large measurement lists. Test infrastructure with no SDK bug behind it. (The series values moved into round 10, fake-series-and-hooks.)
- **Group members** (round 10, C18 of 9z). `DeviceGroups.ListMembers` or a tree walk helper that returns the devices of a group and its subgroups. Round 10 (PR 10d) adds a recipe with the subgroup test and a guard against cycles; a helper is additive and its options (depth, kinds, cycles) are better fixed after users have tried the recipe (Q4 of scoped-lists-and-connect-errors).
- **A create body from a managed object** (round 10, C18). A helper that drops the server-managed fields (`id`, `self`, `creationTime`, `lastUpdated`, `owner`, `assetParents` and the other reference lists) so a read object can be created again. Needs the readOnly marks of the OAS and a live list of the fragments the platform adds; tenant-migrator wrote ten lines for it.
- **`Identity.Ensure`** (round 10, C18). Bind an external id and fail when it is bound to another managed object. Round 10 documents the check with `Identity.Get` on the `IgnoreConflict` godoc; a method is additive.
- **A typed accessor for `Meta["found"]`** (round 10, C17). For example `op.Found(result) (found, ok bool)`. Round 10 documents that the value is a `bool`; an accessor is additive and would be one more generic function per result type (compile cost).
- **Fake server gaps of 10z** (round 11 decision, 2026-12-18): `withSourceChildren` and `withSourceAdditions` (N3), the created and lastUpdated filters of alarms (N4), the group path of a bulk registration (N5) and `source.name` of alarms and events (N10). All four answer 200 with a wrong result, so a paragraph in docs/OFFLINE_TESTING.md that lists them is worth doing first.
- **Reconnect log levels** (round 11 decision, N13): `Error whilst closing connection before connecting`, `Existing token` and `Using existing valid token` at Info on every reconnect. Check the log text of go-c8y-cli v2.59.0 before a level changes.
- **Repository helpers** (round 11 decision, N14 and Q1): `BinaryID()` on versions and patches, `Annotations` on the patch options, a patch reference by firmware name, and the `fragment.series` form of `GetValuesForSeriesByName` (Q1 (a)).
- **Other 10z helpers** (round 11 decision, N14): `DeviceGroups.GetOrCreatePath`, `model.RequiredAvailability`, `ManagedObject.Availability()`, a register result that tells a new device from an existing one, a per-item report example for `pipeline.Collect`, a shorter dial error.
- **Clean up the upload of a failed `Upsert`** (round 11, R11-1 of 11z). `Upsert` with a `File` uploads the new binary before the update; when the update fails, the new binary stays (the old one is kept, as the godoc says). `CreateVersion` and `CreatePatch` leave the upload when the create fails. Delete the new upload on failure, and say so in the godoc.
- **`notification2.DescriptionSource`** (round 10): shipped in PR 10e, because the live check L1 confirmed the header format (`/<tenant>/<api>/<sourceId>`). Nothing left here.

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

## Pulled into v2.0.0 by round 9 (done)

The maintainer set the goal of 10/10 before v2.0.0 on 2026-12-10. Round 9 takes these items of the list above (and of the round 8 re-run) into v2.0.0; the order and the PRs are in `openspec/config.yaml`, and the questions Q1 to Q5 (answered 2026-12-10, all (a)) are in the round 9 proposals:

- [x] A realtime `SubscribeStream` that returns when the subscription is active and fails when it is rejected; the resubscribe after a reconnect is checked (realtime-readiness, PRs 9a to 9c; was "a ready signal for a realtime subscription", round 8, 8z).
- [x] A connection state callback on the realtime client (Q1), and one `stream.State` type that `api/notification2` re-exports (realtime-readiness, PR 9b; was "realtime state callback", round 8, and "the Notification 2.0 `State` values in `api/notification2`", round 8, 8z).
- [x] Strict name lookups by default, with a first-match mode that go-c8y-cli sets (Q2; lookups-and-fast-failure, PR 9d, shipped; was "opt-in strict name lookups", round 8). Breaking, so it is no longer additive.
- [x] A refused connection or an unknown host is not retried with the default retry count (Q4; lookups-and-fast-failure, PR 9e, shipped). Reopens the dropped round 7 item below.
- [x] Measurement values in the create options (Q3), items the pipeline never read reported with `ReportUnread`, the scope of `bygroupid` (direct children, from a live probe) in the docs and the fake, the partial outcome of `CreateMany`, and recipes for chunking and create-unless-open (types-docs-and-logs, PR 9f; were "the scope of `bygroupid`" and "docs: items `ForEach` never read, and the partial outcome", round 8, 8z).
- [x] Constant log messages with attributes, durations as text, and no Info record on a normal close or a dry run (types-docs-and-logs, PR 9g; was "small log fixes", round 8, 8z).
- [x] Task 9z: a fresh-eyes usability test with 3 to 5 new apps and the five old ones; the target is 9 or 10 for every app. Done 2026-12-10: four new apps (adjusted 8, 7, 7, 8) and the five old ones (9, 9, 9, 8, 8); the target is not met (see the next section and openspec prepare-v2-release task 4.4).

## Pulled into v2.0.0 by round 10 (done)

Round 10 (2026-12-11) takes these 9z items into v2.0.0; the order and the PRs are in `openspec/config.yaml`, and the questions Q1 to Q5 are in the round 10 proposals:

- [x] Fake server series values in the platform's shape, the Notification 2.0 token lifetime, the HTML page of a refused upgrade, `typeFilter` and the child APIs, websocket drops and refusals on demand, and `c8y-fakeserver -help` (fake-series-and-hooks, PR 10a; were "fake server series values" and "fake server Notification 2.0 and websocket fidelity" of 9z, and the series half of "fake server speed and aggregates", round 8).
- [x] Typed inventory lists scoped by default, agents on `query` (Q1), the first-connect rejection text of Notification 2.0 with the message of an HTML page, and `Attempts` of a get-or-create (scoped-lists-and-connect-errors, PR 10b).
- [x] `Agents.GetOrCreate` with `ext:` and `notification2.CreateOptions.Source` as a reference string (Q4; scoped-lists-and-connect-errors, PR 10c). The source type is breaking, so it is now or never.
- [x] The doc fixes of 9z, the device-agent example, the notification2-microservice example, the group tree recipe, and Debug for a missing application.properties (docs-before-v2, PR 10d).
- [x] What a Notification 2.0 subscription on a group delivers, what a deleted subscription does, and the message header format, from a live check (Q3; docs-before-v2, L1 run 50282116952 and PR 10e). `notification2.DescriptionSource` shipped in 10e.
- [x] Task 10z: a fresh-eyes usability test with four new apps and the nine earlier ones; the target is 9 or 10 for every app, with findings that need typed identity bodies or typed series reads counted as Q5 says. Done 2026-12-18: the four new apps score 7, 9, 7.5 and 8 (adjusted; the same without C9 and C10), the nine earlier ones 9, 9, 9, 9, 9, 9, 9, 9 and 9 without C9 and C10. The target is not met (see the next sections and openspec prepare-v2-release task 4.4).

## Pulled into v2.0.0 by round 11 (done)

Round 11 (designed 2026-12-18) takes these 10z items into v2.0.0; the order and the PRs are in `openspec/config.yaml`, and the questions Q1 to Q4 are in `openspec/changes/versions-without-patches-and-docs/proposal.md`. The platform facts of N1 come from the live probe of go-c8y PR #336 (run 50333381792).

- [x] Firmware and software versions leave out patches in their lists and version lookups; the patch service is pinned by tests; go-c8y-cli builds the v2.59.0 list queries itself and its version lookups leave out patches again (PR 11a and a CLI PR). Breaking, so now or never.
- [x] The series name rule of `GetValuesForSeriesByName` (Q1 for the `fragment.series` form), the README import table, the pointers to `microservice.SubscribeNotifications`, the deleted-subscription sentences, `source.name` of an alarm UPDATE, `Upsert` with a `File`, the binaries `Download` example, `Meta.HasNextPage`, a group tree recipe for alarms and operations, `SetOnStateChange`, and the empty list of a missing group or device id (PR 11b).
- [x] What a delete leaves of an uploaded binary, and `Upsert` with a `File.Reader` (Q3; probe of PR #336).
- [x] Task 11z: re-run the 10z re-check programs and the N1 scenario against the new `v2`, re-score repo-sync, ops-dashboard, bulk-onboarding and the apps whose findings changed (Q4), then close the round. Done 2026-12-18 against `434989da`: every app scores 9 on the second score (first and second score: repo-sync 9 and 9, alarm-ticket-bridge 9 and 9, ops-dashboard 8 and 9, bulk-onboarding 8 and 9, the nine earlier apps as in 10z), and no high or medium finding is open outside the deferred set. The target is met (see "Round 11 re-check (11z)" and openspec prepare-v2-release task 4.4).

## Round 9 usability test (9z)

Task 9z (2026-12-10) checked every high and medium finding of four new apps, and the re-run of the five old ones, against origin/v2 and the fake server. These were confirmed and open at the end of round 9; round 10 takes every item that is not deferred by decision ("Pulled into v2.0.0 by round 10" above, and the new entries under "After v2.0.0" for the helpers it does not take). "Before" marks an item that should land before v2.0.0 (a later fix would be breaking, or the docs are wrong today); "after" marks one that is additive or test infrastructure and can ship in a v2 minor release.

High:

- **Fake server series values** (after; round 8 "fake server aggregates"). `/measurement/measurements/series` returns the series names but no values, keyed by series instead of by time, with the series key as the unit. A series export cannot be tested offline (series-export, measurement-etl).

Medium:

- **The scope of `DeviceGroups.List` and `ListAll`** (before). With empty options they list every managed object, while the package doc says reads are scoped to `c8y_IsDeviceGroup`. Scope an empty query to groups or fix the doc. go-c8y-cli always sends a query with `has(c8y_IsDeviceGroup)` (pkg/cmd/devicegroups/list_list.go), so a default for an empty query keeps its v2.59.0 request. Check agents, device profiles and smart groups the same way (tenant-migrator).
- **Install before the v2.0.0 tag** (before, docs; the tag fixes `@latest`). `go get .../pkg/c8y/api@latest` fails while there is no v2 tag; say how to pin a commit and that Go 1.27 may switch the toolchain (all four new apps).
- **The README dry-run sentence** (before, docs). It says a dry run returns no data; since 9f a create returns a value with `ID() == core.DryRunID` (tenant-migrator).
- **`ListSeriesOptions.AggregationInterval`** (before, docs). The godoc example "MINUTELY" is wrong (the OAS takes "1h", "300s"); say that it supersedes `AggregationType` with time series persistence (series-export).
- **Notification 2.0 message fields** (docs before, accessors after). `Identifier`, `Description`, `Action` and the payload per API have no doc; an accessor for the API and the source would help (n2-microservice).
- **A Notification 2.0 subscription on a group** (before, docs, with a live check). What a `mo` subscription on a group delivers (not its child devices) and a recipe for a group (n2-microservice).
- **Fake server Notification 2.0 and websocket fidelity** (after). The fake ignores `expiresInMinutes`, keeps the sockets of a deleted subscription open, and cannot drop websocket connections or reject a subscriber on demand (n2-microservice, device-agent).
- Typed identity bodies with get-or-create (after, by decision; the item above, `typed-identity-bodies`) and typed series reads (after, by decision; the item above) are confirmed again (tenant-migrator, tenant-as-code, series-export, measurement-etl).

Low:

- **The first-connect rejection text of Notification 2.0** (before). When the microservice helper creates a rejected subscription again and connects a new client, the rejection says only `websocket: bad handshake`; the reconnect path names the status (left over from 9b).
- **Doc fixes** (before): OBSERVABILITY.md says `examples/device-agent` follows the recipe in full, but it has no re-list after a reconnect; `Attempts` is 0 on a `GetOrCreate` result while the README says it counts the first attempt; `RetryOptions.Count` set to 3 retries a refused connection and the zero value does not (say it on the field); the `GetOrCreate` godoc should say that a dry-run create has the id `core.DryRunID`; README links to examples that are not in the module zip; the stale notification2-microservice example README; `op.StatusCreated` named without the package; how to tell a subgroup from a device in the child list recipe; what a dry run does to `ListAll`; the `Failed to send JSON message` Info record; `TypeFilter` for a service that writes the events it reads.
- **Small changes** (after): `Agents.GetOrCreate` with `ext:`; `notification2.CreateOptions.Source` typed as a reference string; a typed accessor for `Meta["found"]`; Debug instead of Warn for a missing application.properties; a group tree walk or `DeviceGroups.ListMembers`; a create body from a managed object without the server-managed fields; an `Identity` ensure that fails when the id is bound to another object; `c8y-fakeserver -help` lists the seed data.

## Round 10 usability test (10z)

Task 10z (2026-12-18) built four new apps in new domains (a firmware and software repository sync, an alarm-to-ticket bridge on Notification 2.0, an operations dashboard backend, a bulk onboarding tool) and checked every high and medium finding and a sample of the low ones against origin/v2 (`e67e5327`) and the fake server, with one program per finding. Every 9z item that round 10 took is fixed. These were confirmed and open at the end of round 10; round 11 fixed every before item (see "Round 11 re-check (11z)" above). "Before" marks an item that should land before v2.0.0 (a later fix would be breaking, or the docs are wrong today); "after" marks one that is additive or test infrastructure.

High:

- **Firmware and software versions include patches** (before; round 11, PR 11a). `firmwareversions.List`, `ListAll` and the version lookups (`ByVersion`, `ByVersionAndName`, so `Get`, `Delete`, `GetOrCreate` and `Upsert`) match the patches of the firmware too: `Versions.GetOrCreate` of version 1.1.1 returns an existing patch 1.1.1 as found and creates nothing. `softwareversions` has the same query. Add `not(has(c8y_Patch))` to the version queries of both services. go-c8y-cli v2.59.0 excluded patches in its version lookups; v3 adds the filter to its list commands only, so its `firmware versions get|delete --id <version>` and the version flags differ from v2.59.0 until this lands (repo-sync).

Medium:

- **`MeasurementSeries.GetValuesForSeriesByName` ignores the fragment** (docs before, round 11, PR 11b; the `fragment.series` form after, or in 11b with Q1 (b)). It compares the series name only, so with `c8y_Inlet.T` and `c8y_Outlet.T` in one answer `"T"` returns the first and `"c8y_Outlet.T"` returns nothing. Document the rule; accept `fragment.series` (ops-dashboard).
- **Fake server: `withSourceChildren` and `withSourceAdditions`** (after, by decision 2026-12-18). Ignored, so a count with `Source` a group and `WithSourceChildren` is 0 (ops-dashboard).
- **Fake server: the created and lastUpdated filters of alarms** (after, by decision 2026-12-18). `createdFrom` is ignored; check `createdTo`, `lastUpdatedFrom` and `lastUpdatedTo` too (ops-dashboard).
- **Fake server: the group path of a bulk registration** (after, by decision 2026-12-18). `Registration.Register` with `GroupPath` creates no group and assigns none (bulk-onboarding).

Low:

- **Docs** (before; round 11, PR 11b, including the empty list of a missing id, which the maintainer took into 11b on 2026-12-18): the README import table lacks `api/core` and `api/authentication` (three of the four apps guessed a wrong path); neither the README nor the api/notification2 package doc points to `microservice.SubscribeNotifications` for a long-running consumer, or says how a single-tenant service gets its tenant; the README realtime section and the `SubscribeNotifications` godoc say a deleted subscription is rejected, which the live check L1 does not show (the stream goes quiet); the payload of an alarm UPDATE has no `source.name` (L1); `Upsert` with a `File` always replaces the binary; the binaries package doc has no `Download` example; `Meta.HasNextPage` is true on a full last page; a recipe for the alarms (`Source` with `WithSourceAssets`) and operations (no group filter on the platform) of a group tree; `SetOnStateChange` replaces the earlier function; a missing group or device id gives an empty list.
- **Fake server: `source.name`** (after, by decision 2026-12-18). The alarms and events of the fake have no `source.name`, in the REST answer and in the Notification 2.0 CREATE payload; the platform sends it on CREATE (L1).
- **Reconnect logs** (after). `Error whilst closing connection before connecting` at Info after every drop, and `Existing token` with `Using existing valid token` at Info on each reconnect. Check the log text of go-c8y-cli v2.59.0 before a level changes.
- **Small helpers** (after): `BinaryID()` on versions and patches; `Annotations` on the patch options; a patch reference by firmware name; `DeviceGroups.GetOrCreatePath`; `model.RequiredAvailability`; `ManagedObject.Availability()`; a register result that tells a new device from an existing one; a per-item report example for `pipeline.Collect`; a shorter dial error. The retry intervals as options and the typed `Meta["found"]` are already on the list above.
- Typed identity bodies (C9) and typed series reads (C10) are confirmed again by the re-check of tenant-migrator, tenant-as-code, series-export and measurement-etl (after, by decision).

## Round 11 re-check (11z)

Task 11z (2026-12-18) ran the 10z programs again against `434989da` (head of `v2` after 11a and 11b) and the fake server of the same commit, with a new program for N1 and 18 more doc checks, and ran repo-sync, ops-dashboard, bulk-onboarding and alarm-ticket-bridge again with the intended API in place of their workarounds. N1, the doc of N2, N6 to N9, N11, N12 and Q3 are fixed. Open, all after v2.0.0:

Medium (deferred by decision):

- The fake server gaps N3 (`withSourceChildren`), N4 (`createdFrom`) and N5 (the group path of a bulk registration), confirmed again (ops-dashboard, bulk-onboarding). Listed under "After v2.0.0" above.
- Typed identity bodies (C9) and typed series reads (C10), confirmed again.

Low:

- The fake server gap N10 (`source.name`), the reconnect log levels N13 (seen again in the alarm-ticket-bridge run) and the helpers N14 (deferred by decision; listed under "After v2.0.0" above).
- A failed `Upsert` update leaves the newly uploaded binary (R11-1, new, code reading; listed under "After v2.0.0" above).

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
- **Failing fast on "connection refused"** (round 7). A refused connection is temporary during restarts; README and TESTING.md document the retry defaults and how to turn them off. Asked again in round 8; round 8 instead keeps the cause in the error when a timeout ends a retry wait. Reopened in round 9 (Q4 of lookups-and-fast-failure): fleet-health waited about 17 s for a stopped fake server, which the 10/10 goal does not allow; the recommended answer fails fast only with the default retry count.
- **A typed `Cascade` for managed objects** (round 7). `cascade` and `forceCascade` are two platform parameters; the godoc says so.
- **Single-consumer enforcement on streams** and a typed one-value severity filter shortcut (round 7). The godoc says a stream has one reader; `[]types.AlarmSeverity{...}` stays the one filter form.
- **Doc drift as separate work.** The `StatusNoMatch` example for `Get` and similar errors are fixed inside honest-results and shape-residue-and-docs.
- **Renaming `ManagedObjects.CreateBulk` and `TrustedCertificates.CreateBulk` to `CreateMany`** (round 8). Round 7 decided that `*Bulk` names a platform bulk endpoint; the docs of `CreateMany` link the two.
- **A list page size other than 2,000 by default** (round 8). The report said `ListAll` asked for 5 items per page; a probe sent `pageSize=2000`. The default is documented instead.
- **A silent realtime operations channel on the fake server** (round 8). Not reproduced: an operation created after `SubscribeStream` arrives. The re-run of firmware-rollout (8z) confirmed it against the c8y-fakeserver binary: the channel delivers once the subscription is active (round 9 makes `SubscribeStream` wait for the subscription, realtime-readiness).
- **A doc that a user may have no email** (round 10, from 9z tenant-migrator). The platform rules for a user without an email were not checked live, and the round 10 probe did not cover users; the `Body` key list of the users godoc stays as it is. Revisit with typed identity bodies.
- **Fixed columns for `MeasurementSeries.ToFlatRows`** (round 10, from 9z series-export). The columns follow the series of the answer; a caller who needs fixed columns passes `Series` and reads each one with `GetValuesForSeriesByName`.
- **The microservice helper logs a subscription creation at Info** (round 10, from 9z n2-microservice). It stays at Debug: a creation happens per tenant and on every rejection, and `OnStateChange` reports it.
- **Retries logged at Info** (round 8, asked again). They stay at Debug (round 7); `OnRetry` above is the hook.
- **Merging the two `StreamData` types** (round 8, asked again). Both already have `RealtimeAction` and `GetJSONDoc`; round 8 documents the shared interface.

## Decisions (answered 2026-12-18)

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

Round 9 (2026-12-10) asked five questions in its proposals, answered by the maintainer on 2026-12-10 with "Yes, use defaults" (Q1 to Q5 all (a)); the dependent tasks are marked in each tasks.md:

- Q1 how a caller learns that a realtime subscription is active (realtime-readiness; recommended (a): `SubscribeStream` waits for the acknowledgement, and the realtime client gets a state callback).
  - Answer (2026-12-10): (a) Recommended. Extra: a subscribe with no platform answer within the timeout is `Retryable` true, a rejected channel `Retryable` false; a rejected reconnect names the platform status and message (task 9b.8).
- Q2 strict name lookups by default or opt-in (lookups-and-fast-failure; recommended (a): strict by default, go-c8y-cli sets the first-match mode).
  - Answer (2026-12-10): (a) Recommended.
- Q3 how measurement values go into the create options (types-docs-and-logs; recommended (a): a `Values []model.MeasurementFragment` field).
  - Answer (2026-12-10): (a) Recommended.
- Q4 how fast a refused connection fails (lookups-and-fast-failure; recommended (a): no retry with the default count, as today with an explicit count).
  - Answer (2026-12-10): (a) Recommended.
- Q5 which after-v2 items get an openspec change now (typed-identity-bodies; recommended (a): identity bodies and `CreateManyStream` as changes, series reads and create-unless-open as roadmap entries).
  - Answer (2026-12-10): (a) Recommended.

Round 10 (2026-12-11) asked five questions in its proposals, answered by the maintainer on 2026-12-16 with "Yes, use defaults" (Q1 to Q5 all (a)); the dependent tasks are marked in each tasks.md:

- Q1 what the typed inventory lists return with empty options, and which parameter agents use (scoped-lists-and-connect-errors; recommended (a): scope an empty query, agents on `query`, go-c8y-cli keeps `q` through `Devices.ListAll`).
  - Answer (2026-12-16): (a) Recommended. An empty `Query` becomes the service's scope and agents use `query`; the CLI keeps `q` for `c8y agents list` through `Devices.ListAll`.
- Q2 how tests drop and refuse websockets on the `c8y-fakeserver` binary (fake-series-and-hooks; recommended (a): an always-on control endpoint under `/_fake/`).
  - Answer (2026-12-16): (a) Recommended. Every fake server has the always-on `/_fake/` control endpoint, with no flag.
- Q3 how the Notification 2.0 facts are settled that the round 10 probe could not see (docs-before-v2; recommended (a): the maintainer grants `ROLE_NOTIFICATION_2_ADMIN` to the CI user, then the live check L1).
  - Answer (2026-12-16): (a) Recommended. The maintainer grants `ROLE_NOTIFICATION_2_ADMIN` to the CI user, or adds the credentials of a test user with that role as CI secrets, so L1 runs. No agent creates an identity.
- Q4 which small API items go into v2.0.0 (scoped-lists-and-connect-errors; recommended (a): `ext:` for `Agents.GetOrCreate`, the subscription source as a reference, `DescriptionSource` after L1; the helpers stay on the list above).
  - Answer (2026-12-16): (a) Recommended. `Agents.GetOrCreate` takes `ext:`, `notification2.CreateOptions.Source` becomes a string, and `notification2.DescriptionSource` follows after L1 confirms the header format.
- Q5 how 10z counts findings that need typed identity bodies or typed series reads (docs-before-v2; recommended (a): two scores per app, those findings listed separately).
  - Answer (2026-12-16): (a) Recommended. Each app gets two scores, and the C9 and C10 findings are listed separately as deferred by decision.

Round 11 (2026-12-18) asked four questions in `openspec/changes/versions-without-patches-and-docs/proposal.md`; the maintainer answered them on 2026-12-18:

- Q1 whether `GetValuesForSeriesByName` also accepts `fragment.series` now (recommended (a): docs now, the form after v2.0.0).
- Q2 whether the patch services change (recommended (a): no code change to `firmwarepatches`, pinned by tests; no software patch service).
- Q3 what round 11 does about binaries left behind (recommended (a): document that a delete leaves the binary, and let `Upsert` with a `File.Reader` delete the old binary as with a path, after the update and only when the url changed).
- Q4 how 11z counts the fake server gaps that stay after v2.0.0 (recommended (a): the second score of round 10 Q5 also leaves out N3, N4, N5, N10, N13 and N14).

Round 11 answers (2026-12-18, "Yes, use defaults"; Q1 to Q4 all (a)):

- Q1 Answer (2026-12-18): (a) Recommended. 11b documents the name rule of `GetValuesForSeriesByName` now; the `fragment.series` form comes after v2.0.0.
- Q2 Answer (2026-12-18): (a) Recommended. No code change to `firmwarepatches`; tests pin its query; no `softwarepatches` service.
- Q3 Answer (2026-12-18): (a) Recommended. The godoc says that a delete leaves the uploaded binary. `Upsert` with any `File` deletes the old binary like a path does, after a successful update and only when the url changed. This timing change is part of the answer.
- Q4 Answer (2026-12-18): (a) Recommended. The second score of 11z also leaves out N3, N4, N5, N10, N13 and N14.
- Reviewer question, Q3 delete timing: accepted under (a).
- Reviewer question, N12 F7 (a missing group or device id gives an empty list, not an error; ops-dashboard F7): goes into 11b as one godoc sentence (task 11b.7). It is no longer an open item.
