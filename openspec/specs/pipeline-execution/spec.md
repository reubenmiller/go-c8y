# pipeline-execution Specification

## Purpose
How `pipeline.ForEach` and `pipeline.Collect` end a run: the error that says how the run ended (nil, `*AbortError`, `*PipelineError`, or the context error joined with the failures), no new work after a cancel, and every item reported (`OnError`, `OnSkipped`, the final `Stats`). Applied by the archived change paging-and-composite-correctness (round 8, PR 8e).
## Requirements
### Requirement: The pipeline error tells how the run ended
`pipeline.ForEach` and `pipeline.Collect` SHALL return nil only when every item succeeded, a `*pipeline.AbortError` when `MaxErrors` or `ErrorThreshold` stopped the run, and a `*pipeline.PipelineError` when the run completed and some items failed. When the context ended before the run completed, the error SHALL match `errors.Is(err, ctx.Err())` and, when items failed before, SHALL also give the `*PipelineError` of those failures through `errors.As`. The doc of each function SHALL state this contract.

#### Scenario: Some items failed
- **WHEN** `pipeline.ForEach` runs 10 items and `fn` fails for one
- **THEN** the error is a `*pipeline.PipelineError` with one failure, not nil

#### Scenario: Cancel after a failure
- **WHEN** `fn` fails for the first item and the caller cancels the context after the third call
- **THEN** `errors.Is(err, context.Canceled)` is true and `errors.As(err, &pe)` gives a `*pipeline.PipelineError` with one failure

#### Scenario: Every item succeeded
- **WHEN** `fn` succeeds for all 10 items
- **THEN** the error is nil

### Requirement: The pipeline reports every item
After the context ends, the pipeline SHALL NOT call `fn` for a new item and SHALL NOT read a new item from the source. Every item for which `fn` returned SHALL be passed to `OnError` (when it failed) and counted in the `Stats` given to `OnProgress`. Every item read from the source but not started SHALL be passed to `Options.OnSkipped` and counted in `Stats.Skipped`. `OnProgress` SHALL be called once after the last item with the final `Stats`.

#### Scenario: Items not started
- **WHEN** 10 items run with `Workers: 1` and the caller cancels the context during the third call
- **THEN** `fn` is called 3 times, the final `Stats` has `Completed + Failed == 3` and `Skipped` equal to the number of items read but not started, `OnSkipped` gets exactly those items, and the test passes with `-race`

#### Scenario: Results are not dropped on cancel
- **WHEN** 4 workers run and the context ends while all 4 are in `fn`
- **THEN** the final `Stats` counts all 4 items and `OnError` gets each of them that failed

