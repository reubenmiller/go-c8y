Each numbered group is one SDK PR into `v2` and, where needed, one go-c8y-cli PR into `v3` pinned to the SDK PR head (same merge and check routine as client-lifecycle/tasks.md). Every test of this change runs with `go test -race` and the goroutine leak helper. PR 2a can run in parallel with client-lifecycle PR 1a; if 1a is not merged yet, PR 2a adds the leak helper and 1a reuses it.

## 2a. Lifecycle fixes, no shape change (SDK PR 2a, size M)

- [x] 2a.1 Regression tests first, failing on origin/v2: stalled consumer blocks `Close`; closing one of two streams on one pattern ends both; a rejected re-handshake ends `Items` without an error
- [x] 2a.2 Delete the signal handling in `worker()` (realtime_client.go:741-742 and its select case); add the `os/signal` import rule to `TestAPISurfaceRules`
- [x] 2a.3 Hub: `run(done)`, subscription id and per-subscription `done`, guarded sends, unregister by id, per-pattern count so `/meta/unsubscribe` goes out when the last stream on a pattern closes; unexport `Hub`, `NewHub`, `Run` in realtime and notification2
- [x] 2a.4 Realtime client: start the hub and the write handler on first connect; `done` with `closeOnce`; `Close` idempotent and waits for its goroutines; single-flight `reconnect` that selects on `done` and guards `ws.Close`
- [x] 2a.5 Stream: terminal cause from `Client.Err`; context checked first; `Close` with `sync.Once` and race-free fields; the same for notification2's stream
- [x] 2a.6 Multi-pattern `SubscribeStream`: forwarders stop on the stream's context
- [x] 2a.7 Tests for every scenario of specs/realtime-streams (except the shape ones of 2b), all under `-race` with the leak helper
- [x] 2a.8 Docs: README "Realtime" and the `SubscribeStream` godoc say that messages during a reconnect are lost and that `Close` (or the context) ends a stream; CHANGELOG

## 2a (CLI). Pin and check (CLI PR 2a, size S)

- [x] 2a.9 Pin the SDK PR head; run `test-cli-realtime`, `test-go-offline` and the 8 `*subscribe.manual.go` commands against the fake server with no expectation change
- [ ] 2a.10 Apply the user's answer to the open question of design.md D3 (exit code of a terminal realtime error); if it is 100, extend `realtimeConnectError` (pkg/c8ystream/realtime.go:81) with `errors.Is` on the realtime errors, with a test (open at the close of the change: the answer to D3 is still pending, so a terminal realtime error keeps the default exit code of an unknown error)

## 2b. One stream type, options at subscribe (SDK PR 2b, size M)

- [x] 2b.1 Add package `pkg/c8y/stream` (`Stream[T]`, `Options`, `Items`, `Err`, `Close`, `Documents`) with a doc.go; move the implementation of 2a into it
- [x] 2b.2 realtime uses `stream.Stream`; `notification2.Stream[T]` embeds it and keeps `AcknowledgeMessage`; the `*Stream` aliases of the typed services point at the new types
- [x] 2b.3 Remove `Seq`, `Next`, `Value`, `WithOptions` and `StreamOptions` (with `Timeout`); `Items` applies `Actions` and `MaxMessages` like `Documents`
- [x] 2b.4 New signatures: `SubscribeStream(ctx, device, opt SubscribeStreamOptions)` on alarms, events, measurements, inventory/managedobjects and operations; `realtime.Client.SubscribeStream(ctx, patterns []string, opt)`; `api/notification2.SubscribeStream(ctx, opt SubscribeStreamOptions)` with `ClientOptions` and `stream.Options` embedded; dry-run streams follow
- [x] 2b.5 `TestServiceShape`: every `SubscribeStream` has `SubscribeStreamOptions` as its last parameter
- [x] 2b.6 Tests for the "Filter and limit" and "Removed methods" scenarios (the second as a compile check in the API surface test); update examples/realtime-client-simple and examples/issue2-realtime (or their replacements of shape-residue-and-docs PR 4b)
- [x] 2b.7 CHANGELOG migration table; README and docs/API_DESIGN.md show `Items` only

## 2b (CLI). Follow the stream shape (CLI PR 2b, size S)

- [x] 2b.8 pkg/c8ystream/realtime.go: `StreamOptions` returns `stream.Options` plus the duration kept by the runner; delete `Subscribed`'s `WithOptions` call; the `Subscribe` and `SubscribePatterns` helpers pass the options and the pattern slice
- [x] 2b.9 pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go: build `notification2.SubscribeStreamOptions`
- [x] 2b.10 Offline suites with no expectation change

## 2c. Close

- [x] 2c.1 Both PR pairs merged; no `Seq`, `Next`, `Value` or `WithOptions` left on any stream; archive this change
