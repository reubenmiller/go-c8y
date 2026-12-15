## Why

Round 10 closes the confirmed findings of the round 9 fresh-eyes test (task 9z, 2026-12-10) that are not deferred by decision. This change takes the documentation findings, which all four new apps hit (C3 to C7 medium, C12 to C15 and C17 low), the recipes asked for in C18, a live check of the Notification 2.0 facts that the round 10 probe could not see, and the closing usability test (10z). Wrong docs are cheap to fix now and expensive once v2.0.0 is tagged and copied. docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover these items; the 9z report and the live probe of round 10 are their source.

Each item was checked on origin/v2 at 105cd531. Platform facts come from the live probe of go-c8y PR #324 (closed unmerged; run https://github.com/reubenmiller/go-c8y/actions/runs/48578162585) or from docs/c8y-oas.yml; what neither settles waits for the live check L1.

1. **C3: install before the tag.** README.md:15 says `go get github.com/reubenmiller/go-c8y/v2/pkg/c8y/api@latest`, which fails while there is no v2 tag ("no matching versions for query latest"; all four new apps). `@v2` fails too (a branch name that looks like a version). go.mod needs `go 1.27.0` (go.mod:62), so an older `go` switches the toolchain and raises the go directive (the apps' logs: "switching to go1.27.5"). go-c8y-cli pins a pseudo-version (`v2.0.0-20261210114155-105cd531fcc0`, go.mod:31 of go-c8y-cli v3).
2. **C4: the README dry-run sentence is stale.** README.md:100 says a dry run "returns a `Skipped` result with no data". Since 9f a create returns a value with `ID() == core.DryRunID` and the fields of the body (core/error.go:413-417). The offline probe: a dry-run `DeviceGroups.GetOrCreate` returns `Status` Skipped, `DryRun` true, `ID()` `dry-run`. The same sentence says a dry run "sends no request which changes data"; the probe shows that a dry-run `ListAll` sends no request at all and yields nothing (C17).
3. **C5: `AggregationInterval` godoc is wrong.** measurements/api.go:580 says 'for example "MINUTELY"'. Live probe: `MINUTELY` gets 422 "Invalid aggregation interval: MINUTELY"; `1m`, `60s`, `5m`, `1h` work; with both parameters `aggregationInterval` wins. The OAS says the same (an integer of 1 to 999 and a unit; `aggregationType` is superseded and ignored with time series persistence; docs/c8y-oas.yml:16557-16572, :25384-25411). The OAS also says `aggregationFunction` without `aggregationInterval` is a 400 (:16594); the probe got 200 with `aggregationType=MINUTELY`.
4. **C6: Notification 2.0 message fields have no doc.** `notification2.StreamData` (notification2/stream.go:14-23) and `Message` (notification2.go:209-214) document neither `Identifier` nor `Description` nor `Action`. `parseMessage` (notification2.go:635-672) reads them from the first three header lines.
5. **C7: nothing says what a subscription on a group delivers.** The OAS does: in the `mo` context `alarmsWithChildren` and `eventsWithChildren` cover "the managed object identified by the `source.id` field, and all of its descendant managed objects"; the other APIs are listed without children (docs/c8y-oas.yml:32396-32397). No SDK doc or recipe says so, and the fake (until 10a) delivered nothing for children. The round 10 probe could not check it (403 for every Notification 2.0 call: the CI user has no `ROLE_NOTIFICATION_2_*`).
6. **C12: the device-agent example does not follow its recipe.** docs/OBSERVABILITY.md:199 says `examples/device-agent` "follows this recipe in full"; the example lists the pending operations once and never again after a reconnect (examples/device-agent/main.go:81).
7. **C14, C15: two godoc gaps.** `RetryOptions.Count` (client.go:448-457) says an explicit count above 0 retries a refused connection, but not that 3, the default number, counts as explicit (fleet-health copied it into a flag). No `GetOrCreate` godoc (16 methods; the 12 of the inventory family and the repository services: managedobjects, devices, agents, devicegroups, deviceprofiles, smartgroups, configuration, firmware items, versions and patches, software items and versions, plus the certificate authority and three in dtm) says that a dry-run create has the id `core.DryRunID`; tenant-as-code passed it into the next call.
8. **C17: small doc items.** Ten examples have their own go.mod (alarms-cli, cli-login-preference, create-measurement, device-agent, device-enrollment, list-devices-by-query, oauth2-client-credentials, software-uploader, tenant-sync, tfa-login), so the relative README links (README.md:385-397) lead nowhere in the module download. examples/microservice/notification2-microservice/README.md is the helloworld text and ends with a dangling `c8y` line; its main.go listens on `:80` only (:103). A missing application.properties logs a Warn (pkg/microservice/configuration.go:46). The GetOrCreate godocs say "Status Created" (devicegroups/api.go:150 and three more), not `op.StatusCreated`, and do not say that `Meta["found"]` is a `bool`. The childassets doc (doc.go:13-17) does not say how to tell a subgroup from a device. docs/OBSERVABILITY.md:99 lists the Info records of a lost connection but not `Failed to send JSON message` (realtime_client.go:1761). No doc mentions `TypeFilter` for a service that reads the events it writes (n2-microservice looped). `Identity.Create(...).IgnoreConflict()` does not say that a duplicate can be bound to another object.
9. **C18: recipes.** A group tree walk (series-export and n2-microservice wrote one), with the subgroup test.

### Corrections to the report

- C14: the field doc already has the rule; only "even 3" is missing. A one-line change.
- C7: the OAS answers the question for alarms and events; the live check confirms it and covers the other APIs.

## What Changes

- README: install before the tag (pin a commit; the pseudo-version; the toolchain switch); the dry-run sentence (a create returns `core.DryRunID`; lists send nothing and yield nothing; lookups are sent); absolute links to the examples that have their own go.mod.
- Godoc: `ListSeriesOptions.AggregationInterval`, `AggregationType` and `AggregationFunction` from the probe and the OAS; `RetryOptions.Count`; every `GetOrCreate` (dry-run id, `op.StatusCreated`, `Meta["found"]` is a bool); `notification2.StreamData`, `Message` and the api/notification2 package doc (the fields, `TypeFilter`, a subscription on a group); `Identity.Create` and `IgnoreConflict`; the childassets and devicegroups docs (a subgroup and a device, a tree walk recipe).
- docs/OBSERVABILITY.md: the device-agent recipe gets what to do on a rejected subscription (the device is gone: check with `Get`, register again) and the Ctrl-C pattern; `Failed to send JSON message` joins the list of Info records.
- examples/device-agent re-lists the pending operations on `StateConnected` after `StateReconnecting`, as the recipe says. examples/microservice/notification2-microservice gets a README that describes it and a configurable listen address.
- `microservice`: a missing application.properties is logged at Debug. **BREAKING** only for log output of a microservice (not used by go-c8y-cli).
- Live check L1 (Q3) for the Notification 2.0 facts, then PR 10e: a deleted subscription closes its consumers in the fake as the platform does, the docs of C6 and C7 state what L1 recorded, and `notification2.DescriptionSource` if the header format is confirmed (Q4 of scoped-lists-and-connect-errors).
- Task 10z: the fresh-eyes usability test that ends round 10 (Q5).

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `public-surface`: the docs before the tag, series parameters, Notification 2.0 messages and group subscriptions, the device-agent example, example links, recipes.
- `microservice-tenant-lifecycle`: a missing application.properties is not a warning.
- `fake-server-fidelity`: a deleted Notification 2.0 subscription closes its consumers (after L1).
- `realtime-streams`: the source of a Notification 2.0 message (after L1).

## Impact

- go-c8y: README.md, docs/OBSERVABILITY.md, docs/OFFLINE_TESTING.md, godoc of measurements, notification2, api/notification2, client.go, identity, childassets, devicegroups and every `GetOrCreate`; examples/device-agent, examples/microservice/notification2-microservice; pkg/microservice/configuration.go; after L1 internal/pkg/fakeserver and pkg/c8y/notification2. SDK PRs: 10d (docs, examples, log level; size M) and 10e (after L1; size S). L1 is a probe PR that is closed unmerged, as #312 and #324.
- Compile cost: 10d changes no exported code. 10e adds one non-generic function. `TestCompiledFunctionBudget` must not rise.
- go-c8y-cli v3: no CLI-visible path changes in 10d or 10e. The realtime log records keep their texts and levels (only the doc lists one more). The microservice package is not imported by the CLI (grep on b9481849). One CLI PR pins go-c8y to the head after 10e and runs the offline suites (check only), before 10z.

## Decisions (answered 2026-12-16)

### Q3. How are the Notification 2.0 facts settled that the round 10 probe could not see?

The probe's CI user has no `ROLE_NOTIFICATION_2_*` role, so every subscription and token call got 403. Open facts: what a group subscription delivers (C7), the header format of a message (C6), what happens to the sockets and the token of a deleted subscription (C8), and the answer to an expired token.

- (a) Recommended: the maintainer gives the CI user `ROLE_NOTIFICATION_2_ADMIN` (or adds the credentials of a dedicated test user with that role as CI secrets). L1 then runs as a probe PR (closed unmerged) in the test-live job, and 10e follows what it records. No identity is created by an agent.
- (b) Alternative not taken: The maintainer approves that the probe creates a temporary user with that role and deletes it at the end. Same facts; it changes tenant identities during a CI run, which the live suite avoids today (user tests are `SkipLive`).
- (c) Alternative not taken: No live check before v2.0.0. 10e writes C6 and C7 from the OAS and the SDK parser, the fake keeps its conventions (marked "not checked live" in docs/maintainers/FAKESERVER_COVERAGE.md), and `DescriptionSource` moves to the roadmap. The docs may be wrong about a platform detail in v2.0.0.

Tasks L1.1 to L1.3 and 10e.1 to 10e.4 depend on Q3.

### Q5. How does 10z count the findings that need C9 or C10?

Typed identity bodies with get-or-create (C9) and typed series reads (C10) stay after v2.0.0 by decision (2026-12-11). Apps that copy users or export raw values will hit them again.

- (a) Recommended: each app gets two scores, as built and without the findings that need C9 or C10. The pass bar (9 or 10 for every app, no confirmed high or medium finding) uses the second score, and the findings that need C9 or C10 are listed separately as "deferred by decision" with the apps that hit them. The maintainer sees both.
- (b) Alternative not taken: Alternative not taken: One score with everything. The bar cannot be met by an app that needs C9 or C10, whatever round 10 does.
- (c) Alternative not taken: Alternative not taken: One score, and findings that need C9 or C10 are dropped from the report. Hides evidence the maintainer may want for the after-v2 plan.

Task 10z.4 depends on Q5.

Answer (2026-12-16): (a) Recommended. The maintainer grants `ROLE_NOTIFICATION_2_ADMIN` to the CI user, or adds the credentials of a test user with that role as CI secrets, so L1 runs. No agent creates an identity.

Answer (2026-12-16): (a) Recommended. Each app gets two scores, and the C9 and C10 findings are listed separately as deferred by decision.
