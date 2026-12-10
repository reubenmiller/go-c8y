## Why

Two items of the round 8 re-run (task 8z, 2026-12-09) are silent or slow results that a careful user still has to code around. tenant-as-code keeps its own uniqueness check, because a `name:` reference of the inventory takes the first match. fleet-health waits about 17 s before it sees "connection refused" when the host is down. Both were deferred in round 8; the maintainer moved them into round 9 (goal items 2 and 4, 2026-12-10). docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover them; the usability test and a live probe are their source.

Each item was checked on origin/v2 at 5fee4e23, and the name order on a real tenant with the live probe of go-c8y PR #312 (closed unmerged; run https://github.com/reubenmiller/go-c8y/actions/runs/48430149920).

1. **`name:` takes the first match, silently.** The managed object resolver lists one item (`PageSize = 1`, order by name and creation time) and returns it (inventory/managedobjects/api.go:61-84); `query:` does the same (:86-102). The scoped family (agents, device groups, smart groups, device profiles) lists one item (`lookup.Scoped.first`, internal/lookup/scoped.go:71-93, with `PageSize = 1` in devicegroups/api.go:194 and the three others), and so do the repository items (firmware items, versions and patches, software items and versions, configuration: `PageSize: 1` at firmwareitems/api.go:424 and :454, firmwareversions/api.go:321, firmwarepatches/api.go:363, softwareitems/api.go:303 and :337, softwareversions/api.go:337, configuration/api.go:458 and :491) and the lookup of `managedobjects.GetOrCreate` (get_or_create.go:79-104). Live probe: two devices with the same name; `ManagedObjects.ResolveID("name:<n>")` and `Devices.Get("name:<n>")` return the older one with no error, three times out of three; a query by name returns both, oldest first. Users, tenants, binaries and UI plugins already fail with `*core.AmbiguousError` (internal/refresolve/refresolve.go:43-83). The `ByName` godoc says names are not unique and that the first match is taken (managedobjects/device_resolver.go:21-27); that was the round 8 fix.
2. **A refused connection is retried for 14 to 28 s.** The default is 3 retries (`defaultRetryCount`, api/client_retry.go:136-149) with a wait of 2 to 30 s that doubles with jitter (`retryDelay.wait`, :196-221); a GET retries any network error except certificate, redirect, scheme and header errors (`isRetryableNetworkError`, :110-129). fleet-health measured 17 s against `127.0.0.1:1` with the default options, 3 s with a 3 s deadline (with the cause, round 8).

### Corrections to the report and the roadmap

- The roadmap listed "Opt-in strict name lookups" as additive. Strict by default changes what a `name:` reference returns, so it lands before v2.0.0 (Q2).
- Round 7 dropped "Failing fast on connection refused", because a refused connection is temporary during a restart. The maintainer asked for it again in round 9. The design keeps the retries of an explicit count, so a caller who wants to ride out a restart still can (Q4).

## What Changes

- **BREAKING** (behavior, before v2.0.0): a `name:` or `query:` reference of the inventory family, the scoped family, the repository items and the lookup of every `GetOrCreate` fails with `*core.AmbiguousError` (`api.IsAmbiguous`) when it matches more than one object. The lookup asks for two items in the same one request. A `GetOrCreate` with an ambiguous reference creates nothing. (Q2)
- `api.NameLookup` with `NameLookupStrict` (the zero value, default) and `NameLookupFirstMatch`; `ClientOptions.NameLookup` sets it for a client and `api.WithNameLookup(ctx, mode)` for one call. With `NameLookupFirstMatch` the request and the result are the ones of today. Additive.
- **BREAKING** (behavior, before v2.0.0): with the default retry count (`RetryOptions.Count` 0), a connection that is refused or a host name that does not resolve is not retried; the call fails at once with the dial error. An explicit count retries them as today. (Q4)
- Docs: the `ByName` and `ByQuery` godoc of every family, the README reference table, docs/TESTING.md (an ambiguous fake), the README retry table and docs/OBSERVABILITY.md (a refused connection).

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `service-shape`: ambiguous `name:` and `query:` references of the inventory fail by default; the lookup mode.
- `client-lifecycle`: the default retry rule does not retry a refused connection or an unknown host.

