## Context

- Checked on go-c8y origin/v2 at 105cd531, go-c8y-cli origin/v3 at b9481849 and go-c8y-cli tag v2.59.0 (go-c8y v0.38.0).
- Offline probe (a throwaway test against the fake server with a logging transport, not committed). Requests with empty options:
  - `DeviceGroups.List`: `GET /inventory/managedObjects?withChildren=false`; `ListAll`: `pageSize=2000&query=$filter=(_id gt '0') $orderby=_id asc&withChildren=false`.
  - `Agents.List`: no parameters; `ListAll`: `pageSize=2000&q=$filter=(_id gt '0') $orderby=_id asc`.
  - `SmartGroups` and `DeviceProfiles`: `List` no parameters; `ListAll` `pageSize=2000&query=$filter=(_id gt '0') $orderby=_id asc`.
  - `ScopeToGroups("")` is `$filter=has(c8y_IsDeviceGroup)`, `ScopeToAgents("")` `$filter=has(com_cumulocity_model_Agent)`, `ScopeToSmartGroups("")` `$filter=type eq 'c8y_DynamicGroup'`, `ScopeToDeviceProfiles("")` `$filter=type eq 'c8y_Profile'`: the exact queries the live probe counted.
  - `DeviceGroups.ListAll` with `Query: ScopeToGroups("")`: `pageSize=2000&query=$filter=(_id gt '0' and (has(c8y_IsDeviceGroup))) $orderby=_id asc&withChildren=false`.
  - `Devices.ListAll` and `Agents.ListAll` with `Query: "$filter=(has(com_cumulocity_model_Agent)) $orderby=name"`: both `GET /inventory/managedObjects?pageSize=2000&q=$filter=(has(com_cumulocity_model_Agent)) $orderby=name`.
  - `ManagedObjects.GetOrCreate` and `Devices.GetOrCreate` with `ext:`: `Attempts` 0, created and found; `DeviceGroups.GetOrCreate` with `name:` and a create: `Attempts` 1; a dry-run create: `Attempts` 0, `Status` Skipped, `ID()` `dry-run`.
  - `Agents.GetOrCreate(ctx, "ext:c8y_Serial:abc", ...)`: `unknown agent resolver scheme: "ext"`, no request.
