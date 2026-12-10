## ADDED Requirements

### Requirement: The collection doc covers every outcome
The godoc of `measurements.Service.CreateMany` SHALL say what each `BatchApplied` value means for the caller (`BatchAppliedNone`, `BatchAppliedPartial` with `Marker`, `BatchAppliedUnknown`), and the measurements package doc SHALL show how to send an input larger than one request in chunks and how to compute the position of a failed item in the whole input. The examples SHALL compile under the doc snippet check.

#### Scenario: The chunking recipe compiles
- **WHEN** the doc snippet check compiles the package doc of measurements
- **THEN** the chunking recipe compiles, and it uses `slices.Chunk`, `CreateMany` and `BatchError.Index`
