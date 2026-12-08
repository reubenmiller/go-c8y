## Context

- Checked on go-c8y origin/v2 at 6d290d0f and go-c8y-cli origin/v3 at 046836d8b. go-c8y v0.38.0 (the SDK of go-c8y-cli v2.59.0) was read from the module cache for the old reconnect behavior: `Notification2Client.reconnect` loops until it connects, with no exit.
- Every item is additive except the Notification 2.0 terminal state, which turns an endless retry into an error. All of it follows the answer to Q4 (proposal.md; 2026-12-08: (a)).
- This change lands third in round 7, after names-types-and-surface, so it uses the new names (`CountOptions` next to `DeleteManyOptions`, `stream.ActionCreate` in the docs). Two SDK PRs: 7e (Wait, Count, GetOrCreate, device-agent docs; no CLI PR) and 7f (Notification 2.0; one CLI PR).
- Compile cost: the budget test (`TestCompiledFunctionBudget`, 2,150 functions, 330 KB arm64 / 420 KB amd64) counts the methods of generic instantiations compiled in importing packages. Every new method below returns an instantiation the package already has, and every loop lives in a non-generic function.

## Goals / Non-Goals

**Goals:**
- Create an operation and wait for it in two calls, with an error that says how it ended.
- Count events, measurements and operations with one call that sends the request the CLI sends today.
- `GetOrCreate` for every service of the inventory family that has `Create`.
- A Notification 2.0 stream that ends with an error when the platform rejects the subscription, and one stream wiring for the SDK and the CLI.

**Non-Goals:**
- `Upsert` for the inventory family (managedobjects has none to wrap): after v2.0.0.
- Realtime overflow policies, `OnReconnect`, reconnect events: after v2.0.0 (Q4 (b) would pull them in, in a further change).
- A failure counter or a time limit for reconnects: a long platform restart must not end a stream.
- Changing how `--dry` works for websocket commands in the CLI (it connects, as v2.59.0 did).

## Decisions

### D1 Operations.Wait

```go
// WaitOptions are the options of [Service.Wait].
type WaitOptions struct {
    // Status lists the statuses to wait for. Empty means SUCCESSFUL.
    Status []types.OperationStatus
    // Interval is the first wait between two reads (default 1 s); it doubles
    // up to MaxInterval (default 10 s).
    Interval    time.Duration
    MaxInterval time.Duration
}

func (s *Service) Wait(ctx context.Context, id string, opt WaitOptions) op.Result[jsonmodels.Operation]

// WaitError is the error of Wait when the operation reached a terminal status
// that is not in WaitOptions.Status.
type WaitError struct {
    Operation     jsonmodels.Operation
    Status        types.OperationStatus
    FailureReason string
}
func (e *WaitError) Error() string
func (e *WaitError) Is(target error) bool // true for ErrFailed when Status is FAILED

var ErrFailed = errors.New("operations: operation failed")

func (s OperationStatus) IsTerminal() bool // SUCCESSFUL or FAILED
```

- `Wait` reads the operation with `Get` until its status is in `opt.Status`, and returns that last `Get` result (with `Status`, `Request` and `Response` of the last read). When the operation reaches a terminal status that is not wanted, the result has the operation in `Data` and a `*WaitError` in `Err`; with the default `Status`, a FAILED operation gives an error for which `errors.Is(err, operations.ErrFailed)` is true and `errors.As` gives the failure reason.
- A read that fails with a temporary error (`core.IsTemporary`) is retried at the next interval; any other read error ends the wait with that error. The client's own retry (round 7 result-semantics) applies to each `Get` as usual.
- When `ctx` ends, the result has the last operation read in `Data` and `ctx.Err()` in `Err`. There is no timeout option: the caller's context is the deadline, as everywhere in the SDK.
- In dry-run mode (`api.WithDryRun`), `Wait` does one `Get` and returns its result: there is no status to wait for.
- The loop is `pollUntil(ctx, interval, maxInterval time.Duration, read func(context.Context) (done bool, err error)) error` in pkg/c8y/internal/httpcore, non-generic; `Wait` holds the last `op.Result[jsonmodels.Operation]` in the closure.
- Statuses: wanting PENDING or EXECUTING is allowed (wait until the device has picked the operation up). If `opt.Status` holds only non-terminal statuses and the operation is already terminal, the wait ends with a `*WaitError`.

### D2 Count for events, measurements and operations

