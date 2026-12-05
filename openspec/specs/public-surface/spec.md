# public-surface Specification

## Purpose
What the module exports and how a reader finds it: utility code kept internal, one microservice constructor, a package comment for every public package and a doc comment for every exported type of the data layer, and examples which can be copied and still run offline.
## Requirements
### Requirement: Utility code is internal
The module SHALL NOT export the packages `proxy`, `encoding`, `matcher`, `wsurl`, `zipUtilities` (now `ziputil`), `encrypt`, `mapbuilder`, `wsconnadapter` and `tools/microservice_builder`; they SHALL live under `internal/` or be deleted when nothing imports them. The packages `certutil`, `password`, `oauth/api`, `oauth/device`, `oauth/clientcredentials`, `remoteaccess` and `microservice` SHALL stay public. `task check-api-surface` SHALL fail when one of the internal packages appears under `pkg/` again.

#### Scenario: Import of a moved package
- **WHEN** user code imports `github.com/reubenmiller/go-c8y/v2/pkg/matcher`
- **THEN** the build fails because the package does not exist, and no exported signature of the module names a type of a moved package

#### Scenario: Remote access still works
- **WHEN** the CLI builds `remoteaccess connect ssh` against the SDK after the move
- **THEN** it compiles with no change to its imports of `pkg/remoteaccess`, and its offline suite is unchanged

### Requirement: One microservice constructor
Package `microservice` SHALL have one constructor, `New(Options) (*Microservice, error)`. `Options.Host` SHALL set the platform URL (empty: `C8Y_BASEURL`) and `Options.Transport` SHALL set the HTTP transport. The package SHALL NOT export `NewMicroservice` or `Options.HTTPClient`.

#### Scenario: Microservice against a test server
- **WHEN** a test calls `microservice.New(microservice.Options{Host: srv.URL})` with the bootstrap variables set by `t.Setenv`
- **THEN** it returns a microservice whose client uses `srv.URL`, without sending a request

### Requirement: Every public package has a package doc
Every non-internal package of the module SHALL have a package comment. Packages `jsonmodels` and `jsondoc` SHALL have a doc.go that explains the Facade, `Get` with a gjson path, `Decode`, `GetAs` and `Fragment[T]`, and when to use `model` (request types) instead of `jsonmodels` (response views). Every exported type of `model` and `jsonmodels` SHALL have a doc comment. A go/ast test SHALL fail for a public package with no package comment, and for an exported type, function or method of `model` or `jsonmodels` with no doc comment.

#### Scenario: Missing package doc
- **WHEN** a contributor adds a package under `pkg/` without a package comment
- **THEN** the doc test fails and names the package

#### Scenario: Read a fragment
- **WHEN** a reader opens the godoc of `jsonmodels`
- **THEN** it has an example that reads a custom fragment of a managed object with `GetAs` and `Fragment[T]`, and the example compiles

### Requirement: Examples can be copied
No Example function of a non-internal package SHALL import an `internal/` package in its body as shown by `go doc` or pkg.go.dev. Each Example SHALL create its client with `api.NewClientFromEnvironment(api.ClientOptions{})`, check the error and close the client. The offline run of the example code SHALL be kept by a test in the same package that points the environment at the internal fake server, calls the Example function and checks its output. Every program under `examples/` SHALL build in CI.

#### Scenario: Example as shown on pkg.go.dev
- **WHEN** a reader copies the body of the package example of `alarms` (`Example`) into a `main` function
- **THEN** it compiles with only imports of `pkg/...` packages of the module and the standard library

#### Scenario: Offline run kept
- **WHEN** `go test ./pkg/c8y/api/alarms` runs with no tenant
- **THEN** the hidden test runs the Example function against the fake server and its output matches, and `go test` itself compiles the Example function but does not run it

#### Scenario: Example programs
- **WHEN** CI builds `examples/create-measurement`, `examples/device-agent` and `examples/list-devices-by-query`
- **THEN** each builds, and `examples/client-simple-v2`, `examples/issue2-realtime` and `examples/cli-demo` no longer exist under those names

