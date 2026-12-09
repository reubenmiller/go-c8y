## 1. Documentation

- [x] 1.1 Rewrite `README.md` for v2 (install, quick start, minimum Go version 1.27, stability promise, links to design docs)
- [x] 1.2 Fix `/v2` import paths in `docs/V2.md` and `docs/DEFERRED_EXECUTION.md`
- [x] 1.3 Document the difference between `applications.List` filters and the `ListBy*` methods
- [x] 1.4 Document that `Tenant` on tenant-scoped options defaults to the client tenant and can be overridden with `api.WithTenant`

## 2. Exported surface

- [x] 2.1 List exported identifiers in `pkg/c8y/*.go` and `api/client_compat.go`; check go-c8y-cli usage for each
- [x] 2.2 Document used identifiers as supported; move unused ones to `internal`
- [x] 2.3 Review `go doc -all ./pkg/...` once more for anything exported by accident

## 3. CI

- [x] 3.1 Add a CI job that fails on v1 import paths in `README.md` and `docs/`
- [x] 3.2 Add a CI job that extracts and builds `package main` code blocks from docs
- [x] 3.3 Add a `gorelease` job comparing PRs to the latest v2 tag (non-blocking until `v2.0.0` exists, then blocking)

## 4. Release

- [x] 4.1 Confirm the must-land changes are merged, including adopt-generic-methods
- [x] 4.2 Vendor the core spec again; `c8ygen lint --strict` passes
- [x] 4.3 Group the CHANGELOG by area with migration tables for every breaking change
- [ ] 4.4 Tag `v2.0.0` (maintainer decision; archive this change after tagging)
  - Round 4 (client-lifecycle, realtime-streams, honest-results, shape-residue-and-docs) is merged; round 5 (compile-cost, followup-fixes) must merge first; order in openspec/config.yaml.
  - Round 7 (result-semantics, names-types-and-surface, operations-and-streams, docs-testing-and-auth) must merge first, in that order; rounds 5 and 6 are merged. The maintainer answers Q1 to Q4 of the round 7 proposals before the PRs start; with Q4 (c) the additive items of round 7 move to docs/ROADMAP_AFTER_V2.md. Order in openspec/config.yaml.
  - Round 8 (fake-server-fidelity, paging-and-composite-correctness, streams-and-microservice, names-types-and-docs) must merge first, in that order, from the usability test of 2026-12-09 (scores: agent average 7.2, adjusted 6.0). The maintainer answered Q1 to Q5 of the round 8 proposals on 2026-12-09 with "Yes, use defaults" (Q1 (b), Q2 (a), Q3 (a), Q4 (a), Q5 (a)). Task 8z re-runs the five apps and records the new scores here. Order in openspec/config.yaml.