- `type CountOptions = ListOptions` in each package (an alias, so `CountOptions` satisfies R1 and a caller can pass a `ListOptions` value) and `Count(ctx, opt CountOptions) op.Result[int64]`.
- The request is the list request with `pageSize=1&withTotalPages=true`, `currentPage` left out, whatever `opt.PaginationOptions` holds. For measurements, `revert` is left out (the generated `Revert bool` has no `omitempty`, measurements/zz_generated_options.go:31, and the CLI drops `revert=false` with `c8ystream.DropRevertFalse` for its assert count). So `Count` sends the request of the four `c8y ... assert count` commands.
- The result is `statistics.totalPages` (one page per item at page size 1). A response without it fails with `core.ErrNoTotal` (new sentinel, wrapped with the URL), not 0. The read is the non-generic `httpcore.ExecuteTotal(ctx, req) op.Result[int64]`, which the three services share.
- `alarms.Count` (the platform count endpoint) and `managedobjects.Count(ctx, ListOptions)` are unchanged.

### D3 GetOrCreate for agents, device groups, device profiles and smart groups

- `GetOrCreate(ctx, ref string, opt CreateOptions) op.Result[jsonmodels.ManagedObject]` on each of the four services; `CreateOptions` is already `managedobjects.CreateOptions`.
- The shared code is the non-generic `lookup.Family.GetOrCreate(ctx, ref, opt, defaults)` in pkg/c8y/internal/lookup: it resolves `ref` with the family's scoped resolver (`name:` and `query:` add the marker fragment of the family, lookup/scoped.go:51-70), reads the managed object with `Get` when it is found, and calls `Family.Create(ctx, opt, defaults)` with the same defaults as the service's `Create` when the lookup fails with a not-found error (`core.IsNotFound`). Any other lookup error ends the call.
- The result follows `managedobjects.GetOrCreate`: `Meta["found"]`, `Status` Created when it was created, the `operation` meta `getOrCreate`, deferred execution with `op.ExecuteOrDefer`.
- `ext:` references are not supported by the scoped resolvers (they are not today for `Get`), so they fail before any request with the resolver error, as `Get` does. Two callers that look up the same name at the same time can both create one; the godoc says so, as for `managedobjects.GetOrCreate` by name.
- docs/API_DESIGN.md:585 lists the services with `GetOrCreate` and says that no service of the inventory family has `Upsert` yet.

### D4 A terminal state for the Notification 2.0 client

- `var ErrSubscriptionRejected = errors.New("notification2: subscription rejected")` in pkg/c8y/notification2.
- `dial` keeps the handshake response: a websocket upgrade answered with a 4xx status other than 408 and 429 returns an error that wraps `ErrSubscriptionRejected` and names the status.
- The token renewal of `api/notification2.CreateClient` wraps `ErrSubscriptionRejected` (with `%w` on both errors) when the renewal fails with a `core.Error` whose status is a 4xx other than 408 and 429. The low-level client does not import `core`; it only checks `errors.Is(err, ErrSubscriptionRejected)`.
- `reconnect` stops at such an error: it stores the error, closes the client (goroutines stop, as for `Close`) and returns. `ConnectContext` returns the same error for the first connect, so `SubscribeStream` fails with it.
- New methods: `Client.Err() error` (the rejection error, nil while running and after a `Close` by the caller) and `Client.Done() <-chan struct{}` (closed when the client stops for either reason). `c.done` exists; `Done` returns it.
- Everything else keeps retrying with the back-off of today: network errors, a 5xx, a timeout, a certificate error (`core.IsTemporary` is not used, because it calls a certificate error permanent and that should not end a stream that has run before).

Implementation note (7f): the error of a failed upgrade is an unexported `upgradeError` whose text is the text of the dial error and whose `Is` matches `ErrSubscriptionRejected` for a rejecting status. The first connect therefore returns the error it always returned (`websocket: bad handshake`; the CLI offline test `handshake_errors.yaml` pins the v2.59.0 text), and `errors.Is(err, ErrSubscriptionRejected)` is true for it. Only `reconnect` builds the error that names the status and that `Client.Err()` returns. A small `Client.Logger()` lets `StreamClient` log a failed unsubscribe with the logger of the client, as `SubscribeStream` did, and a client that already stopped logs neither the failed unsubscribe nor a second close of the websocket.

### D5 StreamClient

```go
// StreamClient returns the stream of the messages of client, which the caller
// has created (CreateClient) and connected. Close the stream to unsubscribe and
// close the client. When the client stops (ErrSubscriptionRejected), Items
// yields its error once.
func StreamClient(ctx context.Context, client *notification2.Client, opt stream.Options) *MessageStream
```

