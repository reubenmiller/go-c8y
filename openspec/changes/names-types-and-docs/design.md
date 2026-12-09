## Context

- Checked on go-c8y origin/v2 at bb8bc46b and go-c8y-cli origin/v3 at 6a2680022.
- Round 7 decided: `...Many` for collection writes, `*Bulk` only for platform bulk endpoints; retries log at Debug; no shared `StreamData` type; public `c8ytest` after v2.0.0. This change keeps them.
- The doc snippet check (tools/scripts/check-doc-snippets.sh) type-checks the package docs; check-doc-examples.sh builds complete `package main` blocks of README.md and docs/*.md. Both run in CI (the v2 workflow, "Check doc import paths and build examples").

## Goals / Non-Goals

**Goals:**
- A new user can import, list children, write measurements and set up users and roles without guessing names or fields.
- Every Go fragment in the docs compiles, so the docs cannot drift again.

**Non-Goals:**
- A child reference type (unless Q1 is answered (a)).
- Strict name lookups for the inventory family (after v2.0.0).
- Typed user, group and role bodies (after v2.0.0, unless Q5 is answered (b)).

## Decisions

### D1 Package moves (Q3)

| Today | After |
|---|---|
| api/userroles/users (`users`) | api/userroles/roleusers (`roleusers`) |
| api/userroles/usergroups (`usergroups`) | api/userroles/rolegroups (`rolegroups`) |
| api/usergroups/users (`users`) | api/usergroups/groupusers (`groupusers`) |
| api/userroles/inventory (`inventoryroles`) | api/userroles/inventoryroles (`inventoryroles`) |

- A `git mv` and the package clause; the `Client` fields and method names stay. The package docs of api/userroles and api/usergroups get a table of which service assigns what (roles to users, roles to groups, users to groups, inventory roles to users). The public surface check (`task check-surface`) and the API drift files are updated in the same PR.
- `rolegroups` is shorter than the CLI's alias `roleusergroups` and says what it holds (the roles of groups). The CLI changes its alias in 8g CLI.
- With answer (b), only the last row moves; with (c), README gets an import table with the aliases.

### D2 Child list docs (Q1)

- The godoc of `List` and `ListAll` of `childassets`, `childdevices` and `childadditions`, and their package docs, say: each item is a reference; `ID()`, `Name()` and `Self()` are set; other fragments are not. To read the full objects, list them with `client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: "bygroupid(<id>)"})` for the assets of a group, or with the `IDs` option for any list of children.
- A live test (`TestLive_ChildReferenceFields`) assigns a device with a fragment to a group, lists the child assets, and checks that `ID()` and `Name()` are set and the fragment is not. It fixes the doc to what the platform does.
- With answer (a), a `jsonmodels.ChildReference` type replaces this decision and the compile budget is reviewed in the PR.

### D3 Typed measurement collections

```go
type CreateManyOptions struct {
    // Items are the measurements, each built as Create builds its body.
    Items []CreateOptions `url:"-"`
    // Body is the raw collection, {"measurements": [...]}, sent as it is.
    Body any `url:"-"`
}
```

- Setting both fails before the request with an error that names both fields. Setting neither fails as today.
- Device references in `Source` are resolved once per distinct reference, as for `Body` (measurements/api.go `resolveListSources`).
- The godoc says: a `*core.BatchError` with `Applied == core.BatchAppliedNone` (a 422 from validation) means nothing was written, so the caller can fix item `Index` and resend all; `BatchAppliedUnknown` (a 5xx) means some may be written, so resend only after a read. An Example shows a builder loop with `Items` (the round 7 measurement value builder).
- The godoc of `CreateMany` links `ManagedObjects.CreateBulk` and says why the names differ (round 7).
- The `// ListSeriesOptions todo` line goes; `ListSeriesOptions` gets its doc.

### D4 Ambiguity is documented, not changed

- The service-shape requirement is restated: users, tenants, binaries, UI plugins and DTM assets report ambiguity with `*core.AmbiguousError`; `name:` of managed objects, devices, device groups, agents, device profiles and smart groups returns the first match the platform returns. The scenario with two devices named `dev01` changes to match.
- The godoc of `ByName` in each inventory package says "first match" and shows how to check for duplicates (`ListAll` with the name query and a count).
- An opt-in strict lookup goes on docs/ROADMAP_AFTER_V2.md. It would be additive.

### D5 Dry-run log line

- Without a dry-run handler, the Info line is `DRY RUN` with `method` and `url`; a Debug line adds the redacted headers. Same for the websocket report (api/websocket.go:524).

### D6 Docs and the snippet gate

- check-doc-snippets.sh also reads the doc comments of exported functions, methods and types (the same tab-indented block rule), and the ```go blocks of README.md and docs/*.md that are not `package main` (a statement list or declarations, as for package docs). docs/API_DESIGN.md and docs/proposals are excluded (they show proposed code). A block that is not Go starts with `// not Go`.
- Fixes found by the gate, at least: docs/V2.md:150 and :171 (`pipeline.FromSlice(names)`), the pipeline docs (`.Items()` instead of `.Seq()`, the `client.Bulk.CreateAlarms` line replaced by a call that exists (`client.Measurements.CreateMany`; alarms have no collection write), `Status: types.OperationStatusPending`).
- README: install with `go get github.com/reubenmiller/go-c8y/v2/pkg/c8y/api@latest` and then `go mod tidy` after the first import; an import table of the supporting packages (pkg/c8y/op, jsonmodels, jsondoc and notification2; pkg/c8y/api/model, pagination, pipeline and notification2) and of the user, group and role packages; `RetryAfter` returns `(wait, ok)`; a `RetryNone` example; `IsLookupError` is true for any failure during a lookup (use `NameNotFound` for "no match").
- Package docs of pagination: `ListAll` with no `PageSize` asks for 2,000 items per page. Date filters (`DateFrom`, `DateTo`) are inclusive on the platform, and are sent as RFC 3339 with the offset of the `time.Time` kept; the keyset strategy relies on the inclusive bounds.
- docs/TESTING.md: a fake `ListAll` with `pagination.NewIterator`, fake errors with `op.FailedWithStatus` and `api.ErrConflict` (works with `IgnoreConflict` after 8c), and the stateful fake server of 8a.
- The godoc of `Operations.Wait`: a recipe with `context.WithTimeout` per operation in a loop.
- The godoc of user, group and role create and update (Q5 answer (a)): the JSON keys the platform takes (`userName`, `email`, `firstName`, `lastName`, `password`, `enabled`, `customProperties`; `name`, `description` for groups).
- docs/OBSERVABILITY.md: retries log at Debug with the attempt and the wait; how to turn it on.

## Risks / Trade-offs

- [Import paths change once more before v2.0.0] -> four packages, 11 CLI lines, no code change; it is the last chance before the tag.
- [The wider snippet gate fails on many existing docs] -> the PR fixes them; the gate goes in with the fixes, not before.
- [Documented first-match lookups surprise users] -> stated in the godoc with a check recipe; strict mode on the roadmap.

## Test strategy

The scenarios of the spec deltas are tested offline: the moved packages build and `client.UserRoles.Users` has the type of `roleusers.Service`; `CreateMany` with `Items` sends the same body as `Body` with the same maps, both set fails before a request; a collection with a missing `type` gives a `*core.BatchError` with `Applied` none (fake of 8a); the dry-run log at Info has no `headers` attribute; the snippet gate fails on a planted `slices.Values` block in a test fixture. `TestLive_ChildReferenceFields` runs in the PR's test-live job.

## Implementation note (8g)

- The "which service assigns what" table of D1 is a bullet list in the package docs, not a table: a tab-indented block in a package doc is a code block for the snippet check (and for gofmt).
- `Items` is tagged `url:"-"` like `Body`, so `TestServiceShape` gets one exemption for `measurements.CreateManyOptions.Items` (a body value, not an identity).
- `CreateMany` builds each item with `bodydoc.Apply` and leaves `source.id` as given; the existing `resolveListSources` then resolves each distinct reference once, for `Items` and `Body` alike.
- The Debug line of D5 is `DRY RUN headers` (method, URL and the redacted headers). It is built only when the logger is enabled at Debug.
- D2 said that the other fragments are not set. The first live run of `TestLive_ChildReferenceFields` showed that the platform returns the stored fragments of the child (`c8y_Hardware`) in the reference. The docs now say that `ID()`, `Name()` and `Self()` are always set and that other fragments are not guaranteed (`c8y_Availability` was missing in the usability test); the recipe to read the full objects stays. The requirement and the live scenario in specs/public-surface/spec.md say the same (review of PR 8g).
- An item of `CreateManyOptions.Items` with only a raw `Body` (`[]byte` or `string`, no typed field) is sent as that JSON. `bodydoc.Apply` returns such a body as it is, and `json.Marshal` would have sent a `[]byte` as a base64 string (review of PR 8g).

## Implementation note (8h)

- The gate wraps a statement block in a function and builds it with `-gcflags=-e`. It drops the messages "declared and not used", "is not used", "no new variables" and `undefined: <lower-case name>`. Without that, 114 of the first 136 findings were fragments which keep a result unused or use `opts` or `id` from the text around them. A block which starts with `type` or `var` and then has a statement at the left margin is a statement list (a local type or var, then code); before, it was read as file level and failed.
- The tolerated `undefined: <lower-case name>` also hides an unknown package name: `c8ycontext.WithProcessingModeTransient` in docs/V2.md passed the gate (fixed in review to `api.WithProcessingModeTransient`). The compiler gives the same message for a package and a variable, so the gate cannot tell them apart; a typo in a package or variable name is left to review.
- Blocks with their own `package` clause are skipped by the doc-snippet gate: `check-doc-examples.sh` builds them.
- The fixture test (`internal/pkg/docgate`) runs the script with `DOC_SNIPPETS_FILES` set to fixture files. It is skipped with `-short`.
- The gate found 63 real findings after the filter; 21 were JSON or pseudo-code samples (now `// not Go`), the rest were calls or fields which do not exist and fragments with `...`.
- Inventory roles stand for "role" in 8h.6: the global roles are read-only.
