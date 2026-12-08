This change is last in round 7 (openspec/config.yaml). 7g can start, and be reviewed, after names-types-and-surface is merged; it merges after the operations-and-streams PRs, so the round order holds. 7h starts after every other round 7 PR is merged, so it documents the final names. Tasks marked (Q4) follow the maintainer's answer to Q4 (operations-and-streams proposal; 2026-12-08: (a)). With answer (c), 7g.1, 7g.4 and 7g.5 move to docs/ROADMAP_AFTER_V2.md, and 7g.2 and 7g.3 stay (TESTING.md and the two example programs, written with `AuthOptions` literals instead of the constructors). No go-c8y-cli PR.

## 7g. Auth, testing guide, request template (SDK PR 7g, size S-M)

- [x] 7g.1 (Q4) `authentication.Password`, `Basic`, `Bearer`, `Certificate` and `FromTokenSource` (design.md D1); README "Configuration" table; examples/certificate-login uses `Certificate`
- [x] 7g.2 (Q4) examples/oauth2-client-credentials and examples/tfa-login, each its own module; README "Examples" list; docs/V2.md:268-269 "planned" marks removed (design.md D2)
- [x] 7g.3 (Q4) docs/TESTING.md (design.md D3) and the first line of docs/OFFLINE_TESTING.md; README "Documentation" list
- [x] 7g.4 (Q4) No plain-HTTP credentials message for loopback hosts (design.md D4), internal only
- [x] 7g.5 (Q4) `api.RequestTemplate` and `RequestTemplateFromContext`, set in `httpcore.ExecuteResponseOnly`; the key in contexthelpers; docs/OBSERVABILITY.md (design.md D5); `TestCompiledFunctionBudget` unchanged
- [x] 7g.6 (Q4) Offline tests for every scenario of the auth-constructors spec, the request-context-options delta and the client-lifecycle delta, and the "A testing guide for users" requirement (design.md test strategy); `task check-examples`, `task check-docs`, `go test -race ./pkg/...`
- [x] 7g.7 Run the go-c8y-cli offline suites once against the SDK PR 7g head (no CLI PR): tests/offline/common/output_parity.yaml must still pass; CHANGELOG entries for the new functions and the log change (go-c8y-cli PR #895 pinned to e43750d4: build, test-offline with all five suites and test-extensions passed; the PR only moves the pin)

## 7h. Godoc, Examples, docs layout (SDK PR 7h, size M; lands last)

- [ ] 7h.1 The first-word rule in `TestAPISurfaceRules_Docs` with a negative fixture, and the 56 comment fixes (comment text only) (design.md D6)
- [ ] 7h.2 tools/scripts/check-doc-snippets.sh in `task check-docs`, checked once against a package doc with an unused variable; fix the `pkg/c8y/api` doc loop (doc.go:26) and every block it reports
- [ ] 7h.3 One comment per `api.Client` service field, grouped by area; remove the `ContextService` lines (client.go:170, :732); document `ClientOptions.Transport` (client.go:279)
- [ ] 7h.4 Examples with hidden `TestExample` for devices, devicegroups, binaries, tenants/tenantoptions, usergroups, microservices, identity, devices/registration, notification2 and remoteaccess/configurations (design.md D7); README "Examples" list
- [ ] 7h.5 Move the maintainer documents to docs/maintainers/ with `git mv`; update the coverage generator path, README, docs/, openspec/config.yaml (proposal rule) and links in openspec/changes; replace the docs/V2.md checklist with a link to the README feature list
- [ ] 7h.6 The small doc fixes of the proposal (Client.Use, Iterator.Err, pagination example error check, devices alias docs naming the fields that matter, measurements `Revert` comment, `op.IgnoreStatusCodes` and `HTTPStatus` of lookup failures, the "the CLI" remark of microservices/loggers.Set, the core artifacts pseudo-example, misspell with `-locale US`, the README import path line, the `spec` package doc)
- [ ] 7h.7 Offline tests for every scenario of the public-surface delta; `go vet ./...`, `task check-docs`, `task check-examples`, `go test -race ./pkg/...`; CHANGELOG (doc moves)

## 7z. Close

- [ ] 7z.4 7g and 7h merged; archive this change (auth-constructors becomes a main spec); then prepare-v2-release task 4.4 (tag v2.0.0) is the maintainer's decision
