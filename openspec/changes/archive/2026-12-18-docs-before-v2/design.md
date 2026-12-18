## Context

- Checked on go-c8y origin/v2 at 105cd531 and go-c8y-cli origin/v3 at b9481849.
- Sources of platform facts: the live probe of go-c8y PR #324 (run 48578162585) and docs/c8y-oas.yml. Each doc sentence that states platform behavior names its source in the PR body of 10d or 10e (the probe, the OAS, or L1), so a reviewer can check it.
- The 9z apps read the module zip and `go doc`, not the repository: examples with their own go.mod are not in the zip.
- The doc gate of round 8 (PR 8h) checks doc comments and Markdown; the CI job of prepare-v2-release task 3.2 builds `package main` code blocks of the docs. The recipes of this change are `package main` blocks so the job compiles them.

## Goals / Non-Goals

**Goals:**
- Every doc finding of 9z is fixed, with the source of each platform statement.
- What the probe could not see is checked live before a doc states it (L1), or marked as not checked (Q3 (c)).
- A fresh-eyes test (10z) measures the result with the rubric of 8z and 9z.

**Non-Goals:**
- Typed identity bodies (C9) and typed series reads (C10): after v2.0.0 by decision (2026-12-11).
- Helpers that a recipe covers (`DeviceGroups.ListMembers`, `Identity.Ensure`, a create body from a managed object, a typed `Meta["found"]`): docs/ROADMAP_AFTER_V2.md, with reasons (Q4 of scoped-lists-and-connect-errors).

## Decisions

### D1 Install before the tag (C3)

