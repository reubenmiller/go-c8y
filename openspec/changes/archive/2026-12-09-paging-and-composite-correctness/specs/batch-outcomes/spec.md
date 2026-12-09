## RENAMED Requirements

- FROM: `### Requirement: Batch requests are never retried automatically`
- TO: `### Requirement: Batch requests are retried only when nothing was processed`

## MODIFIED Requirements

### Requirement: Batch requests are retried only when nothing was processed
The SDK SHALL NOT automatically resend a request with several items after a response with a `bulkRequest` error, whatever the retry options say. It SHALL resend it after a 429 and after a 503 with a `Retry-After` header, and after the other retryable statuses only when `RetryOptions.RetryNonIdempotent` is true, as for any POST. `Result.Retryable` of a failed batch request SHALL be true only for 429 and for 503 with `Retry-After`.

#### Scenario: No automatic resend
- **WHEN** a bulk create returns `500` with a `fragmentType`
- **THEN** the fake server receives exactly one `POST /inventory/managedObjects` request

#### Scenario: Resend after a 429
- **WHEN** `client.ManagedObjects.CreateBulk` gets 429 with `Retry-After: 0` and then 201
- **THEN** the fake server receives two POSTs and the result is `Created`

#### Scenario: Retryable of a throttled batch
- **WHEN** `client.Measurements.CreateMany` with `RetryNone` gets 429
- **THEN** the result has `Retryable == true`
