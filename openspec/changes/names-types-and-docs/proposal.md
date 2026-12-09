## Why

The round 8 usability test (2026-12-09) found names, types and docs that sent new users the wrong way. None of them gives a wrong result on its own, but together they cost the five agents more time than the bugs of paging-and-composite-correctness. Each item was checked again on origin/v2 at bb8bc46b. docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover these items; the usability test is their source.

1. **Child lists return references, and nothing says so.** `ChildAssets.ListAll` and `ChildDevices.ListAll` yield `jsonmodels.ManagedObject` (managedobjects/internal/childrefs/service.go:50-73) built from `references.#.managedObject` (internal/httpcore/properties.go:16). On the platform each item has `id`, `name` and `self`, not the fragments. fleet-health read `c8y_Availability` from them and got nothing. The package doc (childassets/doc.go) says "read the references" but not which fields are set. (Q1)
2. **Four package names collide.** api/users, api/userroles/users and api/usergroups/users are all `package users`; api/usergroups and api/userroles/usergroups are both `package usergroups`; api/userroles/inventory is `package inventoryroles`. tenant-as-code needed four import aliases. go-c8y-cli uses the aliases `roleusers`, `roleusergroups`, `groupusers` and `inventoryroles` in 11 files. (Q3)
3. **Measurement collections have no typed input.** `measurements.CreateManyOptions` has only `Body any` (measurements/api.go:386-392), and the doc does not say what a `*core.BatchError` means for it. measurement-etl built maps by hand. `// ListSeriesOptions todo` is still in the code (measurements/api.go:455).
4. **Name lookups pick the first match.** `name:` of managed objects, devices and groups asks for one item (managedobjects/api.go:65, :90; internal/lookup/scoped.go:73) and never reports two. Probe: two groups named `Dup` gave the first, no error. The main spec service-shape "Ambiguous references have a typed error" has a scenario with two devices named `dev01` that expects an `*core.AmbiguousError`; that is not implemented. Only users, tenants, binaries, UI plugins (internal/refresolve/refresolve.go:82) and DTM assets (dtm/assets.go:269) report ambiguity.
5. **Doc code does not compile.** docs/V2.md:150 and :171 pass `slices.Values(names)` (an `iter.Seq`) to `pipeline.Collect` and `ForEach`, which take an `iter.Seq2[T, error]`. The pipeline docs call `.Seq()` on an iterator for the same parameter (api/pipeline/pipeline.go:192-193, :216-217, :292-293) and name a `client.Bulk.CreateAlarms` that does not exist (:117). The snippet check covers only package docs (tools/scripts/check-doc-snippets.sh) and complete `package main` blocks (check-doc-examples.sh).
6. **Smaller doc gaps.** README.md:15 installs the module root, which has no package, so a `go mod tidy` before the first import drops the requirement again (the next line says to import the packages, but not to run `go get` on `pkg/c8y/api` and then `go mod tidy`; one agent hit this); README.md:157 says `Error.RetryAfter()` "says how long to wait" but it returns `(wait, ok)`; `IsLookupError` (core/lookup.go:102) is true for any error during a lookup, also a timeout, which README.md:163 does not say; `ListAll` with no page size uses 2,000 (pagination/iterator.go:322), which no doc says; docs/TESTING.md has no fake for `ListAll` (`pagination.NewIterator`, iterator.go:195) or for errors (`op.FailedWithStatus`); the date filters are inclusive, which no doc says; `Operations.Wait` has no example with a timeout per operation.
7. **A dry run without a handler logs headers at Info.** api/middleware.go:164 and api/websocket.go:524 log `DRY RUN` with method, URL and the (redacted) headers. tenant-as-code got a multi-line header dump per planned request. go-c8y-cli sets a handler (pkg/c8ystream/runner.go:463), so it does not see this line.

### Corrections to the report

- "Page size defaults to 5 in ListAll" was not reproduced. A probe of `ChildAssets.ListAll` with no page size sent `pageSize=2000`. fleet-health set `PageSize: 100` itself. This becomes a doc line (item 6).
- "Rename CreateBulk to CreateMany" is not done: round 7 decided that `*Bulk` names a platform `/bulk` endpoint and `...Many` a collection write (`ManagedObjects.CreateBulk` posts the bulk content type; `TrustedCertificates.CreateBulk` posts to `/bulk`). The docs of `CreateMany` link the two.
- "Retries should log at Info" stays at Debug (round 7); `OnRetry` is on docs/ROADMAP_AFTER_V2.md. docs/OBSERVABILITY.md says how to see them.
- Typed request bodies for users, groups and roles move after v2.0.0 (Q5); this change documents the JSON keys.
- Items 27-29 of the report (a wrong `Source` type, a missing `go mod tidy`, a typo in a fragment name) were agent errors. The README install line (item 6) covers the second.

## What Changes

