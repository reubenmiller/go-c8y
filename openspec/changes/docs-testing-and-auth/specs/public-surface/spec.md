## ADDED Requirements

### Requirement: Doc comments start with the name
The doc comment of every exported type, function, method, variable and constant of a public package SHALL start with its name; for a type, the article `A`, `An` or `The` MAY come first. A comment on a group documents its members and is exempt. `TestAPISurfaceRules_Docs` SHALL enforce it with no exception table.

#### Scenario: Copy-paste comment
- **WHEN** a contributor documents `func (s *Service) DeleteMany(...)` with `// Remove alarm collections specified by query parameters`
- **THEN** `TestAPISurfaceRules_Docs` fails and names the file, the line and the expected first word

### Requirement: Package doc code compiles
The indented Go code blocks of every public package doc SHALL type-check against the module when wrapped in a function body. `task check-docs` SHALL run this check, and CI SHALL run `task check-docs`. A block that is not Go SHALL start with the line `// not Go`.

#### Scenario: Unused variable in a snippet
- **WHEN** a package doc holds `for alarm, err := range result.Items() { fmt.Println(alarm.Text()) }`
- **THEN** `task check-docs` fails with the package and says that `err` is declared and not used

### Requirement: The Client fields are documented
Every exported service field of `api.Client` SHALL have its own doc comment, and the struct SHALL hold no commented-out fields.

#### Scenario: Fields on pkg.go.dev
- **WHEN** a reader runs `go doc api.Client`
- **THEN** each service field has a one-line comment and no `ContextService` line is shown

### Requirement: Runnable examples for the main services
devices, devicegroups, binaries, tenants/tenantoptions, usergroups, microservices, identity, devices/registration, notification2 and remoteaccess/configurations SHALL each have an `Example` function that follows "Examples can be copied", with a hidden test that runs it against the internal fake server and checks its output.

#### Scenario: Identity example offline
- **WHEN** `go test ./pkg/c8y/api/identity` runs with no tenant
- **THEN** the hidden test runs the Example against the fake server and its output matches

### Requirement: A testing guide for users
docs/TESTING.md SHALL show how to test code that uses the SDK without a tenant: a consumer-defined interface faked with `op.OK`, an `httptest` server with `authentication.Basic`, no retries and a discard logger, and the dry-run and mock context switches. Its `package main` code blocks SHALL build in `task check-docs`. docs/OFFLINE_TESTING.md SHALL say in its first line that it is for SDK contributors and link to TESTING.md.

#### Scenario: Guide code builds
- **WHEN** CI runs `task check-docs`
- **THEN** every `package main` block of docs/TESTING.md builds against the module
