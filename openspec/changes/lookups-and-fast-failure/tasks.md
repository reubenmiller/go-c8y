This change is second in round 9 (openspec/config.yaml), after realtime-readiness; it does not depend on it and may run in parallel. It has two SDK PRs into `v2` (9d, 9e) and one go-c8y-cli PR into `v3` (9d CLI), pinned to the head of 9d. 9e needs only a CLI check. Tasks marked (Q2) or (Q4) follow the answers in proposal.md. The fake server already lists several objects with one name (no fake work comes first).

## 9d. Strict name lookups (SDK PR 9d, size M, Q2)

- [x] 9d.1 (Q2) `api.NameLookup`, `NameLookupStrict`, `NameLookupFirstMatch`, `ClientOptions.NameLookup`, `api.WithNameLookup`; the client default on `httpcore.Service`; the context helper (design.md D1)
- [x] 9d.2 (Q2) Strict resolution (`pageSize=2`, `*core.AmbiguousError` with the ids) in the managed object resolvers (`name:`, `query:`), `lookup.Scoped.first`, the six repository resolvers and the `GetOrCreate` lookups; first-match mode sends today's request (design.md D2)
- [x] 9d.3 Docs: the godoc of `NameLookup`, of every `ByName` and `ByQuery` (the rule and how to get the first match), of every `GetOrCreate`; README reference table; docs/TESTING.md (a fake with two objects of one name); CHANGELOG with a migration row
- [x] 9d.4 Offline tests for each scenario of the service-shape delta, in both modes, with the request query checked
- [x] 9d.5 `TestCompiledFunctionBudget` does not rise; the PR body gives the numbers

## 9d (CLI). First match as v2.59.0 (CLI PR 9d, size S)

- [ ] 9d.6 (Q2) Pin go-c8y to the 9d head; set `NameLookup: apiv2.NameLookupFirstMatch` in the client options of pkg/cmdutil/clientv2.go and in the client that pkg/extsdk builds (pkg/extsdk/client.go:82), so Go extensions resolve names as the CLI does; offline test: two devices named `dup`, `c8y identity list --device dup --dry` sends the same requests as before (`pageSize=1` lookup) and `c8y devices get --id dup` prints the older device with exit code 0
- [ ] 9d.7 (Q2) docs/proposals/BREAKING_CHANGE_CANDIDATES.md: new entry "An ambiguous name" (today: the first match, as v2.59.0; proposed: fail with the ids; ways to ship: 1, then 3). The PR body says so

## 9e. A refused connection fails fast (SDK PR 9e, size S, Q4)

- [ ] 9e.1 (Q4) With `Count` 0, `isRetryableNetworkError` is false for a refused connection (`ECONNREFUSED`, `WSAECONNREFUSED`) and for a host that does not resolve; an explicit count keeps today's rule (design.md D3)
- [ ] 9e.2 Docs: the godoc of `RetryOptions.Count`, the README retry table, docs/OBSERVABILITY.md (what a refused connection prints, how to wait for a starting platform)
- [ ] 9e.3 (Q4) Offline tests for each scenario of the client-lifecycle delta (refused, unknown host, explicit count, reset connection still retried)
- [ ] 9e.4 `TestCompiledFunctionBudget` does not rise

## 9e (CLI). Check only

- [ ] 9e.5 Pin go-c8y to the 9e head in a local CLI worktree; `c8y devices list` against `127.0.0.1:1` with `--retries 2` makes three attempts (as v2.59.0) and without `--retries` one; the exit codes are unchanged. The CLI never uses the default count (`RetryOptionsFromConfig`), so no CLI PR is expected; open a test-only PR if a test needs it. No entry in BREAKING_CHANGE_CANDIDATES.md

## Close

- [ ] 9e.6 All PRs above merged; archive this change
