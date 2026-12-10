## Why

**After v2.0.0.** This change is designed now and scheduled after v2.0.0. It is additive, so it can ship in a v2 minor release. Round 9 (change types-docs-and-logs, PR 9f) documents the partial outcome of `CreateMany` and gives a chunking recipe first.

In the round 8 re-run, measurement-etl (8/10) sent 1,000 readings as chunks of `CreateMany` with its own loop, and computed the position of a failed item by hand. The managed objects already have the stream form: `managedobjects.CreateBulkStream` takes an `iter.Seq2[any, error]`, sends batches, and yields a `*core.BatchError` whose `Offset + Index` is the position of the failed item in the input (inventory/managedobjects/service.go:338-371, offset at :477). Measurements have only `CreateMany` with a slice (measurements/api.go:382-440).

It is an openspec change, not only a roadmap entry, because it must decide what happens after a failed batch (stop, or continue) and how a caller learns which inputs were written, which the batch rules of round 8 (batch-outcomes) constrain.

## What Changes

- `measurements.Service.CreateManyStream(ctx, opt CreateManyStreamOptions) *pagination.Iterator[jsonmodels.Measurement]` with `CreateManyStreamOptions{Items iter.Seq2[measurements.CreateOptions, error]; BatchSize int}`. It sends each batch with the body builder of `CreateMany` and yields each created measurement.
- A failed batch yields one `*core.BatchError` with `Offset` set to the position of the first item of the batch, and the stream stops (no `ContinueOnError`, which is the bulk streams roadmap item).
- Device references (`name:`, `ext:`) are resolved once per distinct reference across the whole stream.
- No breaking change.

## Capabilities

### New Capabilities

<!-- none -->

### Modified Capabilities

- `batch-outcomes`: a measurement stream reports the position of a failed item.

## Impact

- go-c8y: measurements (one method, one options type), docs (the chunking recipe of 9f points to it), CHANGELOG.
- Compile cost: one `pagination.NewIterator[jsonmodels.Measurement]` instantiation, which `ListAll` of measurements already has; no new generic shape.
- go-c8y-cli: none. `c8y measurements create` sends one request per input and does not use `CreateMany`.

Q5 (which after-v2 items get a change now) is in typed-identity-bodies/proposal.md.
