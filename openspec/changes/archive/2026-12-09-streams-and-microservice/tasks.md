This change is third in round 8 (openspec/config.yaml), after paging-and-composite-correctness. It needs the Notification 2.0 delivery of fake-server-fidelity (PR 8a). It has one SDK PR (8f) into `v2` and a go-c8y-cli check that opens a PR only if something breaks. No task depends on an open question.

## 8f. Notification 2.0 and microservice (SDK PR 8f, size M)

- [x] 8f.1 Re-export `ErrSubscriptionRejected`, `ErrClientClosed` and `Client` in api/notification2 (design.md D1)
- [x] 8f.2 `State`, its constants and `String`; `ConnectionOptions.OnStateChange` called at each transition (design.md D2)
- [x] 8f.3 `NotificationOptions`; `SubscribeNotifications` creates the subscription when asked, logs stream errors, returns on rejection, nil only on cancel (design.md D3)
- [x] 8f.4 `AddHealthCheck` and the 503 body of `HealthHandler` (design.md D4)
- [x] 8f.5 Docs: package docs of api/notification2 and api/realtime with the shared interface example (design.md D5); docs/MICROSERVICE_TENANT_CONTEXT.md with a health check fed by `OnStateChange` and the liveness warning; the godoc of `SubscribeNotifications`
- [x] 8f.6 Offline tests for each scenario of the realtime-streams and microservice-tenant-lifecycle deltas, against the fake of PR 8a; `go test -race` for the client package; goleak for the helper
- [x] 8f.7 `TestCompiledFunctionBudget` does not rise; the PR body gives the numbers

## 8f (CLI). Check only

- [x] 8f.8 Pin go-c8y to the 8f head in a local CLI worktree, build, and run the offline notification2 tests (tests/offline/notification2). The CLI does not import pkg/microservice and keeps the old error name, so no CLI PR is expected; open a test-only PR if one breaks. No entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md

## Close

- [x] 8f.9 PR 8f merged; archive this change
