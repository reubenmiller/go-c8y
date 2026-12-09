This change is last in round 8 (openspec/config.yaml). It has two SDK PRs into `v2` (8g, 8h) and one go-c8y-cli PR into `v3` (8g CLI), and closes the round with the re-run of the five usability apps (8z). Tasks marked (Q1), (Q3) or (Q5) follow the answer recorded in proposal.md (2026-12-09: Q1 (b), Q3 (a), Q5 (a)).

## 8g. Names and types (SDK PR 8g, size M)

- [x] 8g.1 (Q3) Move the four user role and group packages (design.md D1); update the API drift files and the public surface list; the "which service assigns what" table in the package docs of api/userroles and api/usergroups
- [x] 8g.2 (Q1) Child list docs and recipe (design.md D2); live test `TestLive_ChildReferenceFields`, in the PR's test-live job
- [x] 8g.3 `CreateManyOptions.Items`, the both-set error, the batch error doc and Example; remove the `todo` line and document `ListSeriesOptions` (design.md D3)
- [x] 8g.4 Ambiguity godoc on every `ByName` of the inventory family (design.md D4)
- [x] 8g.5 Dry-run log at Info with method and URL, headers at Debug (design.md D5)
- [x] 8g.6 Offline tests for each scenario of the public-surface and service-shape deltas (except the doc gate, in 8h); `TestCompiledFunctionBudget` does not rise

## 8g (CLI). Import paths (CLI PR 8g, size S)

- [x] 8g.7 (Q3) Pin go-c8y to the 8g head; change the 11 import lines (roleusers, rolegroups, groupusers, inventoryroles; drop the aliases that now equal the package names). No other change; the offline suite passes; no entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md (no request or output change)

## 8h. Docs and the doc gate (SDK PR 8h, size M, lands last)

- [x] 8h.1 Extend check-doc-snippets.sh to exported doc comments and Markdown Go blocks (design.md D6), with a fixture test that a bad block fails
- [x] 8h.2 Fix what the gate finds, at least docs/V2.md:150 and :171 and the pipeline docs
- [x] 8h.3 README: install line, import table, `RetryAfter`, `RetryNone` example, `IsLookupError`
- [x] 8h.4 Pagination package doc (2,000 default page size, inclusive dates sent with their offset); `Operations.Wait` recipe
- [x] 8h.5 docs/TESTING.md: `pagination.NewIterator`, `op.FailedWithStatus`, `api.ErrConflict` with `IgnoreConflict`, the stateful fake server
- [x] 8h.6 (Q5) The JSON keys in the godoc of user, group and role create and update (with answer (b): typed fields instead, as a separate PR before 8h)
- [x] 8h.7 docs/OBSERVABILITY.md: retries at Debug and how to see them
- [x] 8h.8 No CLI PR: docs only

## 8z. Re-run the usability apps and close the round

- [x] 8z.1 Re-run the five apps (fleet-health, firmware-rollout, alarm-escalation, measurement-etl, tenant-as-code) from the scratchpad sdk-apps/<app> folders against the SDK at the head of v2 after 8h and the c8y-fakeserver binary of the same commit. Same prompts and the same scoring as the round 8 report. Check the firmware-rollout realtime operations channel against the binary (not reproduced in-process)
- [x] 8z.2 Compare the friction with the round 8 report item by item: what is gone, what remains, what is new. Record the scores (agent and adjusted) next to round 8 in the round note of prepare-v2-release task 4.4. Anything new that blocks v2.0.0 becomes a round 9 item; anything else goes on docs/ROADMAP_AFTER_V2.md
- [x] 8z.3 All PRs of this change merged; archive this change
  - Done 2026-12-09 (PR docs/v2-r8-8z-close). The five apps were copied, pinned to `90dc0309` (head of `v2` after 8h) and run against the `c8y-fakeserver` binary of that commit. Scores (round 8 adjusted -> re-run): fleet-health 6 -> 8, firmware-rollout 7 -> 8, alarm-escalation 6 -> 8, measurement-etl 5 -> 8, tenant-as-code 6 -> 8. The firmware-rollout realtime operations channel works against the binary, except for operations created before the subscription is active (no ready signal, on docs/ROADMAP_AFTER_V2.md). Nothing new blocks v2.0.0, so there is no round 9; the new items are on docs/ROADMAP_AFTER_V2.md. The comparison is in prepare-v2-release task 4.4.
