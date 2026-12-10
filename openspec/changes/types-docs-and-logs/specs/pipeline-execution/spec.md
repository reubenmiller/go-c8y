## ADDED Requirements

### Requirement: Unread items can be reported
`pipeline.Options.ReportUnread`, when true, SHALL make a run that stopped early (the context ended, or `MaxErrors` or `ErrorThreshold` stopped it) read the rest of the source without calling `fn`, pass each item it reads to `Options.OnSkipped` and count it in `Stats.Skipped`. An error element of the source read then SHALL NOT count as a failure. When false (the default), the pipeline SHALL NOT read from the source after the run stopped.

#### Scenario: Slice source cancelled
- **WHEN** 12 items from `pipeline.FromSlice` run with `Workers: 1` and `ReportUnread: true`, and the caller cancels the context during the third call
- **THEN** `fn` is called 3 times, `OnSkipped` gets the other 9 items, and the final `Stats` has `Completed + Failed + Skipped == 12`, with `-race`

#### Scenario: Default
- **WHEN** the same run has `ReportUnread: false`
- **THEN** `OnSkipped` gets only the items read but not started, as before, and the source is not read after the cancel

#### Scenario: Error limit
- **WHEN** 10 items run with `MaxErrors: 1`, `ReportUnread: true`, and the first item fails
- **THEN** the error is an `*AbortError`, and every item that `fn` did not get is passed to `OnSkipped`