- **BREAKING** (import paths, before v2.0.0, Q3): api/userroles/users becomes api/userroles/roleusers, api/userroles/usergroups becomes api/userroles/rolegroups (`package rolegroups`), api/usergroups/users becomes api/usergroups/groupusers, api/userroles/inventory becomes api/userroles/inventoryroles. The `Client` fields keep their names (`client.UserRoles.Users`, `client.UserGroups.Users`).
- Child lists (Q1): the docs of `ChildAssets`, `ChildDevices` and `ChildAdditions` say that each item is a reference with `ID()`, `Name()` and `Self()` set, and show how to read the full objects (one `ManagedObjects.List` with `Query: "bygroupid(<id>)"` or `IDs`). A live test checks the fields. No type change.
- `measurements.CreateManyOptions.Items []CreateOptions`: each item is built as `Create` builds its body; `Body` stays for raw input; setting both fails before the request. The doc says what `*core.BatchError` means for a collection. The `todo` line goes.
- **BREAKING** (spec, no code): the service-shape requirement on ambiguous references names the resolvers that report ambiguity, and says that `name:` of the inventory family returns the first match. An opt-in strict lookup moves to docs/ROADMAP_AFTER_V2.md.
- A dry run without a handler logs method and URL at Info; headers go to a Debug line.
- Docs: README install and import table, `RetryAfter`, `RetryNone`, `IsLookupError`, the 2,000 default page size, inclusive dates, a `Wait` recipe with a timeout per operation, docs/TESTING.md fakes for `ListAll` and errors, the JSON keys of user, group and role bodies, the pipeline docs, docs/V2.md, retries in docs/OBSERVABILITY.md.
- The doc snippet check also type-checks the indented Go blocks of exported function doc comments and the ```go blocks of README.md and docs/*.md that are not `package main`.

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `public-surface`: package names match their import path and do not collide; doc code in function comments and Markdown compiles; child lists and measurement collections are documented and typed.
- `service-shape`: the ambiguity requirement states which resolvers report ambiguity.

## Impact

- go-c8y: the four user role and group packages (move), measurements (`Items`), api/middleware.go and api/websocket.go (log level), docs and package docs, tools/scripts/check-doc-snippets.sh, test/c8y_api_test (live child reference test).
- Compile cost: the moves change no code. `Items` adds no generic instantiation. `TestCompiledFunctionBudget` must not rise.
- go-c8y-cli v3: 8g CLI updates 11 import lines (3 for roleusers, 3 for rolegroups, 3 for groupusers, 2 for inventoryroles); with option (a) of Q3 the aliases become the package names. `measurements createBulk` keeps `Body` (its input is raw JSON). The CLI sets a dry-run handler, so the log change does not reach it. No CLI request or output changes; no entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md.
- The last task re-runs the five usability apps against the final SDK and the fake server and compares the friction with the report.

## Open questions for the maintainer

### Q1. What type should child lists return?

- (a) A new `jsonmodels.ChildReference` type with `ID()`, `Name()`, `Self()` and `ManagedObject()`. Honest, but it costs about 25-40 of the 57 functions of compile headroom (one more `Result` and `Iterator` instantiation), and 8 CLI call sites in 6 files change (devicegroups/listassets, devicegroups/children/childref, devices/listassets, devices/listchildren, devices/services/serviceref, devices/services/list).
- (b) Recommended: keep `jsonmodels.ManagedObject`; document the set fields in the godoc and package docs; add a recipe that reads the full objects; the fake server returns the name (fake-server-fidelity D4); a live test checks the fields.
- (c) Add a `Hydrate bool` option that reads the full objects. Hides an N+1 or a second query behind a flag.

Answer (2026-12-09): (b) Recommended: no new type; the godoc and package docs name the set fields, a recipe reads the full objects, and a live test checks the fields.

Tasks marked (Q1) follow the answer. With (a), 8g.2 grows to a type and a CLI change, and the compile budget needs a review.

### Q3. Should the colliding packages be renamed?

- (a) Recommended: move them to roleusers, rolegroups, groupusers and inventoryroles (the CLI aliases, with `rolegroups` for the CLI's `roleusergroups`). 11 CLI import lines; no other code change.
- (b) Move only api/userroles/inventory to api/userroles/inventoryroles (the package name already differs from the directory) and document aliases for the rest.
- (c) Docs only: an import table with the aliases in README.

Answer (2026-12-09): (a) Recommended: the packages move to roleusers, rolegroups, groupusers and inventoryroles.

Tasks marked (Q3) follow the answer.

### Q5. Typed bodies for users, groups and roles: before or after v2.0.0?

- (a) Recommended: after v2.0.0, as additive typed fields next to `Body`. Before v2.0.0 the godoc of each create and update lists the JSON keys the platform takes. tenant-as-code used maps without errors once it had the keys.
- (b) Before v2.0.0. About 6 option types, their tests and docs; more surface to keep stable, and it delays the tag.

Answer (2026-12-09): (a) Recommended: typed bodies come after v2.0.0; the godoc lists the JSON keys now.

Tasks marked (Q5) follow the answer.
