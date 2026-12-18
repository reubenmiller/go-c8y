## ADDED Requirements

### Requirement: A missing application.properties is not a warning
`Microservice.InitConfiguration` SHALL log a missing application.properties file at Debug, with the paths it searched, and SHALL log a file that exists but cannot be read or parsed at Warn. The defaults (`server.port` 80 and the others) SHALL apply in both cases.

#### Scenario: No file
- **WHEN** a microservice calls `InitConfiguration` in a directory without application.properties, with a logger at Info
- **THEN** no record is written and `server.port` is `80`

#### Scenario: A broken file
- **WHEN** the directory has an application.properties that cannot be parsed
- **THEN** one Warn record names the file and the error
