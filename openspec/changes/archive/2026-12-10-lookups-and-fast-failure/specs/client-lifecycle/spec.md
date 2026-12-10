## MODIFIED Requirements

### Requirement: Retry rule by method
The client SHALL retry GET, HEAD, OPTIONS, PUT and DELETE requests on network errors other than TLS certificate errors, too many redirects and an invalid URL scheme or header, on 429, and on 5xx other than 501. It SHALL retry POST and PATCH requests only on 429 and on 503 with a `Retry-After` header, unless `RetryOptions.RetryNonIdempotent` is true, in which case POST and PATCH follow the rule of GET. A request with several items (a measurement collection, an inventory bulk create or update, a trusted certificate bulk create) SHALL follow the rule of a POST, except that a response whose body holds a `bulkRequest` object SHALL NOT be resent. An upload (a multipart request or a request with a reader or file body) SHALL follow the rule of its method and send its content in full again, unless its content cannot be read again (a reader without Seek, a pipe or a device), in which case it SHALL be sent once. A bulk device registration SHALL be sent once. The number of retries SHALL be at most `RetryOptions.Count`. With the default count (`RetryOptions.Count` 0), a network error of a connection that was refused or of a host name that does not resolve SHALL NOT be retried; with an explicit count above 0 it SHALL be retried as any other network error.

#### Scenario: POST after a gateway error
- **WHEN** `client.Alarms.Create(ctx, alarms.CreateOptions{...})` gets 503 without `Retry-After` and `Retry.Count` is 2
- **THEN** the fake server receives exactly one `POST /alarm/alarms` and the result has `Attempts == 1`

#### Scenario: POST after Retry-After
- **WHEN** the same create gets 503 with `Retry-After: 0` and then 201
- **THEN** the fake server receives two `POST /alarm/alarms` and the result is `Created`

#### Scenario: GET after a server error
- **WHEN** `client.Alarms.Get` gets 502 twice and then 200 with `Retry.Count` 2
- **THEN** the result is OK with `Attempts == 3`

#### Scenario: Not implemented is final
- **WHEN** a GET gets 501
- **THEN** it is sent once

#### Scenario: Opt in to retry POST
- **WHEN** `RetryOptions{Count: 1, RetryNonIdempotent: true}` is set and a POST gets 502 and then 201
- **THEN** the fake server receives two POSTs

#### Scenario: Bulk create is never resent after a bulkRequest error
- **WHEN** `RetryNonIdempotent` is true and a bulk create gets 500 with a `bulkRequest.fragmentType`
- **THEN** the fake server receives exactly one `POST /inventory/managedObjects`

#### Scenario: Measurement collection after a 429
- **WHEN** `client.Measurements.CreateMany` with the default retry options gets 429 and then 201
- **THEN** the fake server receives two `POST /measurement/measurements` and the result is `Created`

#### Scenario: The CLI retries createBulk again
- **WHEN** go-c8y-cli runs `c8y measurements createBulk --retries 1` and the server answers 500 and then 201
- **THEN** the server receives two POSTs, as v2.59.0 sent; without `--retries` it receives one

#### Scenario: Refused connection with the default options
- **WHEN** a client with default retry options gets a device from `http://127.0.0.1:1`
- **THEN** the call fails after one attempt, in less than 500 ms, the error wraps the refused dial error (`syscall.ECONNREFUSED`, or `WSAECONNREFUSED` on Windows) and `Result.Retryable` is true

#### Scenario: Unknown host with the default options
- **WHEN** a client with default retry options gets a device from `http://does-not-exist.invalid`
- **THEN** the call fails after one attempt, in less than 500 ms when the resolver answers at once, with a `*net.DNSError`, and `Result.Retryable` is true

#### Scenario: Refused connection with an explicit count
- **WHEN** a client with `RetryOptions{Count: 2, WaitMin: 10 * time.Millisecond, WaitMax: 20 * time.Millisecond}` gets a device from `http://127.0.0.1:1`
- **THEN** it makes three attempts and fails with the refused connection

#### Scenario: Reset connection with the default options
- **WHEN** a test server closes the first connection without an answer and answers the second with 200
- **THEN** a GET with default retry options succeeds with `Attempts == 2`