## Impact

- go-c8y: api (`NameLookup`, `ClientOptions.NameLookup`, `WithNameLookup`, the retry rule), internal/contexthelpers, internal/httpcore (the client default on the service), inventory/managedobjects (resolvers, GetOrCreate), internal/lookup, the six repository resolvers, docs.
- Compile cost: no generic code. `lookup.Scoped.first` is a method of a generic type with one instantiation (`jsonmodels.ManagedObject`), so its few extra lines are compiled once. `TestCompiledFunctionBudget` (2,093 functions, 317,376 bytes on arm64 at 5fee4e23) must not gain a function; the mode check is inline.
- go-c8y-cli v3 (origin/v3 at 5b6ecb86e):
  - It resolves `name:` references through the SDK resolvers in about 120 command files (for example `client.ManagedObjects.ResolveID(in.ResolveContext(), c8ystream.NameOrID(...), nil)`, pkg/cmd/identity/create_create.go:109). v2.59.0 took the first match: its entity iterator returns `refs[0]` (pkg/c8yfetcher/c8yfetcher.go:240-307, `refs[0]` at :298, at tag v2.59.0) and the `...FirstMatch` getters take `v[0]` (:591-660). The CLI sets `ClientOptions.NameLookup = apiv2.NameLookupFirstMatch` (pkg/cmdutil/clientv2.go), so its requests (`pageSize=1`) and results do not change (9d CLI). Failing on an ambiguous name would be safer for scripts; it goes into docs/proposals/BREAKING_CHANGE_CANDIDATES.md as a new entry (no change now).
  - It never uses the default retry count: `RetryOptionsFromConfig` sets `Count` to `RetryNone` without `--retries` and to N with it (pkg/cmdutil/clientv2.go:134-160). With `--retries N` v2.59.0 retried a refused connection through go-retryablehttp; v3 still does, because an explicit count keeps today's rule. No CLI change; a check only (9e).

## Decisions (answered 2026-12-10)

### Q2. Strict name lookups: default or opt-in?

- (a) Recommended: strict by default (`NameLookupStrict` is the zero value); `ClientOptions.NameLookup = NameLookupFirstMatch` or `api.WithNameLookup` restores the first match; go-c8y-cli sets it, so its requests and results stay as v2.59.0. It matches users, tenants and binaries, which already fail on ambiguity, and v2.0.0 is the last chance to make the safe result the default.
- (b) Opt-in: `NameLookupFirstMatch` is the zero value and strict is asked for. Additive and could ship after v2.0.0, but a new user meets the silent first match first, which is what tenant-as-code hit.
- (c) No mode: new helpers `ByNameStrict` and a `name!:` scheme. The CLI needs nothing, but every family gets new helpers and a second scheme to learn.

Answer (2026-12-10): (a) Recommended.

Tasks marked (Q2) follow answer (a); the options (b) and (c) are the alternatives that were not taken. With (b), task 9d.6 (CLI) is a check only and 9d.7 records no candidate; with (c), 9d.1 and 9d.2 build the helpers and the scheme instead of the mode.

### Q4. How fast does a refused connection fail?

- (a) Recommended: with the default count (`Count` 0), a refused connection or an unknown host is not retried; an explicit count retries them as today. The default fails in milliseconds, a caller who waits for a starting platform sets a count, and the CLI (which always sets a count) keeps the v2.59.0 retries of `--retries N`.
- (b) Never retry them, whatever the count. Simplest rule, but `c8y ... --retries 3` against a host that is down would fail at once, unlike v2.59.0 (a new CLI candidate).
- (c) Retry them with a short fixed wait (250 ms, at most 3 tries, about 1 s) for every count. Rides out a very short restart, but a host that is down still costs a second per call.
- (d) Keep today's retries (the round 7 decision) and document how to turn them off.

Answer (2026-12-10): (a) Recommended.

Tasks marked (Q4) follow answer (a); the options (b) and (c) are the alternatives that were not taken. With (d), tasks 9e.1 and 9e.3 are left out and 9e.2 (docs) is the only SDK task.
