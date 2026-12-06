## ADDED Requirements

### Requirement: Retryable of a failure before the request
A result that failed before a request was sent SHALL have `Retryable == core.IsTemporary(Err)`. A marshal, fragment-merge, validation or not-found error SHALL have `Retryable == false`; a resolver lookup that failed on the network or with a 5xx response SHALL have `Retryable == true`. Non-test code outside package `op` SHALL NOT pass a literal `true` as the `retryable` argument of `op.Failed`.

#### Scenario: Fragment that cannot be marshalled
- **WHEN** a caller uses `client.Operations.Create` with the fragment `model.Frag("c8y_X", math.Inf(1))`
- **THEN** `result.Err` is not nil, `result.Status` is `op.StatusFailed`, `result.Retryable` is false and no request is sent

#### Scenario: Resolver lookup fails on the server
- **WHEN** a caller uses `client.Operations.Create` with a device given as `name:dev1` and the fake server answers the lookup with 503
- **THEN** `result.Retryable` is true

#### Scenario: Class test
- **WHEN** the probes of `TestNoSwallowedStatus` collect every failed result without an HTTP status
- **THEN** each has `Retryable == core.IsTemporary(result.Err)`

### Requirement: Status and error agree
Every result with a non-nil `Err` SHALL have `Status` `op.StatusFailed`, or `op.StatusPartial` for a batch outcome. Every result with `Status == op.StatusFailed` SHALL have a non-nil `Err`. Package `op` SHALL provide `FailedWithStatus[T any](err error, httpStatus int, retryable bool) Result[T]`. `IgnoreStatusCodes` SHALL, when it clears an error, set `Status` to `op.StatusDuplicate` for 409 and `op.StatusSkipped` for any other code, and set `Idempotent`. Non-test code outside package `op` SHALL NOT build an `op.Result` composite literal with an `Err` field.

#### Scenario: Certificate authority missing
- **WHEN** a caller uses `client.TrustedCertificates.CertificateAuthority.Get(ctx, certificateauthority.GetOptions{})` and the tenant has no certificate authority
- **THEN** `api.IsNotFound(result.Err)` is true, `result.HTTPStatus` is 404 and `result.Status` is `op.StatusFailed`

#### Scenario: Ignore another status code
- **WHEN** a caller ignores a 422 with `IgnoreStatusCodes(422)` on a result that failed with 422
- **THEN** `result.Err` is nil, `result.Status` is `op.StatusSkipped`, `result.Idempotent` is true and `result.HTTPStatus` is 422

#### Scenario: Class test
- **WHEN** the probes of `TestNoSwallowedStatus` run every service method against servers that answer 404, 409 and 500
- **THEN** every result with an error has `Status` `op.StatusFailed` or `op.StatusPartial`, and every `op.StatusFailed` result has an error

#### Scenario: Hand-built failure
- **WHEN** a contributor writes `return op.Result[T]{Err: err}` in a service package
- **THEN** `TestAPISurfaceRules` fails and names the file and line
