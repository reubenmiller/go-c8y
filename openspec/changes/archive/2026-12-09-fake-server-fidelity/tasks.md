This change is first in round 8 (openspec/config.yaml). It has one SDK PR (8a) into `v2`, and a go-c8y-cli PR into `v3` only if a CLI offline test relied on a gap it closes. No task depends on an open question.

## 8a. Fake server fidelity (SDK PR 8a, size M)

- [x] 8a.1 Notification 2.0 delivery: publish REST writes of alarms, events, measurements, operations and managed objects to the matching subscriptions, a queue per subscriber, redelivery of unacknowledged messages on connect (design.md D1)
- [x] 8a.2 HS256 tokens with a key per server, a signature check on the upgrade, 409 for a duplicate subscription (design.md D2)
- [x] 8a.3 `withSourceAssets` and `withSourceDevices` on alarm list, alarm count and event list (design.md D3)
- [x] 8a.4 Child references with `id`, `name` and `self` (design.md D4)
- [x] 8a.5 Stored memberships and role assignments of users and groups (design.md D5)
- [x] 8a.6 Validation of measurement collections with the `bulkRequest` error shape (design.md D6)
- [x] 8a.7 Live tests `TestLive_AlarmCountWithSourceAssets` and `TestLive_DuplicateAssignments` (each cleans up what it creates); they run in the PR's test-live job. Adjust D3 (depth) and D5 (duplicate status) to what they show, in this PR
- [x] 8a.8 Offline tests for every scenario of the fake-server-fidelity spec; update the SDK tests that relied on a gap; `go test -race ./internal/pkg/fakeserver/...` and `TEST_MODE=offline go test ./test/c8y_api_test/...`
- [x] 8a.9 Docs: docs/maintainers/FAKESERVER_COVERAGE.md (each behavior above, and what the fake still does not do: typeFilter, fragmentsToCopy, shared subscriptions, series aggregates); the cmd/c8y-fakeserver usage text names the Notification 2.0 delivery

## 8a (CLI). Offline suite against the new fake (CLI PR 8a, only if needed, size S)

- [x] 8a.10 Run the go-c8y-cli offline suite (tests/run-offline.sh) with `C8Y_FAKESERVER` built from the 8a head. If a test relied on a closed gap (every role for every user, a child reference without a name, 201 for a duplicate subscription), change its expectation in a test-only CLI PR pinned to the 8a head. No CLI code changes; no entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md (the CLI requests and output are unchanged)

## Close

- [x] 8a.11 PR 8a merged (and 8a CLI if it was needed); archive this change; fake-server-fidelity becomes a main spec
