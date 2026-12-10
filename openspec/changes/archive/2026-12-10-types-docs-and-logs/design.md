## Context

- Checked on go-c8y origin/v2 at 5fee4e23, go-c8y-cli origin/v3 at 5b6ecb86e and go-c8y-cli tag v2.59.0 (go-c8y v0.38.0, whose realtime and notification2 clients printed the v2.59.0 log texts).
- Live probe (go-c8y PR #312, closed unmerged; run 48430149920). Tree: group G holds subgroup S (child asset), device d1 (child asset) and addition addG (child addition); S holds device d2 and addition addS; d1 has the child device cd. `ManagedObjects.ListAll` with `Query: "bygroupid(G)"` (also with `$filter=`) returned {S, d1, addG}; `bygroupid(S)` returned {addS, d2}; `bygroupid(d1)` returned {cd}. With the device query (the `q` parameter) `bygroupid(G)` returned {d1}; `bygroupid(G) and has(c8y_IsDevice)` returned {d1}. `ChildAssets.List(G)` returned {S, d1} and `ChildAdditions.List(G)` {addG}.
- Round 8 decided: child list items stay `ManagedObject` references (Q1 b) and the docs give the recipes; the pipeline contract with `OnSkipped` (Q4 a); the dry-run Info line was shortened (public-surface "The dry-run log line is short"). Round 7 decided that retries log at Debug.

## Goals / Non-Goals

**Goals:**
- A slice of measurement values goes into the options as it is.
- A caller with a slice source learns every item that was not done, without its own diff.
- The `bygroupid` recipe says what it returns, and the fake returns the same.
- The docs answer the last questions of the re-run (partial outcome, large inputs, create unless open).
- Log records read well in the text and the JSON handler, and a normal run of a stream or a dry run is quiet at Info.
- go-c8y-cli prints the v2.59.0 log text.

**Non-Goals:**
- Typed series reads (docs/ROADMAP_AFTER_V2.md) and `CreateManyStream` (openspec change measurement-create-stream, after v2.0.0).
- An `Operations.CreateUnlessOpen` method (roadmap; this change gives the recipe).
- A log message catalog or stable message ids.

## Decisions

### D1 Measurement values field (Q3)

- `measurements.CreateOptions` gets `Values []model.MeasurementFragment`, documented as "the measurement values, built with `model.MeasurementValue` or `model.Series`". The body builder merges `Fragments` first and then `Values`, each under its key, so a value wins over a fragment with the same key.
- `CreateManyOptions.Items` are `CreateOptions`, so each item takes `Values` too.
- The godoc examples of `Create` and `CreateMany`, the README and examples/create-measurement use `Values`. `Fragments` stays for other fragments (`c8y_Position`, `model.Frag`).
- Alternative not taken (Q3 was answered (a) on 2026-12-10): with (b), D1 is replaced by `model.FragmentsOf[T model.Fragment](items ...T) []model.Fragment` in package model and the docs show `Fragments: model.FragmentsOf(values...)`. With (c), both ship.

### D2 Report the items never read

- `pipeline.Options.ReportUnread bool`. When the run stops early (the context ended, or `MaxErrors` or `ErrorThreshold` stopped it) and `ReportUnread` is true, the pipeline keeps reading the source after the workers stopped, without calling `fn`, and passes each item to `OnSkipped` and counts it in `Stats.Skipped`. An error element that the source yields then is not counted as a failure (the round 8 rule). The final `OnProgress` has the final count.
- The default stays false: a lazy source (a `ListAll` iterator) would keep sending requests, at least until its context ends. The doc says to use it with `FromSlice`, `Values` of a slice or `FromChannel` of a closed channel.
- The doc of `OnSkipped` replaces "Items that were not read from the source are not reported" with a pointer to `ReportUnread`.
- Alternative not taken: a `Stats.Unread` count. It needs the length of the source, which an `iter.Seq2` does not have, and it would not say which items.

### D3 The scope of bygroupid

- The package docs of childassets (doc.go:12-21), childdevices and childadditions say: `bygroupid(<id>)` returns the full objects of the direct children of `<id>`, that is its child assets, child additions and child devices, and not the children of those; add `has(c8y_IsDevice)` (or use the device query) to keep the devices; walk the tree level by level for a subtree, or use the IDs recipe. The example stays.
- The fake server's `groupMembers` (handler_inventory.go:531-551) returns the direct children (the three relations of the id, one level). `descendants` (source_assets.go:42), which `withSourceAssets` of alarms uses for its subtree, is unchanged.
- The fake test `TestInventoryQuery_ByGroupIDAndNot` (cli_gaps_test.go:143-209) is changed to expect {in-group, addition} for the group (not the nested child device of in-group), and gets a new check that `bygroupid(in-group)` gives {nested}.
- The live test of the probe moves into test/c8y_api_test as `TestLive_ByGroupIDScope` and runs in the PR's test-live job.

### D7 A typed child id (BREAKING, answered 2026-12-10)

- The `Assign` calls of the child reference packages take the child id as a typed option (`ChildID string`), validated before the request, not as an untyped `Body` that holds a `childID`. The body sent to the platform is unchanged. It is a source break before v2.0.0 with no shim; the CHANGELOG lists the migration.

### D8 A dry-run create is obvious (answered 2026-12-10)

- Smallest sound design: `Result.DryRun` already says it; the value of a create in a dry run is no longer the zero value but a value whose id is the documented constant `core.DryRunID` (`"dry-run"`), with the fields of the request body copied in where the type has them. Nothing else changes: no new type, no extra field. The godoc of `WithDryRun` and the dry-run example say that the id is a placeholder and must not be used in a later call.

### D9 Running a microservice locally (answered 2026-12-10)

- A recipe in the pkg/microservice package doc and docs/: start the fake server, set the environment variables the package reads (platform URL, bootstrap or service credentials), run the service; or point the same variables at a real tenant, and say which calls need the bootstrap user. A runnable example in examples/ is the offline test.

### D4 Docs

- `CreateMany` doc: `BatchAppliedPartial` (the error names a marker fragment in `Marker`): the items that carry the marker were written; list them by the fragment and send the others. The live tests did not see a partial measurement collection, so the doc says what to do if it comes, not that it does.
- A recipe in the measurements package doc: split a large input with `slices.Chunk`, send each chunk with `CreateMany`, and compute the position of a failed item as the start of the chunk plus `BatchError.Index`; with `BatchAppliedUnknown`, read back before sending again. It links the roadmap item `CreateManyStream`.
- A recipe in the operations package doc and the device agent guide: create an operation unless one is open: list the operations of the device with status `PENDING`, then `EXECUTING` (the platform takes one status per request), filter by the fragment, create only when none is found; it says that two callers can still race and that the platform has no conditional create.

### D5 Log records

- L1: a message is a constant string; values go into attributes. `Retrying in %ds` becomes `Retrying` with `retryIn`; `Establishing connection to %s` becomes `Establishing connection` with `url`; the notification2 `Subscribing to %s` becomes `Subscribing` with `subscription` (not the realtime message "Subscribing to pattern", which the CLI maps to its "Listening to subscriptions" line). Existing attribute names stay, so the CLI mappings of today keep working. pkg/remoteaccess `Proxying traffic to %v via %v for %v` (client.go:178, :265) becomes `Proxying traffic` with `remote`, `via` and `client`; go-c8y-cli logs that package at Warn and above only (pkg/cmd/remoteaccess/rasession/rasession.go:76), so it does not see it. Out of scope: the warning of `Microservices.Deploy` for a missing manifest (microservices/microservices.go:50), whose text go-c8y-cli prints for `microservices create`; it stays as it is.
- L2: an attribute that holds a duration is written as duration text with `slog.String(key, d.String())` (an internal helper), in every handler: `retryIn`, and `duration` and `wait` of the debug log. `time.ParseDuration` reads it back.
- L3: a normal close logs at Debug: in the realtime client "ws ReadJSON" and "Connection has been closed by the client" when the close was asked for, "Context cancelled, unsubscribing", "Context cancelled before subscription completed" and "Successfully disconnected with server"; in notification2 "Channel has been closed", "Worker is shutting down" and "unsubscribing". A lost connection keeps its Info lines ("ws ReadJSON" with the error, "Handling connection error. You need to reconnect").
- L4: without a dry-run handler, "DRY RUN" (middleware and websocket) and "DRY RUN subscribe" log at Debug; "DRY RUN headers" stays at Debug. The doc of `WithDryRun` says how to see the requests (a handler, `Result.Request`, or a Debug logger).
- docs/OBSERVABILITY.md lists the records of the websocket clients with their levels and attributes.

Implementation note (9g): the Notification 2.0 `websocket error` record (the read failed) is logged at Info while the client is open and at Debug when the client was closed, because a close makes the read fail with "use of closed network connection" and the quiet-close scenario needs no Info record. v2.59.0 logged it at Info, so the CLI handler for notification2 keeps it (and "Channel has been closed") at Info. The helper for duration text is `internal/pkg/logattr.Duration`, because `pkg/microservice` and `pkg/remoteaccess` cannot import `pkg/c8y/internal`.

### D6 go-c8y-cli keeps v2.59.0 (9g CLI)

- pkg/cmdutil/wslog.go maps `Retrying` to `Retrying in <seconds>s` (the integer seconds of `retryIn`), `Establishing connection` with `url` to `Establishing connection to <url>` (today the mapping reads `to`, wslog.go:165-166), and the notification2 `Subscribing` to `Subscribing to <subscription>`.
- The realtime handler logs Debug records at Info already (`debugAsInfo`), so the realtime lines of L3 keep their v2.59.0 level. The notification2 handler (pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go:134-138) gets a list of messages that v2.59.0 logged at Info ("Channel has been closed"; "Worker is shutting down" and "unsubscribing" stay dropped as today).
- wslog_test.go gets a case per new mapping; tests/offline/realtime/subscribe_parity.yaml and the notification2 offline tests pass unchanged.

### Implementation note (PR 9f)

- D7: `AssignOptions` has `ChildID string` only. The list-of-ids form of the old `Body` and the reference or managed-object map forms are gone, with no replacement: one `Assign` call per child. The request for one id is unchanged. Two golden cases of the old crud-shape tests (`Assign map` and `Assign raw`, which sent a managed object as the body) and `Assign ids` were removed with the forms. An empty `ChildID` fails with `core.ErrEmptyID` before the request.
- D8: only a POST that builds a value gets the placeholder (the request body, when it is a JSON object, with `id` set to `core.DryRunID`). A stream body is not read, so the value then holds the id only. Other calls keep the zero value.
- D2: `Stats.Completed` counts the failed items too (as before), so the invariant of the spec reads `Completed + Skipped == total` (Failed is part of Completed).
- 9f.7: a CLI PR was needed after all (go-c8y-cli #910): the eight assign commands set `ChildID` (the requests are the same), and `ui plugins create` stops after the dry-run create of a new plugin by `Result.DryRun` instead of an empty id, which D8 made `core.DryRunID`. Its CI ran the five offline suites in place of a local run.
- D3: `TestInventoryQuery_ByGroupIDProbeTree` builds the tree of the live probe in the fake and checks the four sets of the spec.
- D9: the example `examples/microservice/local-run` belongs to the root module (no go.mod), so `go test ./...` runs its test against the fake server.

### Implementation note (9z)

- 9z.2: four new apps in four of the five domains (a device agent, a series export, a tenant migration, a Notification 2.0 microservice); the CLI-like admin tool was not built. Each agent built with `-race` and ran its app against the fake.
- 9z.5: high and medium findings remain, so a round 10 is needed. Its design is not part of the 9z PR: the findings are listed on docs/ROADMAP_AFTER_V2.md, each marked before or after v2.0.0, and the maintainer decides the scope.
- 9b (EXTRA 2) is only partly met: a rejection during a reconnect names the status, but a rejection at the first connect of a new client (the microservice helper creates the subscription again and connects a new client) still reads `websocket: bad handshake`. It is on the roadmap list as a before-v2.0.0 item.

## Risks / Trade-offs

- [A log consumer parses the old texts or the nanoseconds] -> the SDK never promised its log text; the CHANGELOG lists each changed record; the CLI keeps its output through its handler.
- [`ReportUnread` with a lazy source reads more] -> off by default; the doc names the safe sources.
- [The fake no longer returns the subtree for `bygroupid`] -> that was wrong. The SDK uses `bygroupid` only for the versions and patches of software and firmware items (softwareversions, firmwareversions, firmwarepatches), which are direct child additions of the item, so their results do not change; the CLI offline suite (firmware and software versions included) runs against the new fake in 9f.
- [`Values` and `Fragments` both set the same key] -> the order is documented: `Values` win.

## Compile cost

`CreateOptions.Values` is a field; the conversion runs in the non-generic body builder. `ReportUnread` adds a branch to the generic `execute`, compiled only by callers of pipeline (the compile-cost probe does not use it). The log changes are in non-generic code. `TestCompiledFunctionBudget` stays at or under 2,093 functions and under 330,000 bytes (arm64); each PR body gives both numbers.

## Test strategy

Offline: `Create` and `CreateMany` with `Values` (and with `Values` and `Fragments` on the same key) send the expected body; a pipeline over `FromSlice` of 12 items with one worker, canceled during the third call, with `ReportUnread` reports 9 skipped items and `Completed + Failed + Skipped == 12`, and without it reports only the items read (`-race`); the fake `bygroupid` tree of the probe gives the probe's sets; the doc gate type-checks the new recipes; a JSON logger records `"retryIn":"1s"` and `"wait":"2s"`; closing a realtime stream and a client, and a Notification 2.0 client, logs nothing above Debug; a dry-run create without a handler logs nothing at Info. The live test `TestLive_ByGroupIDScope` runs in the PR's test-live job. In go-c8y-cli, wslog_test.go and the realtime and notification2 offline suites.
