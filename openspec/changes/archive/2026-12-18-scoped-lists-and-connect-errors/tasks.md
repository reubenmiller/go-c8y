This change is second in round 10 (openspec/config.yaml). It has two SDK PRs into `v2` (10b, 10c) and two go-c8y-cli PRs into `v3` (10b CLI, 10c CLI), each pinned to the head of its SDK PR. 10b needs the fake of 10a (the HTML page of a refused upgrade). 10c is independent of 10b. The platform facts come from the live probe of go-c8y PR #324 (closed), so no live check comes first. Tasks marked (Q1) or (Q4) follow the answers in proposal.md.

## 10b. Scoped lists, connect errors, attempts (SDK PR 10b, size M)

- [x] 10b.1 (Q1) Default scope in `List` and `ListAll` of devicegroups, agents, smartgroups and deviceprofiles, applied before the fold and before `ListAllByCursor`; package docs and `ListOptions.Query` godoc say what an empty query lists, that a caller's query is not scoped, and how to list a subgroup without the fragment (design.md D1)
- [x] 10b.2 (Q1) `agents.ListOptions.Query` sent as `query`, lists and name lookup; replace `TestList_SendsQueryAsQ`; godoc points to `Devices.List` for agents that are devices (design.md D2)
- [x] 10b.3 (Q1) Offline tests for the scenarios of "Typed inventory lists are scoped by default" and the changed "Agents by type with a query", with the exact requests of design.md (dry-run handler and fake server)
- [x] 10b.4 First connect of the Notification 2.0 client: one helper for the refused-upgrade error, used by `reconnect` and `ConnectContext`; `SubscribeStream` sets `Retryable` from the cause; the "Failed to establish connection" record keeps the dial error (design.md D3)
- [x] 10b.5 `wsdial.UpgradeFailure` reads the message of an HTML error page (title, else first h2, prefix removed, entities decoded, 300 bytes); realtime `ConnectError.Error()` names the status and the message once, also inside the reconnect error (design.md D3, D4)
- [x] 10b.6 Offline tests for every scenario of the modified "A rejected reconnect names the platform reason": the HTML page from the fake of 10a, the microservice create-again record, `Retryable` for 403 and 503, the realtime first connect, the log record; unit tests of `UpgradeFailure` with the probe's two pages, a JSON body, a plain body and a long title
- [x] 10b.7 `Attempts` of a get-or-create is the `Attempts` of its last request, for `ext:` too; README sentence and `Result.Attempts` godoc (design.md D5). Offline tests: the three scenarios of "A composite call reports the attempts of its last request" (the 503 comes from a test transport, `api.ClientOptions.Transport`), plus a check that the family and repository get-or-create keep the attempts of their create and read
- [x] 10b.8 CHANGELOG migration rows (empty-options lists, the agents parameter, the first-connect error text of Notification 2.0, `Retryable` of a failed `SubscribeStream` connect, the text of `realtime.ConnectError`, `Attempts` of a get-or-create); `TestCompiledFunctionBudget` does not rise, the PR body gives the numbers

## 10b (CLI). Keep v2.59.0 (CLI PR 10b, size S-M)

- [x] 10b.9 (Q1) Pin go-c8y to the 10b head. `c8y agents list` calls `client.Devices.ListAll` with the same query and options, so it keeps `q` (design.md D8); a Go test compares the dry-run request of `c8y agents list`, `--name x` and `--includeAll` with the strings of tests/manual/agents/list/agents_list.yaml and tests/offline/common/request_parity.yaml:37. Device groups, smart groups and device profiles: run request_parity.yaml and the manual list tests unchanged
- [x] 10b.10 Notification 2.0 first connect: in the `ConnectContext` error path of pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go, a `*notification2.UpgradeError` gives the text of its `Err`, so the output stays `commandError: websocket: bad handshake` with exit code 100 (v2.59.0 printed the dial error). Offline test with a stub that answers the first upgrade with 401 and the probe's HTML page; tests/offline/realtime/handshake_errors.yaml and tests/offline/notification2/*.yaml pass unchanged. Realtime: pkg/cmdutil/wslog.go builds the `err` text of the record "Failed to get advice from server" from the `URL` and `Err` of a `*realtime.ConnectError`, as v3 prints it today, with an offline test of a reconnect upgrade answered with 503 (design.md D8)
- [x] 10b.11 docs/proposals/BREAKING_CHANGE_CANDIDATES.md: rewrite line 367 (agents query parameter; `c8y agents list` keeps `q`; agent name lookups send `query`, as v2.59.0); the entries of lines 340 and 351 say that the reconnect text has the platform message from an HTML answer. The PR body says that no v2.59.0 request, output, log text or exit code changes

## 10c. Small API items (SDK PR 10c, size S)

- [x] 10c.1 (Q4) `Agents.GetOrCreate` with `ext:` delegates to `ManagedObjects.GetOrCreate` with both fragments; godoc (the found object is returned as it is; `ext:` is for `GetOrCreate` only) (design.md D6)
- [x] 10c.2 (Q4) `notification2.CreateOptions.Source string`, resolved and sent as `{"id": ...}`; package doc example; godoc of the field lists the reference forms (design.md D7)
- [x] 10c.3 (Q4) Offline tests: "Agent by external id", "External id on the other family services", "Source by name", "Source by id in a dry run"
- [x] 10c.4 (Q4) CHANGELOG migration row for `Source` (the examples use the `tenant` context or `Body`, so none changes); `TestCompiledFunctionBudget` does not rise
- [x] 10c.5 go-c8y-cli check (CLI PR 10c, pin only; go-c8y-cli PR #919): pin go-c8y to the 10c head, build and run the offline suites; the CLI passes `Body` to `Notification2.Create` (pkg/cmd/notification2/subscriptions/create_create.go:148) and does not call `Agents.GetOrCreate`, so nothing else changes

## Close

- [x] 10c.6 10b (PR #328), 10c (PR #326) and their CLI PRs (go-c8y-cli #921, #919) merged; this change is archived by the 10z PR with the other two
