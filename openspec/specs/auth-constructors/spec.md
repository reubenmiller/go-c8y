# auth-constructors Specification

## Purpose
One call per kind of auth: `authentication.Password`, `Basic`, `Bearer`, `Certificate` and `FromTokenSource` return the `AuthOptions` for `ClientOptions.Auth`. Applied by the archived change docs-testing-and-auth.
## Requirements
### Requirement: One call per kind of auth
Package `authentication` SHALL provide `Password(tenant, username, password)`, `Basic(tenant, username, password)`, `Bearer(token)`, `Certificate(certificate, key)` and `FromTokenSource(ts)`, each returning an `AuthOptions` value that `ClientOptions.Auth` takes. `Password` SHALL leave `AuthType` unset, so the client exchanges the credentials for a token as it does today. `Basic` SHALL set `AuthType` to `[]AuthType{AuthTypeBasic}`. `Bearer` and `FromTokenSource` SHALL set it to `[]AuthType{AuthTypeBearer}`. `Certificate` SHALL leave it unset and set `Certificate` and `CertificateKey`, each a file path or PEM content.

#### Scenario: Basic sends no token request
- **WHEN** a client is created with `api.ClientOptions{BaseURL: srv.URL, Auth: authentication.Basic("t1", "alice", "secret")}` against a fake server and calls `client.Alarms.List`
- **THEN** the request carries `Authorization: Basic` with `t1/alice:secret` and the fake server sees no token request

#### Scenario: Password uses the token exchange
- **WHEN** a client is created with `authentication.Password("t1", "alice", "secret")` against a fake server whose login option is OAI-Secure and calls `client.Alarms.List`
- **THEN** the fake server sees the token request first and the list request carries the bearer token

#### Scenario: Token source
- **WHEN** a client is created with `authentication.FromTokenSource(ts)` where `ts` returns the token `abc`
- **THEN** the request carries `Authorization: Bearer abc`

#### Scenario: Fields of each constructor
- **WHEN** a unit test reads the result of each of the five constructors
- **THEN** only the fields named in this requirement are set

