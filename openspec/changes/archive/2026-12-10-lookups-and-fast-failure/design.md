## Context

- Checked on go-c8y origin/v2 at 5fee4e23, go-c8y-cli origin/v3 at 5b6ecb86e and go-c8y-cli tag v2.59.0.
- Live probe (go-c8y PR #312, closed unmerged; run 48430149920): two devices with the same name, created 1.5 s apart. `ManagedObjects.ResolveID("name:<n>")` (three calls) and `Devices.Get("name:<n>")` return the first one with `err == nil`. A query `$filter=name eq '<n>'` (with or without `$filter=`) returns both, oldest first; `$orderby=creationTime desc` reverses them; `$orderby=name` keeps the creation order for equal names. So the first match is the oldest object, and a page of two is enough to see a second match.
- Round 8 documented the first match on every `ByName` (service-shape "Ambiguous references have a typed error"); the maintainer moved the strict mode into round 9 (2026-12-10).
- Round 7 decided: `RetryOptions.Count` 0 is the default (3), `RetryNone` (-1) sends once; GET, HEAD, OPTIONS, PUT and DELETE are retried on network errors. Round 8 kept the cause in a deadline error. This change keeps all of them and narrows only the default.

## Goals / Non-Goals

**Goals:**
- A `name:` or `query:` reference that matches two objects fails by default, with the ids of the matches, in one request.
- A caller who wants the first match (go-c8y-cli) keeps today's request and result.
- A program pointed at a host where nothing listens fails in milliseconds with the default options.
- go-c8y-cli keeps its v2.59.0 requests, results and exit codes.

**Non-Goals:**
- Counting every match (`withTotalElements`): two items tell "more than one".
- Strict lookups for the services that choose a first match on purpose and document it (user roles, remote access configurations and trusted certificates: userroles/api.go:107, remoteaccess/configurations/api.go:110, trustedcertificates/api.go:158). They keep their rule; the doc of `NameLookup` lists the services it covers.
- A new retry option for dial errors, or a change to the retry of a dial timeout or a reset connection.

## Decisions

### D1 Lookup mode (Q2)

- `type NameLookup int` in package api, with `NameLookupStrict NameLookup = iota` (the zero value) and `NameLookupFirstMatch`. `ClientOptions.NameLookup` sets the mode of the client. `api.WithNameLookup(ctx, mode)` sets it for one call and wins over the client.
- The client mode reaches the services through `httpcore.Service` (a new field, set by the client like `MTLSPort`); the context value is read through internal/contexthelpers. A resolver reads `contexthelpers.NameLookup(ctx, svc.NameLookup)`.
- The mode applies to the `name:` and `query:` references of: managed objects and every service that resolves a device through `managedobjects.DeviceResolver` (devices, and the device references of alarms, events, measurements, operations and the other services that hold a `deviceResolver`), the scoped family (`lookup.Scoped`: agents, device groups, smart groups, device profiles), the repository items (software items and versions, firmware items, versions and patches, configuration), and the lookup of `managedobjects.GetOrCreate`, of the family `GetOrCreate` and of `repoitem.FindByRef`. `ext:` references are unique on the platform and are not affected.
- Alternative not taken (Q2 was answered (a) on 2026-12-10): with (b), the zero value is `NameLookupFirstMatch` (`NameLookupFirstMatch NameLookup = iota`), strict is opt-in, and the CLI needs no change. With (c), D1 is replaced by `ByNameStrict` reference helpers and a `name!:` scheme, and no client option.

### D2 Strict resolution

- Strict mode sends the request of today with `pageSize=2` instead of `pageSize=1` (same filter, same order). One item: that item. None: the not found error of today (`core.NameNotFoundError`, or the 404 of `query:`). Two: `core.NewAmbiguousError(resource, reference, ids, "")` with the two ids, wrapped in the `core.LookupError` of the resolver, so `api.IsAmbiguous`, `errors.Is(err, core.ErrAmbiguous)` and `api.IsLookupError` are true.
- The `Matches` of the error hold the ids of the first page (two). The error text says "matches more than one" (core/ambiguous.go) and does not claim a count.
- `GetOrCreate` with an ambiguous lookup returns that error, creates nothing and leaves `Meta["found"]` unset (the round 8 rule: only a not found lookup creates).
- First-match mode sends `pageSize=1` and returns the first item, as today.
- A dry run reads references for real (round 8, result-semantics "Dry run is pure"), so a dry run also fails on an ambiguous reference.

### D3 A refused connection is not retried by default (Q4)

- With `RetryOptions.Count == 0` (the default), `isRetryableNetworkError` (api/client_retry.go:110-129) returns false for a dial error that is a refused connection (`errors.Is(err, syscall.ECONNREFUSED)`, and `WSAECONNREFUSED` on Windows) or a host name that does not resolve (`*net.DNSError` with `IsNotFound`). The call fails at once with the dial error of today.
- With an explicit `Count` above 0 the rule of today applies: these errors are retried with the wait schedule. This keeps the retries of go-c8y-cli `--retries N`, which v2.59.0 had through go-retryablehttp.
- Other network errors (a dial timeout, a reset or closed connection, a TLS handshake timeout) keep the default retries: they can be a short outage of a running server.
- `Result.Retryable` of such a failure stays true (nothing was sent, so a resend is safe; round 7 "Retryable = safe resend").
- The doc of `RetryOptions.Count` and the README retry table say: the default does not retry a refused connection or an unknown host; set a count to retry them, for example while a local platform starts.
- Alternative not taken (Q4 was answered (a) on 2026-12-10): with (b), D3 drops the explicit-count exception (the CLI with `--retries` then fails at once, a new BREAKING_CHANGE_CANDIDATES.md entry); with (c), a refused dial is retried with a fixed 250 ms wait, at most 3 times, whatever the count; with (d), only the docs change.

### Implementation note (9d)

- `api.NameLookup` is an alias of `types.NameLookup` (package `api/types`), so `internal/contexthelpers` can hold the context value without importing `api`. The shared page size and the second-match check are in the small package `internal/namelookup`, because `internal/lookup` imports `inventory/managedobjects` and a cycle would result. `lookup.Scoped` has a new field `NameLookup` (the client default) and its `First` takes the page size.
- A `GetOrCreate` of a family (devices, agents, repository items) resolves its `name:` reference through the same resolvers, so it needs no code of its own; `managedobjects.GetOrCreate` has its own lookup and uses the same helper.
- With mock responses (`api.WithMockResponses`) a lookup takes the first match and asks for one item. The canned collection lists the same two objects for any name, so in strict mode every `name:` lookup of a mock test would fail. Found in review.
- The error text is `ambiguous <resource> "<reference>": matches more than one (<ids>)` (`namelookup.AmbiguousFormat`), as D2 says. The default text of `core.NewAmbiguousError` would claim "2 matches" when more objects may match.

### Implementation note (9e)

- `shouldRetry` takes a new flag, `retryDial`, which the client sets from `RetryOptions.Count > 0`. `isDialRefused` (api/client_retry.go) tests `syscall.ECONNREFUSED`, `syscall.Errno(10061)` (`WSAECONNREFUSED`, because the Go constant differs on Windows) and a `*net.DNSError` with `IsNotFound`. A DNS timeout or a temporary DNS error is not "not found" and keeps the default retries.
- A negative count (`RetryNone`) sends once anyway, so only the default count is changed.
- `Result.Retryable` of a refused call is true without extra code: the existing network error rule already says so.
- The test of an unknown host against `does-not-exist.invalid` asks the DNS server of the machine, so its time is not checked. A second test uses a dialer that reports the unknown host at once and checks one dial in less than 500 ms. The spec scenario of a refused connection names `WSAECONNREFUSED` too, because `errors.Is(err, syscall.ECONNREFUSED)` is false on Windows. Found in review.

## Risks / Trade-offs

- [A strict lookup breaks code that relied on the first match] -> the error names the reference and both ids, `NameLookupFirstMatch` restores today's result per client or per call, and the CHANGELOG has a migration row.
- [Strict mode reads two items] -> the same one request; the page is two items instead of one.
- [Count 0 and Count 3 differ for a refused connection] -> the zero value is "the SDK default", which round 7 defined as a policy, not only a number; the godoc says so in one sentence.
- [A program that starts before its local platform] -> it sets a count, or retries itself; the error is immediate and names the address.

## Compile cost

No generic code is added. `lookup.Scoped[jsonmodels.ManagedObject]` has one instantiation. `api.NameLookup` is a small enum; `WithNameLookup` is one more function in package api, which is outside the functions that a package which uses `api.Client` compiles unless it calls it. `TestCompiledFunctionBudget` stays at or under 2,093 functions and under 330,000 bytes (arm64).

## Test strategy

Offline, against the fake server: two devices with the same name: `ManagedObjects.ResolveID`, `Devices.Get`, `Alarms.List` with a `name:` source and `Devices.GetOrCreate` fail with `api.IsAmbiguous` and both ids, and the request has `pageSize=2`; the same with `ClientOptions.NameLookup = NameLookupFirstMatch` and with `WithNameLookup` returns the older device with `pageSize=1`; one device: one request, the device; a device group, an agent, a software item and a firmware version with duplicate names; a dry run. Retries: a GET to `127.0.0.1:1` with default options fails in under 500 ms with one attempt and `errors.Is(err, syscall.ECONNREFUSED)`; with `Count: 2` it makes three attempts (short waits); a host `does-not-exist.invalid` fails at once; a server that resets the first connection is still retried with default options.