- README "Install" gets a short subsection "Before v2.0.0": `go get github.com/reubenmiller/go-c8y/v2/pkg/c8y/api@<commit>` with a commit of the `v2` branch; Go records a pseudo-version (`v2.0.0-<date>-<commit>`, as go-c8y-cli's go.mod); a branch name such as `@v2` does not work; `@latest` works once v2.0.0 is tagged. The module needs Go 1.27: with an older `go` and the default `GOTOOLCHAIN=auto`, `go get` downloads the 1.27 toolchain and raises the go directive of your go.mod.
- The subsection is removed in the PR that tags v2.0.0 (prepare-v2-release task 4.4 gets a sub-item).

### D2 Dry run, retries and get-or-create (C4, C14, C15, C17)

- README.md:100 becomes: a dry run sends no request except the GET requests that look up a reference and the lookup and read of a `GetOrCreate`; a list or `ListAll` sends nothing and yields nothing; a create returns `Status` Skipped, `DryRun` true and a value with `ID() == core.DryRunID` and the fields of the body; do not pass that id to another call. (Offline probe on 105cd531.)
- `RetryOptions.Count`: "An explicit count above 0, also 3, the default number, retries them like any other network error."
- The godoc of the 12 `GetOrCreate` methods that set `Meta["found"]` (managedobjects, devices, agents, devicegroups, deviceprofiles, smartgroups, configuration, firmware items, versions and patches, software items and versions) and the shared text of `lookup.Family`: `Status` is `op.StatusCreated` when it created and `op.StatusOK` when it found; `Meta["found"]` is a `bool`; in a dry run the create is not sent and the result has `ID() == core.DryRunID`, so test `Result.DryRun` before using the id. The other four (`certificateauthority` and the three of `dtm`) do not set `Meta["found"]`; 10d checks what a dry run returns for them and adds the dry-run sentence where a create returns `core.DryRunID`, and writes `op.StatusCreated` where their godoc names a status.
- `Identity.Create`: `.IgnoreConflict()` turns a 409 into `Duplicate`, also when the external id is bound to another managed object; to make sure it is bound to this one, `Get` it and compare `ManagedObjectID()`.

### D3 Series parameters (C5)

- `AggregationInterval`: a number of 1 to 999 and a unit (`s`, `m`, `h`, `d`, `w`, `M`, `q`, `y`), for example `"1m"`, `"60s"`, `"5m"`, `"1h"`, `"7d"` (OAS). Other values, `"MINUTELY"` too, get 422 (probe). It wins over `AggregationType` (probe; the OAS says `AggregationType` is ignored when it is set with time series persistence). Each bucket is keyed by its start in UTC (probe: `5m` gave 15:10 and 15:15, `1h` gave 15:00).
- `AggregationType`: the legacy form (`DAILY`, `HOURLY`, `MINUTELY`; other values get 400, probe); prefer `AggregationInterval`.
- `AggregationFunction`: min and max when empty; the OAS says it needs `AggregationInterval` (400 otherwise); the probe got values with `AggregationType` too. Use it with `AggregationInterval`.
- `ListSeries` godoc: the shape of the answer (values keyed by time, one entry per series in series order) with a pointer to `MeasurementSeries.GetValuesForSeriesByName` and `ToFlatRows`.

### D4 Notification 2.0 messages and groups (C6, C7, C17)

- 10d (before L1): `StreamData` and `Message` fields: `Identifier` is the id to pass to `AcknowledgeMessage` (and what the platform sends again when a message is not acknowledged); `Action` is the action of the change; `Data` (`Payload`) is the JSON of the item as the REST API returns it, reduced to `FragmentsToCopy` when set; `Description` is the second header line, which names the source of the notification. The exact format and the action values come in 10e from L1.
- 10d: `SubscriptionFilter.TypeFilter`: a type or an `or` list of quoted types (OAS); a service that writes items of the APIs it reads should filter its own types, or it reads its own writes. The notification2-microservice example shows it.
- 10e (after L1; with Q3 (c) from the OAS, marked as such): a "Subscribe to a group" section in the api/notification2 package doc and docs/OBSERVABILITY.md: what a `mo` subscription on a group delivers per API (OAS: `alarmsWithChildren` and `eventsWithChildren` cover the group and its descendants; the other APIs only the group itself), and the recipe for other APIs (a `tenant` subscription with a filter on the group's members, or one subscription per device).
- 10e: what happens when a subscription is deleted while connected (from L1), so an app knows whether its stream ends or goes quiet, and the reconcile pattern when it goes quiet.

### D5 The device-agent recipe and example (C12)

- examples/device-agent: `client.Realtime().SetOnStateChange` sets a flag on `StateReconnecting` and, on `StateConnected` after it, starts the list of pending operations again in a goroutine, with the handled-id set that the recipe asks for. The README example list and OBSERVABILITY.md keep "follows this recipe in full", which is then true.
- OBSERVABILITY.md recipe: on `ErrSubscriptionRejected` the device id no longer exists (the recipe says so today); check with `Get` and `api.IsNotFound`, register the device again (`GetOrCreate` with `ext:`), then subscribe again. The Ctrl-C pattern: a context from `signal.NotifyContext`, range `Items`, treat `context.Canceled` as a clean stop, final reports with `context.WithoutCancel` and a timeout; no extra goroutine that closes the stream.
- OBSERVABILITY.md:99: add `Failed to send JSON message` (Info, a write on a connection that is already lost; kept at Info for go-c8y-cli's v2.59.0 output, which maps it in pkg/cmdutil/wslog.go:225).

### D6 Example links and the microservice example (C17)

- README: the links to the ten examples with their own go.mod point to `https://github.com/reubenmiller/go-c8y/tree/v2/examples/<name>`, and one sentence says that these examples are in the repository, not in the module download. The others keep relative links.
- examples/microservice/notification2-microservice/README.md: what the service does (a tenant subscription to events, the handler, health), how to run it locally against the fake server (docs/MICROSERVICE_LOCAL.md), the `TypeFilter` note, the build. main.go reads the listen address from `server.port` of the configuration (default 80, as `InitConfiguration` sets it), so `SERVER_PORT=8080` works locally.

### D7 Group trees (C18, C17)

- childassets doc and devicegroups package doc: a device group has `c8y_IsDeviceGroup` (`devicegroups.Create` adds it and the type `c8y_DeviceGroup`); a subgroup made by the UI has the type `c8y_DeviceSubgroup` and the fragment; the platform does not add the fragment to an object of that type (probe), so one made by hand may lack it; a device has `c8y_IsDevice`. A `package main` recipe walks a tree level by level with `bygroupid`, a seen-set against cycles, and the three tests above.

### D8 Missing application.properties (C17)

- `InitConfiguration` logs the missing file at Debug, with the path, and a file that exists but cannot be read at Warn. The microservice package is not used by go-c8y-cli.

### D9 Live check L1 (Q3)

- A probe PR (closed unmerged, as #312 and #324) with a `TestLive_` test in test/c8y_api_test that runs in the PR's test-live job and logs its results; the maintainer reads the run, or an agent reads the run log. It needs a user with `ROLE_NOTIFICATION_2_ADMIN` (Q3). It cleans up every object it creates.
- Facts to record: (1) for a group G with subgroup S and device D in S, and a device E directly in G, a `mo` subscription on G with each API (`alarms`, `alarmsWithChildren`, `events`, `eventsWithChildren`, `measurements`, `managedobjects`, `operations`): which items of G, E and D arrive; (2) the three header lines of a message for a create, an update and a delete of an alarm, an event and a managed object; (3) after a subscription is deleted while a consumer is connected: whether and when the socket closes and with which close code, the answer to an upgrade with the old token, and the answer to a token request for the deleted name; (4) a token with `expiresInMinutes=1`: its `exp`, the answer to an upgrade after expiry, and whether an open socket is closed at expiry; (5) whether a `typeFilter` with `or` is accepted, and the answer to one with `and`.

### D10 Follow-up 10e

- Fake: the facts of (3) and (4): the fake closes the consumers of a deleted subscription as recorded, and answers the old token and the token request as recorded; the expired token as recorded (10a assumed a 401 like an invalid token).
- `notification2.DescriptionSource(description string) (api, sourceID string, ok bool)`, re-exported in api/notification2, if (2) confirms a `/<tenant>/<api>/<id>` form; a non-generic function, so no compile cost per type.
- Docs of D4 that wait for L1.
- With Q3 (c): only the docs, from the OAS, marked "not checked live", and the function goes to the roadmap.

### D11 Task 10z (Q5)

- As 9z: four new agents that have not seen the SDK, the old apps or the round reports build four new apps from the docs alone (README, docs/, `go doc`), in domains that none of the nine earlier apps covered: a firmware and software repository sync, an alarm-to-ticket bridge on Notification 2.0, an operations dashboard backend with series, and a bulk device onboarding tool with bulk registration or certificates. Each builds with `-race` and runs against `c8y-fakeserver` built from the same commit, with `--realtime-subscribe-delay 150ms` and the control endpoint for drops. One reviewer re-runs the four round 9 apps and the five old apps with their workarounds for round 10 items replaced by the intended API.
- Same rubric as 8z and 9z (correctness first, then docs, ergonomics, errors, discoverability); each finding with a severity and a check on origin/v2. Target: 9 or 10 for every app and no confirmed high or medium finding. Findings that need C9 or C10 are counted as Q5 says.
- Recorded in prepare-v2-release task 4.4 (a table as for 8z and 9z), new items on docs/ROADMAP_AFTER_V2.md.

## Risks / Trade-offs

- L1 depends on a role change by the maintainer. Without it (Q3 (c)), v2.0.0 ships Notification 2.0 docs from the OAS only.
- The device-agent example grows by about 25 lines. It stays the one example of the recipe.

## Migration Plan

- 10d can start after 10a (its recipes and the example run against the fake in tests) and in parallel with 10b and 10c, but merges after 10b, because its godoc describes the scoped lists. L1 runs as soon as Q3 is answered. 10e after L1. The CLI pin after 10e. 10z last.

## Decisions (answered 2026-12-16)

- Q3 and Q5 (proposal.md).

Answer (2026-12-16): (a) Recommended. The maintainer grants `ROLE_NOTIFICATION_2_ADMIN` to the CI user, or adds the credentials of a test user with that role as CI secrets, so L1 runs. No agent creates an identity.

Answer (2026-12-16): (a) Recommended. Each app gets two scores, and the C9 and C10 findings are listed separately as deferred by decision.

## Implementation notes (PR 10d)

- The group tree recipe is in docs/GROUP_TREES.md, not in a package doc. The doc snippet gate skips a block with a package clause in a doc comment, and the code-block job builds `package main` blocks of Markdown files only. The childassets and devicegroups package docs hold the facts and link to the page. The recipe test extracts the program from the page and builds it, so the page cannot drift from the test.
- The tests of the examples with their own go.mod (device-agent) and of the recipe build and run the program as a process, in `internal/pkg/exampletests` of the root module: a nested module cannot import `internal/pkg/fakeserver` without new test dependencies, and CI runs `go build` and `go vet` only in the example modules. The tests skip with `-short`.
- `examples/measurement-series` got a `run(ctx, flagSet, args, out)` function, so a test can call it. Its behavior is the same.
- `examples/device-agent` also stops cleanly on Ctrl-C now: `Items` ends with `context.Canceled` and `run` returned it as an error, which `log.Fatal` printed. The recipe in OBSERVABILITY.md says to treat it as a clean stop.
- The manifest of the notification2-microservice example said `PER_TENANT` and asked for no event role, while main.go says MULTI_TENANT and now writes events. It is `MULTI_TENANT` with `ROLE_EVENT_ADMIN`.
- What a dry run returns for the four `GetOrCreate` methods without `Meta["found"]` (checked by the offline probe and by reading the code; the fake server has no DTM endpoints): `dtm Assets.GetOrCreate` returns the dry-run create with `core.DryRunID`; `dtm Definitions.GetOrCreate` returns a skipped dry-run create without an id; `dtm SubAssets.GetOrCreate` fails with the not found error of the read which follows the create (nothing was created); `CertificateAuthority.GetOrCreate` returns the lookup, so the not found error when the tenant has none. The last two are existing behavior and are documented as it is. They are candidates for a fix after v2.0.0 (a dry-run create should not be followed by a read).
- `firmwarepatches.GetOrCreate` in a dry run fails with the not found error of the firmware lookup when the firmware does not exist (the firmware versions and the other repository services return the dry-run create). Documented.

### Implementation note (10e, after L1)

- L1 ran on 2026-12-18 (run 50282116952; PR #333 closed unmerged, branch deleted). The role was present on the first try, so no rerun was needed. The subscriber name must be alphanumeric (the token request answers 422 for an underscore).
- D10 assumed that the fake would close the consumers of a deleted subscription. L1 shows the platform does not: the socket stays open and silent, the token request still answers 200, and the old token still upgrades once the first consumer is closed. The fake already behaved so (its queue of the deleted subscription is dropped on the next publish, the socket stays); 10e pins it with a test and documents it, and the spec scenario "the client's next connect gets the recorded answer, which the client treats as ErrSubscriptionRejected" does not apply: the recorded answer is 101. A second consumer of the same subscriber gets 409 on the platform; the fake still replaces the first connection (listed under "does not do yet").
- An expired token: the platform allows no clock skew, so the fake no longer has the 5 seconds of leeway and answers with the platform's text (`... (public key SHA256 signature: <hex>): JWT expired at ... Allowed clock skew: 0 milliseconds.`; the fake hashes its signing key). The SDK reused a token until 5 seconds after its `exp` (`WithLeeway(5s)` in `RenewToken` and `HasExpired`), which the platform refuses with 401, and a refused upgrade ends the client with `ErrSubscriptionRejected`. Review fix: `RenewToken` and `HasExpired` now treat a token as expired from 5 seconds before its `exp`, so a reconnect gets a new token (go-c8y v0.38.0 of the v2.59.0 CLI retried a refused reconnect, so it recovered after the 5 seconds; this keeps the stream going as v2.59.0 did).
- `typeFilter` of the fake follows fact 5 for the `or` forms (bare, single and double quotes, two or more terms) and refuses `and` with the platform's error type and message. `c8y_*` is stored as a literal type, because the delivery with a wildcard was not probed.
- `DescriptionSource` is in `pkg/c8y/notification2` and re-exported in `pkg/c8y/api/notification2`. It accepts exactly three non-empty segments after a leading slash. L1 recorded the description for a subscription on a device only (fact 1 counted sources from the payload), so the docs do not say whether the id of an `alarmsWithChildren` message is the group or the item's source, and point to the payload's `source.id`.

### Implementation note (10z)

- Task 10z.2 asks to re-run the nine earlier apps. Their sources were deleted by a routine cleanup of the scratch directory on 2026-12-16; only their reports survive. Instead, the reviewer wrote one small Go program per confirmed 9z finding (C1 to C18) and per medium or high friction item of the four round 9 apps, which reproduces the 9z evidence against `e67e5327` and the fake server of the same commit, and re-scored each app from its 9z score by the findings now fixed or still open. Every round 10 item is fixed; C9 and C10 stay open by decision.
- The four new apps of 10z.1 build and run with `-race` against the fake server and were run again by the reviewer. They test with a scenario driver or a scripted run against the fake server, not with `go test` files.
- Two findings of the new apps were worse than reported. repo-sync saw that the firmware version list also returns patches; `Versions.GetOrCreate` of a version also returns a patch with that version as found, so it is rated high. ops-dashboard saw that the name form of `GetValuesForSeriesByName` is not documented; with two fragments that share a series name it returns the first, so it is rated medium.
- The scores, the findings and the verdict are in prepare-v2-release task 4.4 and docs/ROADMAP_AFTER_V2.md ("Round 10 usability test (10z)"). The pass bar is not met.
- At the archive, the requirement "A deleted Notification 2.0 subscription ends its consumers as on the platform" was synced into openspec/specs/fake-server-fidelity/spec.md as it was written before L1. Its scenario said that the fake closes the socket and that the next connect is rejected; L1 showed the opposite (Implementation note (10e)), and the fake follows L1. The main spec now says what the fake and the platform do: the socket stays open and quiet, the token request answers 200, and an expired token gets 401.
