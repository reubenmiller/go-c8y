This change is second in round 8 (openspec/config.yaml), after fake-server-fidelity. It has four SDK PRs into `v2` (8b, 8c, 8d, 8e) and three go-c8y-cli PRs into `v3`, each pinned to the head of its SDK PR. Tasks marked (Q2) or (Q4) follow the answer recorded in proposal.md (2026-12-09: Q2 (a), Q4 (a)).

## 8b. Time keyset order (SDK PR 8b, size S)

- [x] 8b.1 measurements, operations and events `ListAll`: `Ascending` by range and `Revert` (design.md D1 and its implementation note), `NewTimeRequest` and `PageRevert`; alarms unchanged
- [x] 8b.2 Fake server: default order per entity, alarms ignore `revert` (filtering.go `OrderTimeItems` and its five callers)
- [x] 8b.3 Docs: `PageRequest.Ascending` names the table of D1; the `Revert` doc of operations also says "false: oldest first", as the one of measurements does (change the generator input, not the generated file)
- [x] 8b.4 Offline tests: keyset against offset for 23 measurements, 12 operations, 23 events and 23 alarms at page size 5 with each `Revert` value; the first request of a dry-run walk is unchanged; the fake order tests
- [x] 8b.5 Live test `TestLive_TimeseriesKeysetOrder` (from closed PR #301), with and without dates; it runs in the PR's test-live job. If the case without dates differs, adjust D1 for it in this PR
- [x] 8b.6 `TestCompiledFunctionBudget` does not rise; the PR body gives the numbers

## 8b (CLI). Keyset parity (CLI PR 8b, size S)

- [x] 8b.7 Pin go-c8y to the 8b head; offline tests: `c8y measurements list --includeAll` and `c8y operations list --includeAll` over more than one page print every item once in the v2.59.0 order (oldest first, and newest first with `--revert`), and `--dry` shows the same first request as before; update expectations that encoded the old fake order
- [x] 8b.8 No entry in docs/proposals/BREAKING_CHANGE_CANDIDATES.md: the output matches v2.59.0 again. The PR body says so

## 8c. Composites, ignore helpers and filters (SDK PR 8c, size M)

- [x] 8c.1 `managedobjects.GetOrCreate`: lookup and read through `ResolutionContext`; create only on not found; the reference in the error text; drop the `nolint` at get_or_create.go:201. The family `GetOrCreate` and `repoitem.GetOrCreate` read the found object through `ResolutionContext` too (they already create only on not found) (design.md D2, D3)
- [x] 8c.2 (Q2) `Devices.Create` adds `c8y_IsDevice` to map and typed bodies through the defaults hook; raw bodies unchanged (design.md D4)
- [x] 8c.3 `IgnoreConflict` and `IgnoreStatusCodes` match `core.ErrHasStatus` (design.md D5)
- [x] 8c.4 `alarms.CountOptions` comma tags, `WithSourceChildren` and `WithSourceAdditions`; the drift test of Count and List tags for alarms, events, measurements and operations (design.md D6)
- [x] 8c.5 Docs: `api.WithDryRun` (reference lookups are sent), the godoc of every `GetOrCreate` (lookup errors), `Devices.Create` (the marker), docs/TESTING.md (`IgnoreConflict` works on a faked `api.ErrConflict`)
- [x] 8c.6 Offline tests for each scenario of the result-semantics (dry run, ignore helpers) and service-shape deltas
- [x] 8c.7 `TestCompiledFunctionBudget` does not rise

## 8c (CLI). Alarm count parity (CLI PR 8c, size S)

- [x] 8c.8 Pin go-c8y to the 8c head; offline test: `c8y alarms count --status ACTIVE,CLEARED --severity MAJOR,MINOR --dry` sends one `status` and one `severity` parameter, as v2.59.0 (tests/auto/alarms has the list case at alarms_list.yaml:30)
- [x] 8c.9 Check that `c8y devices create --dry` sends the same body as before (raw template with `c8y_IsDevice`), and that `microservices serviceuser create` still ignores a real 409
- [x] 8c.10 No entry in BREAKING_CHANGE_CANDIDATES.md; the PR body lists the restored `alarms count` request

## 8d. Retry cause and batch retries (SDK PR 8d, size S-M)

- [x] 8d.1 Keep the last attempt's error in the retry hook; when the context ends during a wait, return `fmt.Errorf("%w (last attempt: %w)", ctx.Err(), lastErr)` (design.md D7)
- [x] 8d.2 Drop `SetRetryCount(0)` from the five builders; a response with a `bulkRequest` body is never resent; `Retryable` of a batch is true only for 429 and 503 with `Retry-After` (design.md D8)
- [x] 8d.3 Offline tests: the closed-port timeout (both `errors.Is`), a measurement collection with 429 then 201, a bulk create with a `bulkRequest` 500 and `RetryNonIdempotent`, `Retryable` of a throttled batch
- [x] 8d.4 Docs: README retry table (batches follow the POST rule), docs/OBSERVABILITY.md (the error text after a timeout)

## 8d (CLI). createBulk retries and timeout (CLI PR 8d, size S)

- [x] 8d.5 Pin go-c8y to the 8d head; offline tests with the request_lib.sh server: `c8y measurements createBulk --retries 1` sends two POSTs after a 500, one without `--retries`; `c8y devices list --timeout 300ms` still prints `command timed out` with exit code 106 (request_parity.yaml)
- [x] 8d.6 No entry in BREAKING_CHANGE_CANDIDATES.md; the PR body lists the restored retry

## 8e. Pipeline contract (SDK PR 8e, size S-M, Q4)

- [x] 8e.1 (Q4) Return value: nil, `*AbortError`, `*PipelineError`, or `errors.Join(ctx.Err(), pipelineErr)` (design.md D9)
- [x] 8e.2 (Q4) No `fn` call and no source read after the context ends; deliver every finished result to `OnError` and `Stats`; a final `OnProgress`
- [x] 8e.3 (Q4) `Options.OnSkipped(item any)` and `Stats.Skipped` (not with answer (c))
- [x] 8e.4 Docs: `ForEach`, `Collect` and the package doc state the contract (with answer (b), this is the only task of 8e)
- [x] 8e.5 Offline tests for each scenario of the pipeline-execution spec, with `-race`
- [x] 8e.6 No CLI PR: go-c8y-cli does not import pipeline

## Close

- [x] 8e.7 All PRs above merged; archive this change; time-series-paging and pipeline-execution become main specs
