## MODIFIED Requirements

### Requirement: Every public package has a package doc
Every non-internal package of the module SHALL have a package comment. Packages `jsonmodels` and `jsondoc` SHALL have a doc.go that explains the Facade, `Get` with a gjson path, `Decode`, `GetAs` and `Fragment[T]`, and when to use `model` (request types) instead of `jsonmodels` (response views). Every exported type, function, method, variable and constant of every non-internal package SHALL have a doc comment; a comment on a `var` or `const` group counts for its members. A go/ast test SHALL fail for a public package with no package comment, and for an exported declaration with no doc comment, in any public package, with no exception table.

#### Scenario: Missing package doc
- **WHEN** a contributor adds a package under `pkg/` without a package comment
- **THEN** the doc test fails and names the package

#### Scenario: Missing doc comment outside the data layer
- **WHEN** a contributor adds an exported method to `pagination.Iterator` without a doc comment
- **THEN** the doc test fails and names the method

#### Scenario: Read a fragment
- **WHEN** a reader opens the godoc of `jsonmodels`
- **THEN** it has an example that reads a custom fragment of a managed object with `GetAs` and `Fragment[T]`, and the example compiles

### Requirement: Examples can be copied
No Example function of a non-internal package SHALL import an `internal/` package in its body as shown by `go doc` or pkg.go.dev. Each Example SHALL create its client with `api.NewClientFromEnvironment(api.ClientOptions{})`, check the error and close the client. The offline run of the example code SHALL be kept by a test in the same package that points the environment at the internal fake server, calls the Example function and checks its output. Every program under `examples/` SHALL build in CI. An Example function and a program under `examples/` SHALL NOT drop an `op.Result`: a statement that calls a method returning `op.Result` and ignores the value SHALL fail `TestAPISurfaceRules`.

#### Scenario: Example as shown on pkg.go.dev
- **WHEN** a reader copies the body of the package example of `alarms` (`Example`) into a `main` function
- **THEN** it compiles with only imports of `pkg/...` packages of the module and the standard library

#### Scenario: Offline run kept
- **WHEN** `go test ./pkg/c8y/api/alarms` runs with no tenant
- **THEN** the hidden test runs the Example function against the fake server and its output matches, and `go test` itself compiles the Example function but does not run it

#### Scenario: Example programs
- **WHEN** CI builds `examples/create-measurement`, `examples/device-agent` and `examples/list-devices-by-query`
- **THEN** each builds, and `examples/client-simple-v2`, `examples/issue2-realtime` and `examples/cli-demo` no longer exist under those names

#### Scenario: Setup result dropped
- **WHEN** a contributor writes `client.ManagedObjects.Create(ctx, opt)` as a statement in an Example function
- **THEN** `TestAPISurfaceRules` fails and names the file and line