- Live probe (go-c8y PR #324, run 48578162585): the counts and refused-upgrade pages quoted in proposal.md. Subgroups: the platform does not add `c8y_IsDeviceGroup` to an object of type `c8y_DeviceSubgroup`; the UI sets both, so a subgroup made by the UI or by `DeviceGroups.Create` has the fragment, and one made by hand with the type only does not.

## Goals / Non-Goals

**Goals:**
- `client.DeviceGroups.ListAll(ctx, devicegroups.ListOptions{})` lists device groups; the same for agents, smart groups and device profiles.
- Agent lists and lookups find every agent.
- A refused connect says why, on the first connect and on a reconnect, with the platform's message from a JSON or an HTML answer.
- `Attempts` is never 0 for a call that sent a request.
- go-c8y-cli keeps the v2.59.0 requests, output, log text and exit codes.

**Non-Goals:**
- Scoping a caller's own `Query`. A non-empty query is the caller's; the `ScopeTo*` helpers add the scope (the CLI builds its own).
- `ext:` for `Agents.Get`, `Update` and `Delete`, or for the group services. The scoped resolver would return an object of any kind for an external id; `GetOrCreate` is the device-agent case (C16) and delegates like devices do.
- Typed bodies and get-or-create for users and groups (C9) and typed series reads (C10): after v2.0.0 by decision.

## Decisions

### D1 Default scope of the typed inventory lists (Q1)

- In `List` and `ListAll` of `devicegroups`, `agents`, `smartgroups` and `deviceprofiles`: when `opt.Query` is empty, it becomes `ScopeToGroups("")`, `ScopeToAgents("")`, `ScopeToSmartGroups("")` or `ScopeToDeviceProfiles("")`. Then `Type` and `FragmentType` are folded into it (`inventoryfold.FoldTypeAndFragmentType`, as with any query). `ListAll` applies the default before `managedobjects.ListAllByCursor`, so the `_id` keyset wraps the scope.
- A non-empty `Query` is sent as it is. The godoc of each `ListOptions.Query` says so and names the `ScopeTo*` helper; the package docs say "an empty query lists only <kind>" instead of "scopes reads".
- The scope is the one the name lookups already use (`NameQuery` and `ScopeQuery` of each service), so a list and a lookup agree.
- Device groups: the fragment `c8y_IsDeviceGroup` (probe: 14 groups; `type=c8y_DeviceGroup` found 10 and `type=c8y_DeviceSubgroup` 5, so a type scope would miss subgroups). A subgroup without the fragment is not listed; the package doc says how to find it (`Type: devicegroups.TypeDeviceSubGroup` with a query of the caller's).
- Effect on a caller that set only `Type` or `FragmentType`: before, the plain parameter was sent and the whole inventory was filtered by it; now the filter is folded into the scope. `ListAll` then uses the `_id` keyset instead of offset paging (a query, no plain filter, `ResolveListStrategy`, managedobjects/pagination.go:50-70).
- Implementation note (10b review): `ListAll` resolves the strategy from the options before `List` folds `Type` and `FragmentType`, as every inventory `ListAll` does (devices and managed objects too), so `Auto` with only `Type` or `FragmentType` set pages by offset with the folded query (same items), and the strategy `id` is refused for it. The `_id` keyset applies to an empty `ListOptions`. Folding in `ListAll` would differ from the other inventory services; it is not done.
- Alternative (b): D1 without D2. Alternative (c): no code change; the doc text of D1 says "an empty query lists every managed object".

### D2 Agents use `query` (Q1)

- `agents.ListOptions.Query` gets the tag `url:"query,omitempty"`. Lists and the name lookup send `query`. The live probe shows `query` returns every object with the fragment and `q` only those with `c8y_IsDevice` as well.
- The godoc of `agents.ListOptions` drops "like go-c8y-cli does" and says that `Devices.List` sends a device query (`q`) when only agents that are devices are wanted.
- The test `TestList_SendsQueryAsQ` (agents/list_query_test.go) is replaced by one that checks `query`, and the spec scenario "Agents by type with a query" says `query`.

### D3 Refused connects name the reason (C11)

- One helper in pkg/c8y/notification2 builds the error of a refused upgrade: `fmt.Errorf("%w: the websocket upgrade was answered with status %s: %w", ErrSubscriptionRejected, reason, ue)`, where `reason` is the status and, when there is one, ` (<message>)` (the text of `reconnect` today, notification2.go:563-570). `reconnect` and `ConnectContext` both use it. In `ConnectContext` it applies when the `*UpgradeError` has a rejecting status (`rejectedStatus`: 4xx except 408 and 429); any other error is returned as it is.
- `createWebsocket` keeps logging "Failed to establish connection" with the dial error before the wrap, so the log record does not change (go-c8y-cli maps it, pkg/cmdutil/wslog.go:146).
- `api/notification2.SubscribeStream` returns `op.Failed(err, retryable)` for a failed connect: false for an error that wraps `ErrSubscriptionRejected` or a context error, true for a 5xx, 408, 429 or an error without an HTTP answer (a resend is safe: nothing was created). The microservice helper's create-again path needs no change: its record and the error of `OnStateChange` now carry the text.
- Realtime: `ConnectError.Error()` appends `: the websocket upgrade was answered with status <code>` and ` (<message>)` when `StatusCode` is not 0. The reconnect path (realtime_client.go:1071-1088) wraps the `*ConnectError` without repeating the status, so the text names it once. `ConnectError.Err` is unchanged, which the CLI uses for its v2.59.0 text. The record "Failed to get advice from server" (Info, realtime_client.go:1057) logs a failed reconnect dial with the `*ConnectError` as `err`, so its text names the status and the message too (D8 keeps the CLI text).

### D4 The message of an HTML error page (C11)

- `wsdial.UpgradeFailure` reads the JSON `message` first, as today. Else, when the body is HTML (the Content-Type is `text/html`, or the body starts with `<`), the message is the text of `<title>`, or of the first `<h2>` when there is no title, with HTML entities decoded, spaces collapsed, and a leading `Error <status> ` or `HTTP ERROR <status> ` removed. Else the first bytes of the body, as today. The message is cut at 300 bytes (the probe's 401 message is 272 bytes; 200 would cut its end).
- No HTML parser dependency: a small scan for the two tags of the Jetty page is enough (the probe's page and the fake's page of fake-series-and-hooks D3). `html.UnescapeString` of the standard library decodes the entities.
- The platform puts the last characters of the token into the message ("token ending validtoken"). That is its text and the SDK passes it on; the full token is never logged.

### D5 Attempts of a composite call (C13)

- A get-or-create result carries the `Attempts` of the last request it sent: the create, or the read of the found object (also for `ext:`, where the found object is read after the identity GET). A dry-run create sends no create, so `Attempts` stays 0, as for any dry run (op.Result field doc, op/result.go:76).
- `executeGetOrCreateByExternalID` keeps the attempts of the read and of the create in its state and sets them on the final result with `op.WithAttempts`. The family and repository get-or-create paths return the create or the read result already, so they keep its attempts (check in the test).
- The README sentence and the godoc of `Result.Attempts` say what a composite call reports.

### D6 Agents.GetOrCreate with ext: (C16, Q4)

- When the reference starts with `ext:`, `Agents.GetOrCreate` appends `model.Frag(FragmentIsDevice, {})` and `model.Frag(FragmentIsAgent, {})` to `opt.Fragments` and calls `ManagedObjects.GetOrCreate`, as `Devices.GetOrCreate` does (devices/api.go:254-257). The found object is returned as it is, also when it is not an agent (as for devices); the godoc says so. Other references keep the scoped lookup.

### D7 The subscription source is a reference (C17, Q4)

- `notification2.CreateOptions.Source string` (`json:"-"`). When it is set, the body gets `"source": {"id": "<id>"}`, where the id is the reference resolved with the device resolver that already resolves `source.id` in `Body` (api/notification2/api.go:275-290). `name:`, `ext:` and `query:` work as in `events.CreateOptions.Source`.
- The package doc example uses `Source: "12345"`. CHANGELOG migration row: `Source: map[string]any{"id": "12345"}` becomes `Source: "12345"`.

### D8 go-c8y-cli keeps v2.59.0

- Device groups, smart groups, device profiles: no change; the CLI's queries are never empty. The CLI PR runs tests/offline/common/request_parity.yaml and the manual list tests against the pin.
- Agents (Q1 (a)): pkg/cmd/agents/list_list.go calls `client.Devices.ListAll(ctx, devices.ListOptions{Query: ..., GetOptions: ..., PaginationOptions: ...})` with the same values; the request stays `q=...` (probe). A Go test in the CLI compares the request of `c8y agents list --dry` and of `--name x --dry` before and after. The agent name lookup sends `query` now, as v2.59.0 did; BREAKING_CHANGE_CANDIDATES.md line 367 becomes "`agents.ListOptions.Query` is sent as `query` (go-c8y round 10); `c8y agents list` keeps `q` through `Devices.ListAll`, and the agent name lookup sends `query` as `v2.59.0` did".
- Notification 2.0 first connect: subscribe.manual.go (the `ConnectContext` error path) uses the text of `ue.Err` when `errors.As(err, &ue)` finds a `*notification2.UpgradeError`, so a refused first connect prints `commandError: websocket: bad handshake` with exit code 100 as today. New offline test: a stub that answers the first upgrade with 401 and the probe's HTML page; the output is unchanged.
- Realtime log: when the `err` of "Failed to get advice from server" is a `*realtime.ConnectError`, pkg/cmdutil/wslog.go prints `realtime: failed to connect to <URL>: <Err>` from its fields (the text of `ConnectError.Error()` today), so the `--verbose` text stays `Failed to get advice from server. realtime: failed to connect to <url>: websocket: bad handshake` as on v3 today (v2.59.0 had no record for a failed reconnect dial). New offline test: a stub that drops the realtime websocket and answers the next upgrade with 503, then accepts it; the record has no `status 503`.

## Risks / Trade-offs

- A caller of `DeviceGroups.List` with empty options gets fewer items. That is the fix; the CHANGELOG has a migration row ("pass `Query: <your own query>` to list other objects").
- Implementation note (round 10 fix-up F2): `ResolveListStrategy` counted a device query (`q`) and the folded `Type`, `FragmentType` and `Owner` as plain filters, so `Devices.ListAll` with a query failed for the strategy `id` (`pagination strategy "id" cannot be combined with plain filter parameters`; go-c8y-cli v3 `c8y devices list --name x --includeAll`, exit 101) and the `ListAll` of the other lists with a `Type` fell back to offset. The `_id` keyset already wraps the query (`model.WithIDCursor`), and every list folds `Type`, `FragmentType` and `Owner` into a non-empty query, so with a non-empty query those parameters and a `q` equal to the query no longer count (`hasPlainFilters(query, opts)`). `Text`, `OnlyRoots`, the child references, `IDs`, a device query which differs from the query and a device query sent next to a `query` parameter (the keyset wraps only `query`; review fix) still count. Without a query nothing changes. Single-page lists are untouched (no keyset, no paging change). Effects: `Devices.ListAll` with a query pages by `_id` as `v2.59.0` (first request `_id gt '0'`, `$orderby=_id asc`); `Agents.ListAll`, `DeviceGroups.ListAll`, `SmartGroups.ListAll` and `DeviceProfiles.ListAll` with a `Type` or `FragmentType` use the keyset (they have the scope as query), which this design (D1) already stated; the first implementation note above is superseded for them. `c8y agents list --includeAll` pages by `_id` again, as `v2.59.0`.
- A caller who relied on `q` for agents gets agents without `c8y_IsDevice` too. CHANGELOG row; `Devices.List` with `ScopeToAgents` keeps the old set.
- A caller who compared the first-connect error text with `websocket: bad handshake` sees a longer text. `errors.Is(err, websocket.ErrBadHandshake)` and `errors.As(err, &ue)` still work.

## Migration Plan

- 10b after 10a (its HTML test uses the fake's page). 10c is independent of 10b. Each SDK PR has a CLI PR pinned to its head (10b CLI with changes, 10c CLI check and pin), merged after the SDK PR.

## Decisions (answered 2026-12-16)

- Q1 (proposal.md): default scope and the agents parameter.
- Q4 (proposal.md): which small API items.

Answer (2026-12-16): (a) Recommended. An empty `Query` becomes the service's scope and agents use `query`; the CLI keeps `q` for `c8y agents list` through `Devices.ListAll`.

Answer (2026-12-16): (a) Recommended. `Agents.GetOrCreate` takes `ext:`, `notification2.CreateOptions.Source` becomes a string, and `notification2.DescriptionSource` follows after L1 confirms the header format.

## Implementation note (round 10 fix F1: series dates)

`measurements.ListSeriesOptions.DateFrom` and `DateTo` had the tag `url:"...,omitzero"` without `omitempty`. go-querystring only skips a `time.Time` when both are set, so an unset date went out as `0001-01-01T00:00:00Z` and a `ListSeries` call without dates got an empty answer (found offline by 10a). The tags are `omitempty,omitzero` now, as in the other options structs. A scan of every `url:` tag under `pkg/c8y/api` found no other field of this kind (the always-sent `Revert`, `devices.ListOptions.Query` and `dtm` `Parents` are intentional and handled in code). The OAS marks both dates as required for the series request, so the godoc tells callers to set both. go-c8y-cli sets both with defaults (`-7d`, `0s`), so the request is unchanged and the CLI needs the pin only. Test: `TestNamesTypes_TypedFiltersSendTheSameQuery` case "series without dates".
