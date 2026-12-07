This change is third in round 7 (openspec/config.yaml). It starts after the names-types-and-surface PRs are merged. Every task except 7e.5 is marked (Q4): it waits for the maintainer's answer in proposal.md. With (a) or (b) the tasks run as written; with (c) the tasks marked (Q4) move to docs/ROADMAP_AFTER_V2.md, and 7e.5 keeps only the "Device agent" section and examples/device-agent (no `Wait` Example, no `Count` or `GetOrCreate` godoc). 7e and 7f are independent and can be reviewed in parallel; each SDK PR goes into `v2`, and 7f has one go-c8y-cli PR into `v3` pinned to the SDK PR head.

## 7e. Wait, Count, GetOrCreate (SDK PR 7e, size M; no CLI PR)

- [ ] 7e.1 (Q4) `operations.WaitOptions`, `Service.Wait`, `*WaitError`, `ErrFailed`; `types.OperationStatus.IsTerminal()`; the non-generic `httpcore.pollUntil` (design.md D1)
- [ ] 7e.2 (Q4) `CountOptions` (alias of `ListOptions`) and `Count` for events, measurements and operations; the non-generic `httpcore.ExecuteTotal`; `core.ErrNoTotal` (design.md D2)
- [ ] 7e.3 (Q4) `lookup.Family.GetOrCreate` and `GetOrCreate` on agents, devicegroups, deviceprofiles and smartgroups, with the defaults of each `Create` (design.md D3); `TestServiceShape` passes with no new exception entry
- [ ] 7e.4 (Q4) Offline tests for every scenario of the operation-wait spec and the service-shape delta (the list in design.md, test strategy); `TestCompiledFunctionBudget` unchanged; `go test -race ./pkg/...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`
- [ ] 7e.5 Docs: the "Device agent" section of the operations package doc and examples/device-agent (design.md D6); the operations Example (create, then `Wait`) with its hidden `TestExample`; godoc of `Count` (one page per item, the platform counts) and `GetOrCreate` (scoped lookup, the race of two callers); docs/API_DESIGN.md:585 (which services have get-or-create; no inventory `Upsert` yet); README feature list; CHANGELOG

## 7f. Notification 2.0 terminal error and StreamClient (SDK PR 7f, size S-M)

- [ ] 7f.1 (Q4) pkg/c8y/notification2: `ErrSubscriptionRejected`; `dial` keeps the handshake status; `reconnect` stops at an error that wraps it; `Client.Err()` and `Client.Done()`; `NewStream` sets `Cause: client.Err` (design.md D4)
- [ ] 7f.2 (Q4) api/notification2: the token renewal of `CreateClient` wraps `ErrSubscriptionRejected` for a 4xx other than 408 and 429; `StreamClient` with the forwarder that also stops on `client.Done()`; `SubscribeStream` uses it (design.md D5)
- [ ] 7f.3 (Q4) Offline tests for every scenario of the realtime-streams delta (rejected renewal, rejected upgrade, 503 upgrades keep retrying, `StreamClient` with a caller-connected client, the dry run of `SubscribeStream` unchanged), goroutine baseline checks, `-race`; `TestCompiledFunctionBudget` unchanged
- [ ] 7f.4 (Q4) Docs: godoc of `ErrSubscriptionRejected` (what ends a stream, how to resubscribe), `StreamClient` and `Client.Err`; the notification2 package doc; CHANGELOG (behavior fix: a stream that hung forever ends with an error)

## 7f (CLI). Use StreamClient (CLI PR 7f, size S)

- [ ] 7f.5 (Q4) Pin the SDK PR 7f head; pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go: keep `CreateClient`, `SetConnector`, `ConnectContext` and their error mapping, replace the forwarder and the `NewStream` call (lines 267-304) with `notification2.StreamClient`; in the `Items` loop map `ErrSubscriptionRejected` to a command error with exit code 100 (design.md D7)
- [ ] 7f.6 (Q4) Offline tests: a fake websocket that rejects the reconnect makes `c8y notification2 subscriptions subscribe` exit 100 with the message; `--dry` still shows the token requests and connects; the existing notification2 suites with no expectation changes
- [ ] 7f.7 (Q4) docs/proposals/BREAKING_CHANGE_CANDIDATES.md (websocket commands): v2.59.0 retried forever after a deleted subscription or a rejected upgrade; v3 exits 100 (round 5 decision for terminal realtime errors). The maintainer may dispatch the manual live notification2 test after the merge; this change does not dispatch it

## 7z. Close

- [ ] 7z.3 The PRs of 7e and 7f merged (or moved to the roadmap with Q4 (c)); archive this change; operation-wait becomes a main spec
