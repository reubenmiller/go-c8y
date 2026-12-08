Round 7 is four changes, in this order: result-semantics, names-types-and-surface, operations-and-streams, docs-testing-and-auth (openspec/config.yaml). Each numbered group is one SDK PR into `v2` and, where noted, one go-c8y-cli PR into `v3` pinned to the SDK PR head (same merge and check routine as rounds 5 and 6). This change is first: 7a has no CLI change and goes first in the round; 7b starts after 7a is merged. Tasks marked (Q1) or (Q2) follow the maintainer's answers in proposal.md (2026-12-08: Q1 (a), Q2 (b)).

## 7a. Empty ids, Retryable, op helpers (SDK PR 7a, size S)

- [ ] 7a.1 `core.ErrEmptyID`; the non-generic `(*TryRequest).validate()` at the top of `httpcore.ExecuteResponseOnly` (blank path parameter values, unresolved placeholders, `{tenantId}` exempt) returning through `FailedBefore`; the resolvers' "empty ... reference" errors wrap the sentinel (design.md D1)
- [ ] 7a.2 (Q1) With answer (a): `pkg/c8y/internal/retryrule.Resendable(err, idempotent)`; use it in execute_helpers.go:176 and client_request.go:393; failures before the request pass `idempotent = true`. With (b): a new `Result.Resendable` field with the same rule, `Retryable` unchanged. With (c): remove `Result.Retryable` and update the README, the op helpers and the tests
- [ ] 7a.3 (Q1) The field doc of `Retryable` (op/result.go:61) and of `Idempotent`; docs/API_DESIGN.md "Retry and Idempotency": the example uses `Operations.Update`, plus a paragraph on what to do for a `Create`; the README sentence on `Retryable`
- [ ] 7a.4 (Q1) op: delete `isRetryableError`, `isConflictError`, `contains` and `findInString`; classify lookups with `core.IsTemporary` and conflicts with `errors.Is(err, core.Error{Code: 409})`; `failed` takes the step (lookup or write) and uses the rule of 7a.2 (design.md D3)
- [ ] 7a.5 Tests: `TestEmptyIDFailsBeforeRequest` (every id-taking method, `""` and `" "`, dry run with a handler, exception table empty at the start, checked by `TestExceptionTablesArePermanent`); `validate` unit tests; the method x status `Retryable` table test (design.md test strategy); the op tests of D3 (a 404 whose text contains "500", `TryGetOrCreate` with a 500 and with a 503 plus `Retry-After`)
- [ ] 7a.6 Offline tests for every scenario of the service-shape delta and of the "One retry answer" and "Helpers classify errors by type" requirements; `TestRetryableMatchesIsTemporary` still passes for failures before the request
- [ ] 7a.7 docs/API_DESIGN.md R10 (an empty identity is an error); CHANGELOG with a migration table (empty id, `Retryable` for POST and PATCH, `TryGetOrCreate`); `go test -race ./pkg/...`, `TEST_MODE=offline go test ./test/c8y_api_test/...`, `go test ./pkg/c8y/internal/compilecost`

## 7a (CLI). Check only (no CLI PR unless 7a.8 finds a difference)

- [ ] 7a.8 Against the SDK PR 7a head, run the CLI offline suites with no expectation changes, and check `c8y events delete --id ""`, `c8y alarms get --id ""` and an empty line piped into `c8y events delete --dry`: compare with v2.59.0. If v2.59.0 sent a request to the collection URL and v3 now fails, record it in docs/proposals/BREAKING_CHANGE_CANDIDATES.md under "Not restored because v2.59.0 was wrong", with an offline test that pins the new error; the CLI never reads `Retryable` (0 uses), so nothing else changes

## 7b. Totals, retry options, debug log (SDK PR 7b, size S-M)

- [ ] 7b.1 `Meta.TotalElements()` and `TotalPages()` return `(int64, bool)`; `Iterator.TotalCount()` and `TotalPages()` return `(int64, bool)` (one-line methods); update the SDK call sites, the godoc (which option makes the server send the value) and docs/API_DESIGN.md "Collection Results"
- [ ] 7b.2 (Q2) With answer (b): `Count` 0 means 3 retries, `const RetryNone = -1`, `retryCount` in `newRestyClient`; rewrite the SDK tests that use `RetryOptions{}` or `Count: 0` for "no retry" (grep first). With (a): `api.NoRetry()` and the field docs. With (c): `Count *int`
- [ ] 7b.3 `RetryOptions.RetryAfterMax` (0 = 2 minutes, negative = no cap), enforced in `shouldRetry` (client_retry.go); the doc of `ClientOptions.Timeout` (no default, use a context deadline); README "Configuration"
- [ ] 7b.4 Debug through the Logger (design.md D6): request, response and retry records at debug level with attributes, redaction kept, the stderr default handler when `Logger` is nil; fix the `ClientOptions.Logger` doc (client.go:251)
- [ ] 7b.5 Offline tests for every scenario of the client-lifecycle delta and the "Totals tell a missing value from zero" requirement; `TestCompiledFunctionBudget` unchanged
- [ ] 7b.6 docs/API_DESIGN.md ("Retry and Idempotency" defaults table, "Result Type"), README, CHANGELOG with a migration table (`TotalElements`, `TotalPages`, `TotalCount`, `RetryOptions{}`, the 2-minute `RetryAfterMax` default, the debug output)

## 7b (CLI). Pin the retry behavior and the totals (CLI PR 7b, size S)

- [ ] 7b.7 (Q2) Pin the SDK PR 7b head; pkg/cmdutil/clientv2.go:132: `Count` from `HTTPRetryMax()` with 0 mapped to `apiv2.RetryNone` (answer b; nothing with a), and `RetryAfterMax: -1` (go-c8y-cli v2.59.0 used go-retryablehttp v0.7.8 `DefaultBackoff`, which waits for `Retry-After` without a cap); extend pkg/cmdutil/clientv2_retry_test.go: no `--retries` sends one request after a 503, `--retries 2` sends three, a 429 with `Retry-After: 1` is waited for
- [ ] 7b.8 pkg/c8ywait/checks.go:250: `n, _ := res.Meta.TotalPages()`, so a missing total stays 0 as in v2.59.0; the four `assert count` commands keep their requests (`pageSize=1&withTotalPages=true`); offline suites with no expectation changes

## 7z. Close

- [ ] 7z.1 Both PR pairs merged; exception tables hold only `permanent:` entries; archive this change (the deltas become part of the main specs)