- A package function of `api/notification2`, not a service method: it takes a client, not a string identity, so the R5 shape does not fit, and it sends no request.
- It holds the forwarder of `SubscribeStream` today (api.go:560-580), which also stops, and closes the message channel, when `client.Done()` is closed. `notification2.NewStream` already takes the client (stream.go:86); it sets `Cause: client.Err` in its `stream.Config`, so no signature changes and every stream built on a client reports why it ended.
- `SubscribeStream` becomes `CreateClient`, `ConnectContext` (with `DryRunStream` as today) and `StreamClient`. The SDK does not connect in dry-run mode (go-c8y#230); `StreamClient` has no dry-run logic, so a caller that connects under a dry-run context (the CLI) gets a live stream, as today.
- Compile cost: `MessageStream` exists; no new instantiation.

### D6 Device agent docs

The operations package doc gets a "Device agent" section, and examples/device-agent follows it: subscribe to the operations of the device first, then list the PENDING operations (so none is missed between the two), handle each id once, set EXECUTING, then SUCCESSFUL or FAILED with a failure reason, and report the final status with a context that is not the cancelled one (`context.WithoutCancel` with a timeout). The caller side (create, then `Wait`) is the package Example, run by its hidden test against the fake server (public-surface rule).

### D7 The CLI

- 7f: pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go keeps `CreateClient`, `SetConnector`, `ConnectContext` and their error mapping (lines 228-265), and replaces the forwarder and `NewStream` call (lines 267-304) with `return notification2.StreamClient(ctx, nc, stream.Options{}), nil`. In the `Items` loop, an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true becomes `cmderrors.CommandError{ErrorType: ErrTypeCommand, Message: err.Error(), ExitCode: cmderrors.ExitError}` (exit 100, the round 5 answer for terminal realtime errors). The log lines (`Retrying in %ds`, `Failed to connect`) stay.
- docs/proposals/BREAKING_CHANGE_CANDIDATES.md (websocket commands) gets the entry: v2.59.0 retried forever after a deleted subscription or a rejected upgrade (until `--duration`); v3 exits 100 with the error. It is listed under the behavior that is not restored, because the round 5 decision gives terminal realtime errors exit 100.
- 7e needs no CLI change. pkg/c8ywait may later use `Wait` and `Count`, only if the dry-run output stays the same.

### Implementation note (7e)

- The poll loop is `httpcore.PollUntil`, exported: `pollUntil` in D1 would not be reachable from package operations. It stays non-generic and internal (pkg/c8y/internal).
- `Count` builds its request with `httpcore.NewCountRequest` (the list query without the dropped parameters) and sends it with `httpcore.ExecuteTotal`. The `List` of events, measurements and operations now resolve their device references in one helper (`resolveSource`, `resolveDevices`) that `Count` shares.
- `Family.GetOrCreate` creates when the lookup or the `Get` of a plain id is not found (as `managedobjects.GetOrCreate` does for an id), so a name, a query and an id behave the same.
- Under deferred execution (`api.WithDeferredExecution`) `Wait` returns the prepared first `Get` with an executor which runs the wait. D1 does not name the mode; without this, each deferred `Get` sent nothing and the wait polled until `ctx` ended (found in review).
- The UpdateMany return type question of the user decisions concerns alarms (7d), not this PR.

## Risks / Trade-offs

- [A 4xx during a platform incident ends a stream that would have recovered] -> only 4xx answers other than 408 and 429 count; a 5xx or a network error keeps retrying. The godoc of `ErrSubscriptionRejected` says how to resubscribe.
- [A caller waits on PENDING only and misses a fast device] -> `Wait` ends with a `*WaitError` that holds the operation, so the caller sees the terminal status.
- [`Count` of a large collection is slow on the platform] -> it is the request the CLI sends today; the godoc says that `withTotalPages` makes the platform count.
- [Two `GetOrCreate` calls create two groups] -> documented; the same as `managedobjects.GetOrCreate` by name.
- [Compile cost] -> no new instantiation; `TestCompiledFunctionBudget` is part of each PR's checks.

## Test strategy

- 7e: `Wait` against the fake server (PENDING -> EXECUTING -> SUCCESSFUL; -> FAILED gives `ErrFailed` and the failure reason; a 503 read is retried; a 404 ends; a cancelled context returns the last operation; dry run sends one GET; `Status: {EXECUTING}` with an operation already SUCCESSFUL); `IsTerminal` table; `Count` dry-run golden tests for the three services (the query is `pageSize=1&withTotalPages=true` plus the filters, no `revert` for measurements) and a response without statistics; `GetOrCreate` for each of the four services (found, created with the defaults of `Create`, a name that only matches another family is created, `ext:` fails before a request); the operations Example and its hidden test.
- 7f: a fake websocket server that drops the connection and then answers the upgrade with 403, or a token renewal that returns 404: `Items` yields `ErrSubscriptionRejected` once, `Client.Err()` returns it, the goroutines return to the baseline; a 503 upgrade keeps retrying; `StreamClient` on a connected client delivers messages and `Close` unsubscribes; `SubscribeStream` dry run unchanged. CLI: offline tests that a rejected reconnect exits 100 with the message, and the existing notification2 suites with no expectation changes.
- All offline. go-c8y-cli live checks of notification2 subscribe are manual (dispatched by the maintainer, not by this change).
