## ADDED Requirements

### Requirement: A deleted Notification 2.0 subscription ends its consumers as on the platform
After the live check L1 (docs-before-v2, design.md D9), the fake server SHALL treat a consumer of a deleted Notification 2.0 subscription, an upgrade with a token of a deleted subscription, a token request for a deleted subscription and an expired token as L1 recorded on the platform (close code, status and message). docs/maintainers/FAKESERVER_COVERAGE.md SHALL cite the run of L1 for each. Without L1 (Q3 (c)), the fake SHALL close the consumers with the close code 1000 and answer an upgrade and a token request with 404, and the coverage page SHALL mark these answers as not checked live.

#### Scenario: Subscription deleted while connected
- **WHEN** a Notification 2.0 client is connected to the fake server and the test deletes its subscription with `DELETE /notification2/subscriptions/{id}`
- **THEN** the fake server closes the socket as recorded, and the client's next connect gets the recorded answer, which the client treats as `ErrSubscriptionRejected`

#### Scenario: Expired token
- **WHEN** a test creates a token with `expiresInMinutes=1` and connects with it after the fake server's clock passes its `exp`
- **THEN** the upgrade gets the recorded answer
