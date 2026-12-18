## Context

- Checked on go-c8y origin/v2 at 10875a8b, go-c8y-cli origin/v3 at 0169effad and go-c8y-cli tag v2.59.0 (go-c8y v0.38.0).
- Live probe `TestLive_RepositoryPatchProbe` (go-c8y PR #336, closed unmerged; run 50333381792, 2026-12-18). Tree: firmware F with version V1 1.0.0 (uploaded binary), version V2 2.0.0 (url only) and patch P1 1.0.1 (dependency 1.0.0, uploaded binary); software S with SV1 1.0.0 (binary), SV2 2.0.0 and a raw software patch SP1 1.0.1 (dependency 1.0.0). The facts and the result sets are in proposal.md items 1 to 5 and 14.
- go-c8y-cli v2.59.0: the requests of proposal.md item 5, read from the source of the tag and from a build of it run with `--dry` against a local capture server (no tenant).
- go-c8y-cli v3 at 0169effad, built and run the same way (`--dry`, a capture server for the lookups that a dry run still sends):
  - `c8y firmware versions list --firmware 12345`: `pageSize=20&query=$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and bygroupid(12345) $orderby=c8y_Firmware.version,creationTime&withParents=true`; with `--version 1.0.0` the version term follows the type; with `--orderBy name` the request is the same.
  - `c8y firmware patches list --firmware 12345`: `pageSize=20&query=$filter=(type eq 'c8y_FirmwareBinary') and bygroupid(12345) and has(c8y_Patch) $orderby=c8y_Firmware.version,creationTime&withParents=true`.
  - `c8y software versions list --software 12345`: `pageSize=20&query=$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch)) and bygroupid(12345) $orderby=c8y_Software.version,creationTime&withParents=true`.
  - `c8y firmware versions get --firmware 12345 --id 1.0.0` (and `delete`): lookup `pageSize=1&query=$filter=(type eq 'c8y_FirmwareBinary') and (c8y_Firmware.version eq '1.0.0') and bygroupid(12345) $orderby=c8y_Firmware.version,creationTime`, no patch filter. Software the same with `c8y_SoftwareBinary`. Without `--firmware`: `pageSize=5&query=$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and (c8y_Firmware.version eq '1.0.0')` (pkg/repodetails/versionlookup.go).
- The fake server (internal/pkg/fakeserver/handler_inventory.go:516-640) evaluates `type eq`, `has(...)`, `not(...)`, a dotted field `eq` (so `c8y_Patch.dependency eq '1.0.0'`), and `bygroupid(<id>)` over child devices, child assets and child additions. It stores the body of a `POST .../childAdditions` as sent, so a version and a patch made by the SDK look as the probe recorded. A cascade delete removes child additions (handler_inventory.go:214-252); binaries are not child additions of versions, so they stay, as on the platform. The form `not has(c8y_Patch)` without parentheses is not parsed; the SDK does not send it.

## Goals / Non-Goals

**Goals:**
- A firmware or software version list, and every version reference, returns versions only. A patch is reached only through `firmwarepatches`.
- go-c8y-cli v3 sends the v2.59.0 requests of the three list commands again, and its version lookups leave out patches, as v2.59.0 did.
- The doc items of 10z that the maintainer took (N2, N6 to N9, N11, N12) say what the code and the platform do, each with its source.
- 11z shows whether the round closed the findings.

**Non-Goals:**
- The fake server gaps N3, N4, N5 and N10, the reconnect log levels N13 and the helpers N14 (after v2.0.0 by decision, 2026-12-18), and C9 and C10 (after v2.0.0 by decision, 2026-12-11).
- An option that brings patches back into a version list. Patches have their own service; a caller who wants both uses `ManagedObjects.List`.
- A software patch service (Q2 (b) is the alternative not taken).
- The `fragment.series` form of `GetValuesForSeriesByName` (Q1 (b) is the alternative not taken).
- The known v3 differences of the name and version lookups (topic 6: `pageSize=1`, the `$filter=` form, the order). They stay as recorded on the candidates page.

## Decisions

### D1 The version queries leave out patches (N1)

- `firmwareversions.listB` and `softwareversions.listB` call `AddFilterPart("not(has(c8y_Patch))")` right after `AddFilterEqStr("type", ...)`. The resolvers (`resolveByVersionAndFirmwareID`, `resolveByVersionAndFirmwareName`, and the software ones) call `List`, so they get the filter too. The position follows the v2.59.0 lookup (`(type ...) and not(has(c8y_Patch)) and <version>`) and the CLI's `VersionWithoutParent`.
- The new requests (`GET /inventory/managedObjects`, the query parameter `query`):

| Call | `query` |
|---|---|
| `Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: "12345"})` | `$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and bygroupid(12345) $orderby=c8y_Firmware.version,creationTime` |
| the same with `Version: "1.0.0"` | `$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and (c8y_Firmware.version eq '1.0.0') and bygroupid(12345) $orderby=c8y_Firmware.version,creationTime` |
| the same with `Query: "(name eq 'x')"` | `... and (c8y_Firmware.version eq '1.0.0') and (name eq 'x') and bygroupid(12345) $orderby=...` |
| `Firmware.Versions.Get(ctx, firmwareversions.ByVersion("1.0.0", "12345"), ...)` (also `Update`, `Delete`, `ResolveID`, `GetOrCreate`, `Upsert`, `DeleteAndCreate`) | the `Version` row, `pageSize=2` (strict) or `pageSize=1` (first match, go-c8y-cli) |
| `ByVersionAndName("1.0.0", "myfw")` | the firmware name lookup as today, then the `Version` row with the found id |
| `Software.Versions.List(ctx, softwareversions.ListOptions{SoftwareID: "12345"})` | `$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch)) and bygroupid(12345) $orderby=c8y_Software.version,creationTime` |
| the same with `Version: "1.0.0"` | `$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch)) and (c8y_Software.version eq '1.0.0') and bygroupid(12345) $orderby=c8y_Software.version,creationTime` |
| `Software.Versions.List(ctx, softwareversions.ListOptions{})` (all software) | `$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch)) $orderby=c8y_Software.version,creationTime` |
| `ByVersion` and `ByVersionAndName` of software | the `Version` row of software, with the page size of the lookup mode |
| `Firmware.Patches.*` | unchanged: `$filter=(type eq 'c8y_FirmwareBinary') and (c8y_Firmware.version eq '1.0.1') and bygroupid(12345) and has(c8y_Patch) $orderby=c8y_Firmware.version,creationTime` (D6) |

- Effects, with the probe tree: `List(F)` and `ListAll(F)` return {V1, V2}. `Get(ByVersion("1.0.1", F))`, `Update` and `Delete` of it fail with the not found error of the resolver (`version not found: firmware=<F>, version=1.0.1`, `errors.Is(err, core.ErrNotFound)`), and P1 stays. `GetOrCreate(ByVersion("1.0.1", F), ...)` creates a version 1.0.1 (`Status` `op.StatusCreated`, `Meta["found"]` false), next to P1. `Upsert` the same. After that, a strict lookup of 1.0.1 returns the new version; before, a version and a patch with one number made it fail as ambiguous. The same for software and SP1.
- `Create` and `CreateVersion` do not change: they never read.
- The godoc of `firmwareversions.ListOptions`, `List`, `ByVersion`, `ByVersionAndName` and the package doc say that patches are left out, that the patch of a firmware is read with `firmwarepatches`, and that `Query` is added to the filter as it is, joined with `and` and without parentheses (`AddFilterPart`), so a `Query` with `or` must be wrapped in parentheses, or its `or` also matches patches and other types. The same for `softwareversions`, which says that the platform accepts a software version with `c8y_Patch` that no SDK call creates.

### D2 CHANGELOG (N1)

One section "Firmware and software versions leave out patches" (round 11, PR 11a) with a **Breaking (behavior)** row and a migration table:

- **Breaking (behavior):** `firmwareversions` and `softwareversions` leave out patches (managed objects with `c8y_Patch`). `List` and `ListAll` add `not(has(c8y_Patch))` to their query, and so does the lookup of `ByVersion` and `ByVersionAndName`, which `Get`, `Update`, `Delete`, `ResolveID`, `GetOrCreate`, `Upsert` and `DeleteAndCreate` use. Before, a firmware patch was listed as a version, and a version reference with the number of a patch returned, updated or deleted the patch; `GetOrCreate` found the patch and created nothing.

| Before | After |
|---|---|
| `Versions.List(F)` returned versions and patches | Versions only; read patches with `Firmware.Patches.List` |
| `Versions.Get(ByVersion("1.0.1", F))` returned the patch 1.0.1 | Not found when only a patch has that number |
| `Versions.GetOrCreate(ByVersion("1.0.1", F), ...)` returned the patch, `Meta["found"]` true | Creates the version 1.0.1 |
| `Versions.Delete(ByVersion("1.0.1", F))` deleted the patch | Not found; the patch stays |
| A version and a patch with one number: a strict lookup failed as ambiguous | The version |
| To list both | `ManagedObjects.List` with `$filter=(type eq 'c8y_FirmwareBinary') and bygroupid(<id>)` |

### D3 Offline scenarios and the fake server (N1)

- The fake server needs no change for the probe facts (Context). 11a checks each fact with a test against the fake (the requirement "Repository patches and binaries are stored as on the platform"); a fact the fake does not meet is fixed in 11a and listed in docs/maintainers/FAKESERVER_COVERAGE.md with the run 50333381792.
- One seed helper in test/c8y_api_test builds the probe tree with the SDK: `Firmware.Items.Create`, `Firmware.Versions.Create` (V1 with a `File` from a reader, V2 with a URL), `Firmware.Patches.Create` (P1 with a `File`, dependency 1.0.0), `Software.Items.Create`, `Software.Versions.Create` (SV1, SV2), and SP1 with `Software.Versions.Create` and `Annotations: []model.Fragment{model.Frag("c8y_Patch", map[string]any{"dependency": "1.0.0"})}`, which writes the same body as the probe's raw POST (type, `c8y_Software`, `c8y_Global`, `c8y_Patch`).
- Scenarios (one test each, `TEST_MODE=offline`): the lists of both services; `ListAll` with page size 1; `Get`, `Update` and `Delete` by the number of a patch; `GetOrCreate` and `Upsert` by the number of a patch; a strict lookup with a version and a patch of one number; the patch service; the software patch; the exact queries of D1 (unit tests with `httptest`, as softwareversions/api_test.go); the fake facts.
- A live test `TestLive_RepositoryVersionsWithoutPatches` (from the probe of PR #336, with its binary cleanup through `client.Binaries.Delete`) checks the same sets on the platform in the test-live job of the 11a PR. It stays in test/c8y_api_test.

### D4 go-c8y-cli keeps v2.59.0 (N1)

- Lists: in pkg/cmd/firmware/versions/list_list.go, pkg/cmd/firmware/patches/list_list.go and pkg/cmd/software/versions/list_list.go the CLI builds the query in the order of the `WithCumulocityQuery` options of the generated v2.59.0 commands (pkg/cmd/firmware/versions/list/list.auto.go, pkg/cmd/firmware/patches/list/list.auto.go and pkg/cmd/software/versions/list/list.auto.go at tag v2.59.0), joined with ` and `, empty terms left out:
  - `firmware versions list`: `--query` (formatted with `--queryTemplate`), `bygroupid(<id>)`, `not(has(c8y_Patch))`, `type eq 'c8y_FirmwareBinary'`, `(c8y_Firmware.version eq '<v>')`, `(c8y_Firmware.url eq '<u>')`.
  - `firmware patches list`: `--query`, `bygroupid(<id>)`, `has(c8y_Patch)`, `(c8y_Patch.dependency eq '<d>')`, `(c8y_Firmware.version eq '<v>')`, `(c8y_Firmware.url eq '<u>')`. No type term.
  - `software versions list`: `--query`, `bygroupid(<id>)` (left out without `--software`), `not(has(c8y_Patch))`, `type eq 'c8y_SoftwareBinary'`, `(c8y_Software.version eq '<v>')`, `(c8y_Software.url eq '<u>')`.
  - `--queryTemplate` formats only the `--query` value (pkg/c8yquery/query.go at v2.59.0); without `--query` it adds nothing (v3 today adds the template alone).
  - The firmware or software reference (an id, a name, or the pipeline) is resolved as v3 does today. v2.59.0 looked a name up with `pageSize=5` and the first match (`(type eq 'c8y_Firmware') and name eq '<name>'`); in its version lookups a firmware name with no match became the id `0`, and a software name with no match dropped `bygroupid`. The capture below records the v3 answer for a name that matches and one that does not; a difference that this PR does not restore goes to the candidates page.
- The CLI adds `--orderBy` (default `creationTime.date desc`, software `creationTime.date desc,creationTime desc`), and calls `client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: ..., GetOptions: ..., PaginationOptions: ...})`, as `c8y agents list` calls `Devices.ListAll` since round 10. The paging rule for `--includeAll` is the one of the other typed lists (pkg/cmd/devicegroups/list_list.go:108-121). The first requests are then byte-identical to proposal.md item 5. The output order is newest first again.
- Why not through the version services: they put their type, version and `bygroupid` terms in their own order and add `$orderby=<fragment>.version,creationTime`, so no `Query` the CLI passes gives the v2.59.0 request. Dropping the CLI's copy of `not(has(c8y_Patch))` (the 10z suggestion) would keep a request that already differs from v2.59.0.
- The CLI PR captures, with a build of tag v2.59.0 and a capture server, the requests of each list command without flags, with `--version` (or `--dependency`), `--url`, `--query`, `--queryTemplate`, `--orderBy`, `--includeAll` and `--totalPages 2`, with `--firmware` (or `--software`) a name that matches and a name that does not, with the firmware piped in (`c8y firmware versions get --id <id> | c8y firmware versions list`), and for software also without `--software`, and compares them with v3. A difference that the paging rule of the typed lists cannot avoid (`--includeAll`, `--totalPages`) goes to the candidates page next to line 349, which lists `--totalPages` on these lists already. The paging rule pages `--includeAll` without `--orderBy` by the `_id` keyset, as `v2.59.0` did; when the capture shows that, the sentence of line 350 that says the firmware and software versions and patches still page by offset is updated for the three lists.
- Lookups: no CLI code change. `firmware versions get|delete`, `software versions get|delete`, the version flags of pkg/cmdparser/reference.go and `firmware|software versions install` (pkg/repodetails/repodetails.go) use the SDK resolver, which leaves out patches after 11a. Their request is `pageSize=1&query=$filter=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and (c8y_Firmware.version eq '1.0.0') and bygroupid(12345) $orderby=c8y_Firmware.version,creationTime` (v2.59.0: `pageSize=5&query=(type eq 'c8y_FirmwareBinary') and not(has(c8y_Patch)) and c8y_Firmware.version eq '1.0.0' and (bygroupid(12345))`); the remaining difference is topic 6. The firmware patch lookups do not change.
- An offline CLI test against the fake server with the probe tree (a firmware with version 1.0.0 and a patch 1.0.1): `c8y firmware versions get --firmware <F> --id 1.0.1` and `delete` find no version and give the exit code and text that v2.59.0 gives against the same fake server (captured in the PR with the v2.59.0 build); `--id 1.0.0` returns V1; `c8y firmware patches get --firmware <F> --id 1.0.1` returns P1; the three list commands return no item of the other kind.
- The completion helpers (pkg/completion/firmwareVersion.go, firmwareVersionPatch.go) are not requests of a command and do not change.
- docs/proposals/BREAKING_CHANGE_CANDIDATES.md:355 becomes: the version lookups leave out patches again (go-c8y round 11), and the three list commands send the v2.59.0 query again, with `--orderBy` (go-c8y-cli round 11 PR); the lookup request keeps the differences of topic 6.

### D5 Docs (N2, N6 to N9, N11, N12)

Answer (2026-12-18): (a) Q1: 11b documents the name rule of `GetValuesForSeriesByName` now; the `fragment.series` form comes after v2.0.0. Reviewer question (answered 2026-12-18): the missing-id sentence (N12 F7) is in the table below.

Each doc change names its fact. The PR body of 11b lists them again with the source.

| Item | File | Change | Fact it rests on |
|---|---|---|---|
| N2 | pkg/c8y/jsonmodels/measurement_series.go (`GetValuesForSeriesByName`), pkg/c8y/api/measurements/api.go (`ListSeries`) | The argument is the series name of the answer (`Series.Name`, for example `"T"`), not the `fragment.series` form of `ListSeriesOptions.Series`; when two fragments have a series of that name the first in the `series` list wins; to pick one, find its index in `GetSeries()` (`Series.Type` is the fragment) and call `GetValuesForSeries(i)`. With Q1 (b): the `fragment.series` form is compared first. | The code (measurement_series.go:278-290); the 10z re-check ops-dashboard-F6 against the fake, whose series answer has the platform's shape since 10a (live probe of PR #324) |
| N6 | README.md import table (:34-46) | Rows for `api/core` (`UploadFileOptions`, `DryRunID`, `Error`, `NoContent`, `BinaryResponse`), `api/authentication` (`Password`, `Basic`, `Bearer`, `Certificate`, `FromTokenSource`) and, with its full path, `github.com/reubenmiller/go-c8y/v2/pkg/microservice` (`New`, `SubscribeNotifications`, `WatchSubscriptions`) | The package docs (api/core/doc.go, api/authentication/doc.go, pkg/microservice/doc.go) |
| N7 | README.md realtime section (:312-337); pkg/c8y/api/notification2/doc.go | One paragraph: for a long-running consumer in a microservice use `microservice.SubscribeNotifications`: it reconnects with a fresh token and back-off, creates the subscription again when `NotificationOptions.Subscription` is set, and acknowledges a message after the handler returns nil. A service with one tenant (`C8Y_MICROSERVICE_ISOLATION=PER_TENANT`) gets its tenant from `C8Y_TENANT`, and after `Bootstrap` `GetServiceUser("")` returns its one service user (`user.Tenant`); a multi-tenant service starts one call per tenant in `WatchSubscriptions` | The godoc of `SubscribeNotifications` (pkg/microservice/notifications.go:49-69); pkg/microservice/watch.go:124-133; microservice.go:296-328; docs/MICROSERVICE_TENANT_CONTEXT.md:249 |
| N8 | README.md:335; pkg/microservice/notifications.go:56-57 | Remove "for example after the subscription was deleted" and "for example because it was deleted". Say what rejects (a websocket upgrade or a token request answered with a 4xx status) and that a deleted subscription does not: the socket stays open and goes quiet, and the token request still answers 200; link the api/notification2 package doc section "Deleted subscriptions and expired tokens" | L1 fact 3 (run 50282116952); docs/maintainers/FAKESERVER_COVERAGE.md:419; api/notification2/doc.go:74-90 |
| N9 | pkg/c8y/notification2/notification2.go (`Message.Payload`), pkg/c8y/notification2/stream.go (`StreamData.Data`), pkg/c8y/api/notification2/doc.go | The payload of an alarm UPDATE has `source.id` and `source.self` but no `source.name`; the CREATE of an alarm or an event and the UPDATE of an event have it. Read the name from the CREATE or from the inventory | L1 fact 2 (run 50282116952): the alarm CREATE and UPDATE and the event CREATE and UPDATE of the header table |
| N11 | `Upsert` of firmwareversions, softwareversions and firmwarepatches | With a `File`, the update always uploads the file as a new binary and writes its url, also when the bytes are the same; without a `File`, an update whose version and url match is skipped (versions only; a patch is always updated); the old binary is deleted when it is hosted on the tenant (for a path and, with Q3 (a), for a reader) | The code (firmwareversions/api.go:535-570, softwareversions/api.go:560-595, firmwarepatches/api.go:481-500) |
| N12 | pkg/c8y/api/binaries/doc.go | A `Download` example: `Download`, `defer result.Data.Close()`, `io.ReadAll(result.Data.Reader())` | pkg/c8y/api/binaries/example_test.go:35-41 |
| N12 | pkg/c8y/op/result_funcs.go (`Meta.HasNextPage`) | It reports only that the answer has a `next` link, which is "a potential next page": the platform sends it also with the last page, so it is true on the last page and the next page is empty. The last page is the first one with fewer items than the page size, or an empty one. `ListAll` stops at the empty page. The godoc does not say that a partial page has no link (the fake server sends one with every page, internal/pkg/fakeserver/pagination.go; the platform was seen with a full last page only) | docs/c8y-oas.yml:32799; the 10z re-check ops-dashboard-F5 (a full last page); the `OffsetStrategy.Advance` stop rule (pkg/c8y/api/pagination/strategy.go) |
| N12 | docs/GROUP_TREES.md (new section "Alarms and operations of a group tree"), linked from the alarms and operations package docs | Alarms: walk the tree with the recipe and list per device, or use `Source` (the group) with `WithSourceAssets` and `WithSourceDevices`, which the OAS describes as alarms of related source assets and devices (how deep the platform follows is not checked live, so the recipe is the exact form). Operations: the platform has no group filter (`deviceId`, `agentId`), so walk the tree and list per device with `DeviceID` | docs/c8y-oas.yml (the alarm parameters `withSourceAssets`, `withSourceDevices`; the operation collection parameters); the recipe of docs/GROUP_TREES.md (round 10) |
| N12 (F7) | The godoc of the typed list methods that take a group or device id (alarms, operations, and the child lists of groups and devices), one sentence each | A group or device id that does not exist gives an empty list, not an error (the list is a filtered query, not a lookup of the id) | ops-dashboard F7 of 10z; the platform answers a list with an unknown source or parent with an empty collection |
| N12 | pkg/c8y/api/realtime/realtime_client.go (`SetOnStateChange`) | A second call replaces the function of the first; nil removes it | The code (realtime_client.go:626-632: one stored function) |
| Q3 | `Delete` of firmwareversions, softwareversions, firmwarepatches, firmwareitems and softwareitems | The binary uploaded for a version or a patch is a separate managed object linked only by the `url`; deleting the version, the patch or the item (also with `ForceCascade`) does not delete it; delete it with `client.Binaries.Delete` and the id at the end of the `url`. The `firmwareitems` godoc speaks of the binaries of its versions and patches only: a `File` of `firmwareitems.CreateOptions` is linked to the item as a child addition (`AddChildAddition`), as in the configuration service, which the probe did not cover | Probe of PR #336 (run 50333381792): the binaries of V1, P1 and SV1 are not child additions, and a cascade delete of F and S left them |

- Implementation note (11b): the missing-id sentence (N12 F7) is on `Alarms.List` and `ListAll` (`Source`) and `Operations.List` and `ListAll` (`DeviceID`, `AgentID`) only, not on the child lists of groups and devices. Those call `GET /inventory/managedObjects/{id}/childAssets` (and the other two), which is a lookup of the parent: the fake server, which copies the platform's answer for an unknown managed object, returns 404 `inventory/Not Found` for a missing parent (test `TestDocs_MissingIDGivesAnEmptyList`), so the claim of the table row does not hold there. The alarms and operations lists are filtered queries and return an empty list (same test). A name:, ext: or query: reference which matches nothing is an error of the resolver; the sentence says so.
- Implementation note (11b): the recipe for alarms and operations of D5 is a second program in docs/GROUP_TREES.md (`deviceIDsBelow`, the walk of the first recipe shortened to the device ids), so the exampletests build it as the first one; the page now holds two programs.

- `TestAPISurfaceRules`, the doc gate of round 8 and the code-block job keep passing; the new doc tests are in pkg/c8y/api/docs_before_v2_test.go (go/doc reads of the comments, Markdown reads of README.md and docs/GROUP_TREES.md), as in round 10.

### Implementation note (11a): the not found error of a version lookup names the version

Task 11a.14 asks that `firmware versions get|delete --firmware <F> --id 1.0.1` give the exit code and the text of v2.59.0 against the same fake server. They differed in the text, for any version number that matches nothing (not only a patch number): v2.59.0 printed `commandError: referenceByName: no matching items found. name=1.0.1  ::StatusCode=404`, v3 printed `serverError: version not found: firmware=<F>, version=1.0.1 [404] ...`. The cause: the version and patch resolvers returned a plain 404 [core.Error], while the firmware and software item resolvers return a `core.NameNotFoundError`, which the CLI reports as an unresolved name. The smallest fix is in the four resolver returns (`firmwareversions`, `softwareversions`, `firmwarepatches` with and without a dependency): they return `core.NewNameNotFoundError("firmware version" | "software version" | "firmware patch", <version>, <same message>)`. The message, the 404 status and `api.IsNotFound` do not change (the error unwraps to the 404 `*core.Error`); `core.NameNotFound(err)` now answers with the resource and the version. No CLI code changes: the runner already maps it.

### D6 The patch services (Q2)

Answer (2026-12-18): (a) Q2: no code change to `firmwarepatches`; offline tests pin its query; no `softwarepatches` service.

- With Q2 (a): no code change. 11a adds offline tests: `Firmware.Patches.List(F)` returns P1 only; `Get(ByVersion("1.0.0", F))` and `ByVersion("2.0.0", F)` answer not found; `ByVersionAndDependency("1.0.1", "1.0.0", F)` returns P1; dependency 9.9.9 answers not found; the query has `has(c8y_Patch)`. The spec pins it.
- With Q2 (b): a `softwarepatches` package under pkg/c8y/api/repository/software with `List`, `ListAll`, `Get`, `Create`, `Delete`, `ResolveID` and the `ByVersion` forms, built like `firmwarepatches`; one more SDK PR (size M) and a CLI check. With Q2 (c): `firmwarepatches.listB` drops the type term and puts `bygroupid` first.

### D7 Binaries left behind (Q3)

Answer (2026-12-18): (a) Q3: the godoc says that a delete leaves the uploaded binary. `Upsert` with any `File` deletes the old binary like a path does, after a successful update and only when the url changed. This timing change is part of the answer, and it is accepted.

- With Q3 (a): the godoc rows of D5, and in the three `Upsert` updaters the condition `opt.File.FilePath != "" || opt.URL != ""` becomes `!opt.File.IsZero() || opt.URL != ""`, so a reader also replaces the old binary. The old binary is deleted after the update succeeded, not before the upload as today (a failed upload or update now leaves the item pointing at a deleted binary), and only when the new url differs from the old one (today an `Upsert` with a `URL` that is the item's own hosted binary deletes that binary and then writes its url; the patch updater never skips, so a patch `Upsert` with its own url always does). Offline tests: `Upsert` with a `File.Reader` twice leaves one binary in the fake; `Upsert` of a patch with its own hosted url keeps the binary; an upload that fails (a reader that returns an error) keeps the old binary and the old url. CHANGELOG **Breaking (behavior)** row: "`Upsert` with a `File.Reader` deletes the old binary, as with a `File.FilePath`; the old binary is deleted after the update, and not when the url stays the same". go-c8y-cli passes a path (pkg/cmd/firmware/versions/create/create.go:142) and does not call `Upsert`, so nothing changes for it.
- With Q3 (b): the godoc says that a reader leaves the old binary. With Q3 (c): also `DeleteOptions.DeleteBinary`, which reads the object, deletes it, then deletes the binary of its `url`.

### D8 Task 11z (Q4)

Answer (2026-12-18): (a) Q4: the second score of 11z also leaves out N3, N4, N5, N10, N13 and N14.

- The 10z apps and re-check programs are in the scratch directory of the session (r10-apps, read only). 11z copies `r10-apps/recheck` to a new directory, points its go.mod at the head of `v2` after 11a and 11b (a `replace` in the copy, never committed), builds `c8y-fakeserver` from the same commit, and runs every program again. It adds one program for N1: the probe tree on the fake, then the lists, the lookups, `GetOrCreate` and `Delete` by the number of a patch, and the patch service.
- One reviewer re-scores repo-sync, ops-dashboard and bulk-onboarding (the apps of 10z below 9), and every other app whose findings changed (alarm-ticket-bridge: N7, N8, N9; ops-dashboard: N2, N12), with the rubric of 8z to 10z, and both scores of Q5 (round 10). With Q4 (a) the second score also leaves out N3, N4, N5, N10, N13 and N14.
- The result goes into prepare-v2-release task 4.4 (a table as for 10z) and docs/ROADMAP_AFTER_V2.md. Then the round is archived, and a CLI PR pins go-c8y to the head after 11z.
- Implementation note (11z): the 10z programs ops-dashboard-F5 and ops-dashboard-F6 expected the behavior to change (`HasNextPage` false on the last page, `"c8y_Outlet.T"` selecting the outlet). Q1 (a) and N12 keep the behavior and document it, so 11z rewrote the two programs to check the documented contract (the godoc text, the empty page after the last one, the index rule of `GetValuesForSeries`). The 10z check of the repo-sync F4 doc looked for one wording; 11z checks the statement in the three `Upsert` godocs.
- Implementation note (11z): the D1 sentence "`errors.Is(err, core.ErrNotFound)`" does not compile: `core.ErrNotFound` is a constructor, not a sentinel. The not found error of a version lookup answers `api.IsNotFound(err)` and `core.NameNotFound(err)` (checked by the N1 program). No public doc has the wrong form.

## Risks / Trade-offs

- A caller of `Versions.List` who relied on patches in the list loses them. The CHANGELOG row says how to list both. No known consumer does: go-c8y-cli adds the filter itself, and the 10z apps worked around the bug.
- `GetOrCreate` by the number of a patch now creates a version with that number. A version and a patch with one number is what v2.59.0 allowed too; the platform accepts it (the probe made P1 1.0.1 next to V1 1.0.0, and the version query keeps them apart).
- The CLI list commands no longer go through the version services, so a later change of those services does not reach the CLI lists. That is the point: their request is pinned to v2.59.0 by test.
- The v3 output order of the three list commands changes from by-version to newest-first. This restores v2.59.0; the v3 order was never released.

## Migration Plan

- 11a (SDK) and 11b (SDK docs) start together after the answers to Q1 to Q4; they touch different files, except the `Upsert` godoc (N11 in 11b) and the updater fix (Q3 (a) in 11a): 11b rebases on 11a if 11a merges first.
- 11a CLI is pinned to the 11a head and merges after 11a.
- 11z runs after 11a, 11b and 11a CLI are merged, then archives the change and pins the CLI.
