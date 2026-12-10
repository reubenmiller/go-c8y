## Why

Round 10 closes the confirmed findings of the round 9 fresh-eyes test (task 9z, 2026-12-10) that are not deferred by decision. This change takes the ones that change behavior or exported API, so they must land before v2.0.0: the unscoped typed inventory lists (C2, medium), the first-connect rejection text of Notification 2.0 (C11), `Attempts` of a get-or-create (C13), and two small API items (C16 `ext:` for agents, and the `any` source of a Notification 2.0 subscription from C17). docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover these items; the 9z report and the live probe of round 10 are their source.

Each item was checked on origin/v2 at 105cd531 with an offline probe against the fake server, and the platform facts come from the live probe of go-c8y PR #324 (closed unmerged; run https://github.com/reubenmiller/go-c8y/actions/runs/48578162585).

1. **C2: the typed inventory lists return the whole inventory.** With empty options, `DeviceGroups.List` sends `GET /inventory/managedObjects?withChildren=false` and `ListAll` sends `query=$filter=(_id gt '0') $orderby=_id asc` (devicegroups/api.go:89-100); `SmartGroups` and `DeviceProfiles` send no filter either, and `Agents` sends none on `List` and `q=$filter=(_id gt '0') $orderby=_id asc` on `ListAll` (agents/api.go:88-100). The package docs say the services scope reads to their kind (devicegroups/api.go:1-5, agents/api.go:1-5, smartgroups/api.go:1-5). Live probe on a tenant with 37,012 managed objects: the first request of each of the four has `totalElements` 37,012; the first 255 items of `DeviceGroups.ListAll` were 2 groups, 31 devices and 222 other objects. The scoped queries return 14 groups (`query=$filter=has(c8y_IsDeviceGroup)`), 2,381 agents (`query=$filter=has(com_cumulocity_model_Agent)`), 6 smart groups (`query=$filter=type eq 'c8y_DynamicGroup'`) and 10 device profiles (`query=$filter=type eq 'c8y_Profile'`). Every other typed inventory service already scopes its query: devices (`q=$filter=(has(c8y_IsDevice))` when empty, devices/api.go:100-104), configuration, firmware, firmware versions and patches, software and software versions (a `type eq` term in every query, repository/*/api.go).
2. **C2: `q` misses agents.** `agents.ListOptions.Query` is sent as `q` (agents/api.go:66-80), and so is the agent name lookup (`lookup.Scoped.First` calls `s.List`, agents/api.go:176-192; probe: `GET ...?pageSize=2&q=$filter=has(com_cumulocity_model_Agent) and (name eq 'x') $orderby=name`). Live probe: `q=$filter=has(com_cumulocity_model_Agent)` returns 2,364 objects where `query=` returns 2,381, because `q` only matches objects with `c8y_IsDevice`; with `q`, the group, smart group and profile scopes return 0. go-c8y-cli v2.59.0 sent `q` for `c8y agents list` (pkg/cmd/agents/list/list.auto.go:156 at tag v2.59.0) and `query` for the agent name lookup (pkg/c8yfetcher/agentFetcher.manual.go:45-49 at v2.59.0).
3. **C11: the first connect of a Notification 2.0 client loses the reason.** `ConnectContext` returns the `*UpgradeError` of `dial` (notification2/notification2.go:314-328, :485-503), whose text is only the dial error (`websocket: bad handshake`, :505-522), while `reconnect` wraps it with the status and the message (:563-574). The microservice helper's create-again path (pkg/microservice/notifications.go:131-180) goes through `SubscribeStream` and `ConnectContext` (api/notification2/api.go:595-614), so its log record and the error of `OnStateChange` say `websocket: bad handshake` (alarm-escalation, 9z). `SubscribeStream` also marks every first-connect error `Retryable` false (api/notification2/api.go:613), a 503 included. The realtime client keeps the status and message in `*ConnectError` fields, but its text has neither (api/realtime/realtime_client.go:371-387).
4. **C11: the platform's message is in an HTML page.** Live probe: a refused upgrade of `/notification2/consumer/` is a Jetty HTML page with the message in `<title>` and `<h2>` (401 "Error 401 Failed to create producer/consumer: ... JWT strings must contain exactly 2 period characters. Found: 0"; 400 "Error 400 Invalid query params: JWT String argument cannot be null or empty."). `wsdial.UpgradeFailure` (pkg/c8y/wsdial/wsdial.go:87-110) takes the JSON `message` or the first 200 bytes of the body, which for this page is markup. So the 9b fix of the reconnect text does not show the platform's message either.
5. **C13: `Attempts` is 0 on a get-or-create by external id.** Offline probe: `ManagedObjects.GetOrCreate` and `Devices.GetOrCreate` with `ext:` return `Attempts` 0 when they create and when they find (the result is built from state, managedobjects/get_or_create.go:370-405). With `name:` a created object has 1 (the result of the POST). The README says `Attempts` counts the first attempt (README.md:98).
6. **C16: `Agents.GetOrCreate` rejects `ext:`.** Offline probe: `getOrCreate "ext:c8y_Serial:abc": unknown agent resolver scheme: "ext"`. `Devices.GetOrCreate` takes `ext:` by delegating to `ManagedObjects.GetOrCreate` with its fragment (devices/api.go:254-257). The spec scenario "External id reference" of "Get or create in the inventory family" pins the failure.
7. **C17: `notification2.CreateOptions.Source` is `any`** (api/notification2/api.go:126); the package doc example passes `map[string]any{"id": "12345"}` (doc.go:17), and the godoc does not say what it takes. Every other create option names a device with a reference string (for example `events.CreateOptions.Source`).

### Corrections to the report

- The 9z report says Agents, device profiles and smart groups "need the same check". The probe shows all four typed services are unscoped, and that agents have a second problem (`q`).
- C11 is not only the first connect: the HTML page means the reconnect text of 9b shows markup on the platform. This change fixes both.

## What Changes

- **BREAKING** (behavior, before v2.0.0): `DeviceGroups`, `Agents`, `SmartGroups` and `DeviceProfiles` `List` and `ListAll` with an empty `Query` send the scope of the service as the query (`ScopeToGroups("")` and the like), with `Type` and `FragmentType` folded into it. A non-empty `Query` is sent as it is, as today. (Q1)
- **BREAKING** (request, before v2.0.0): `agents.ListOptions.Query` is sent as `query`, not `q`, and so is the agent name lookup. (Q1)
- **BREAKING** (error text, before v2.0.0): a first connect of a Notification 2.0 client that the platform refuses with a 4xx status (not 408 or 429) returns the error of a refused reconnect: it wraps `ErrSubscriptionRejected`, names the status and the platform message, and keeps the `*UpgradeError`. `SubscribeStream` marks it `Retryable` false and a 5xx, 408, 429 or network error `Retryable` true. The realtime `*ConnectError` text names the status and the message when the server answered.
- The message of a refused upgrade is read from an HTML error page too (the `<title>`, else the first `<h2>`, without the leading `Error <status>` or `HTTP ERROR <status>`), for the realtime, Notification 2.0 and microservice clients.
- `Attempts` of a get-or-create is the `Attempts` of its last request: the create, or the read of the found object; 0 when the create was a dry run.
- `Agents.GetOrCreate` takes an `ext:` reference, as `Devices.GetOrCreate`: the identity lookup, then a create with `c8y_IsDevice` and `com_cumulocity_model_Agent` that binds the external id. Additive. (Q4)
- **BREAKING** (type, before v2.0.0): `notification2.CreateOptions.Source` is a `string` reference (an id, `name:`, `ext:` or `query:`), resolved to the device id and sent as `"source": {"id": "<id>"}`. (Q4)

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `service-shape`: typed inventory lists are scoped by default; the agents query parameter; `ext:` for `Agents.GetOrCreate`; the Notification 2.0 subscription source is a reference.
- `realtime-streams`: a refused first connect names the platform reason like a refused reconnect; the message of an HTML error page.
- `result-semantics`: `Attempts` of a composite call.

## Impact

- go-c8y: pkg/c8y/api/{devicegroups,agents,smartgroups,deviceprofiles}, pkg/c8y/notification2, pkg/c8y/api/notification2, pkg/c8y/api/realtime (`ConnectError`), pkg/c8y/wsdial, pkg/c8y/api/inventory/managedobjects (get-or-create attempts), docs, CHANGELOG with migration rows. Two SDK PRs: 10b (lists, errors, attempts; size M) and 10c (agents `ext:`, subscription source; size S).
- Compile cost: all changes are in non-generic code (the list option methods, `connect`, `UpgradeFailure`, the get-or-create state) except the `Attempts` copy, which reuses `op.WithAttempts` that the code already instantiates for `jsonmodels.ManagedObject`. `TestCompiledFunctionBudget` (2,101 of 2,150 functions, 318,128 of 330,000 bytes on arm64 at 105cd531) must not rise.
- go-c8y-cli v3 (origin/v3 at b9481849) must keep the v2.59.0 requests, output, log text and exit codes:
  - Device groups, smart groups and device profiles: every CLI call passes a non-empty `Query` that already has the scope (pkg/cmd/devicegroups/list_list.go:140, smartgroups/list_list.go:134, deviceprofiles/list_list.go:126), and the name lookups pass their own query, so the requests stay byte-identical. tests/offline/common/request_parity.yaml:38 and the manual list tests prove it in the CLI PR.
  - Agents: `c8y agents list` must keep `q` (v2.59.0; tests/manual/agents/list/agents_list.yaml:18,30 and tests/offline/common/request_parity.yaml:37). With Q1 (a) the CLI calls `client.Devices.ListAll` with the same query and options, which sends `q`; the offline probe shows the request is byte-identical (`GET /inventory/managedObjects?pageSize=2000&q=$filter=(has(com_cumulocity_model_Agent)) $orderby=name` from both). The agent name lookup of `c8y agents get|update|delete` and `--agent` flags moves from `q` to `query`, which is what v2.59.0 sent; docs/proposals/BREAKING_CHANGE_CANDIDATES.md line 367 ("`agents.ListOptions.Query` is sent as `q`") is rewritten.
  - Notification 2.0: v2.59.0 returned the dial error of `realtime.Connect()` as it was (pkg/cmd/notification2/subscriptions/subscribe/subscribe.manual.go:131-133 at v2.59.0), so a refused first connect printed `websocket: bad handshake`. v3 prints `err.Error()` of `ConnectContext` (subscribe.manual.go:269-280 on v3), which would now be the longer text. The CLI maps a `*notification2.UpgradeError` to the text of its `Err` in that path. The log record "Failed to establish connection" keeps the dial error (the SDK logs before it wraps; tests/offline/realtime/handshake_errors.yaml:163). The realtime commands are not affected: the CLI builds its text from `ConnectError.Err` (pkg/c8ystream/realtime.go:89-104).
  - The reconnect texts of v3 (exit 100, no v2.59.0 equivalent; BREAKING_CHANGE_CANDIDATES.md lines 340 and 351) show the platform message instead of markup on a real tenant. The candidates page says so; no test changes (tests/offline/notification2/rejected_subscription.yaml checks `status 403`).
  - `notification2.CreateOptions.Source`, `Agents.GetOrCreate` and `Attempts` are not used by the CLI (it passes `Body`; grep on b9481849).
  - CLI PRs: 10b CLI (agents list through `Devices.ListAll` if Q1 (a), the first-connect text, the candidates page) and 10c CLI (pin and check only).

## Decisions

### Q1. What do the typed inventory lists return with empty options, and which parameter do agents use?

- (a) Recommended: scope by default, and move agents to `query`. An empty `Query` becomes the service's scope (the probe's scoped queries return exactly the kind), a non-empty one is sent as it is, so a caller who builds a query (the CLI) keeps full control and its request. Agents use `query` for lists and lookups, so an agent without `c8y_IsDevice` is found (probe: 17 of 2,381 are missed with `q`). The CLI keeps `q` for `c8y agents list` through `Devices.ListAll`.
- (b) Scope by default, keep `q` for agents. The CLI needs no change, but `Agents.List`, `ListAll` and name lookups keep missing agents without `c8y_IsDevice`, silently.
- (c) Docs only: the package docs and `ListOptions` say that an empty query lists every managed object. No behavior change, but `client.DeviceGroups.ListAll(ctx, devicegroups.ListOptions{})` stays a list of the whole inventory, which tenant-migrator hit and nothing flagged.

Tasks 10b.1 to 10b.3 and 10b.9 depend on Q1. With (b), 10b.2 and the agents part of 10b.9 are left out. With (c), 10b.1 to 10b.3 become a doc task in 10d and 10b.9 is a check only.

### Q4. Which small API items of C16, C17 and C18 go into v2.0.0?

- (a) Recommended: in 10c, `ext:` for `Agents.GetOrCreate` (C16; a six-line delegation that devices already has) and `notification2.CreateOptions.Source` as a reference string (C17; breaking, so before v2.0.0 or never). In 10e, `notification2.DescriptionSource` if the live check L1 confirms the header format (docs-before-v2). Docs and recipes for the rest (docs-before-v2, 10d). On the roadmap with reasons: `DeviceGroups.ListMembers` or a tree walk helper, a create body built from a managed object, `Identity.Ensure`, a typed accessor for `Meta["found"]`.
- (b) As (a), and the four helpers too, in one more SDK PR (size M). Each is additive and can ship in a minor release; doing them now adds API to freeze and compile cost for little gain over the recipes.
- (c) Docs only: no `Source` type change and no `ext:` for agents. `Source any` stays in v2 for good, and device-agent keeps its hand-written fragments.

Tasks 10c.1 to 10c.4 depend on Q4 (and 10e.3 in docs-before-v2). With (b), a task 10c.7 adds the helpers; with (c), 10c.1 to 10c.4 are left out and 10c.5 is a pin only.
