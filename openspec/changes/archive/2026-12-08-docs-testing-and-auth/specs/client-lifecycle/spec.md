## ADDED Requirements

### Requirement: No plain-HTTP credentials message for loopback hosts
The client SHALL NOT log the HTTP layer's message about credentials over plain HTTP for a request whose host is `localhost` or a loopback IP address (127.0.0.0/8, ::1). For any other `http://` host it SHALL log the message once per client at INFO level, as today. Other messages of the HTTP layer SHALL be unchanged.

#### Scenario: Test server on 127.0.0.1
- **WHEN** a client with Basic credentials sends a request to an `httptest.NewServer` URL and its `Logger` records every record
- **THEN** no record holds `Using sensitive credentials in HTTP mode`

#### Scenario: Remote plain HTTP host
- **WHEN** a client with Basic credentials sends two requests to `http://example.test` through a test `RoundTripper`
- **THEN** one INFO record holds the message
