## Context

- Checked on go-c8y origin/v2 at 5fee4e23: `managedobjects.CreateBulkStream` and its options (inventory/managedobjects/service.go:338-371), `BatchError.Offset` "set by streaming helpers" (core/batch.go), `measurements.CreateMany` and `CreateManyOptions` (measurements/api.go:382-440), `core.NewBatchError` (core/batch.go:107-134).
- Round 8 batch rules: a batch request is retried only when nothing was processed; a partial result is not retryable (batch-outcomes).

## Goals / Non-Goals

**Goals:** send an input of any size as measurement collections, with the position of a failed item in the whole input, in the shape of `CreateBulkStream`.

**Non-Goals:** continue after a failed batch, or a per-input result (roadmap, bulk streams); time-based flushing (compose with `pipeline.Batch`, as for `CreateBulkStream`).

## Decisions

### D1 Shape
- `CreateManyStream(ctx, CreateManyStreamOptions) *pagination.Iterator[jsonmodels.Measurement]`. `Items` is an `iter.Seq2[CreateOptions, error]` (typed, unlike the `any` of `CreateBulkStream`, because a measurement item always has the typed options). `BatchSize` 0 means 100. There is no upper cap in the SDK: the platform limits the size of a request, and the limit is checked with a live test when this is scheduled.
- An error element of `Items` ends the stream with that error before the next batch is sent; the batches before it stay written.

### D2 Failure
- A failed batch yields one error and ends the stream. With a `*core.BatchError`, `Offset` is the input position of the first item of the batch, so `Offset + Index` is the position of the failed item. With another error (transport, 401), the error is wrapped in a `*core.BatchError` with `Index` -1, `Offset` set and `Applied` `BatchAppliedUnknown`.
- The items yielded before the error are the created measurements of the batches that succeeded, in input order.

### D3 References
- Device references are resolved once per distinct reference for the whole stream (a cache on the stream), so a stream of 10,000 readings of one device sends one lookup.

## Risks / Trade-offs

- [A large `BatchSize` hits the request size limit of the platform] -> the default of 100 and the doc; the error ends the stream with `Offset` set.
- [The caller wants to continue after a failure] -> roadmap, bulk streams (`ContinueOnError`).

## Compile cost

`pagination.NewIterator[jsonmodels.Measurement]` exists already (ListAll); the batching loop is non-generic over `CreateOptions`. Measured when scheduled.

## Test strategy

Offline against the fake server: 250 items with `BatchSize` 100 send three requests and yield 250 measurements; a 422 on item 30 of the second batch yields a `*core.BatchError` with `Offset` 100 and `Index` 30 and stops; one lookup for a `name:` source used by every item; an error element of `Items` stops before the next request.
