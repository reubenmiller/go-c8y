## Why

A Go developer judges an SDK by pkg.go.dev, by the README's auth story and by how easily they can unit-test their own code. The round 7 assessment of origin/v2 at 6d290d0f (2026-12-08, the first-use and consistency-coverage-docs dimensions) found that auth beyond environment variables means filling a nine-field struct, that OAuth2 client credentials appear only in a `_test.go`, that nothing tells a user how to test code that calls the SDK, and that godoc has copy-paste errors and a package example that does not compile. docs/V2_STABILIZATION_REVIEW.md §5.8 (leftover v1 artifacts and documentation, Must) is the matching section. Everything here is additive (functions, docs, tests, one log condition); none of it changes a request of go-c8y-cli. It lands last in round 7 so that the docs describe the final names.

1. **Auth means a struct.** `authentication.AuthOptions` has nine fields (`Tenant`, `Username`, `Password`, `Token`, `CertificateKey`, `Certificate`, `CertificateTransport`, `AuthType`, `TokenSource`; options.go:11-42). Which fields go together, and what `AuthType` changes (`AuthTypeBasic` sends Basic on every request with no token exchange, middleware.go:435), is in the godoc of the middleware, not where a user looks. The README "Configuration" section shows only environment variables.
2. **OAuth2 and TFA are hidden.** pkg/oauth/clientcredentials exists, and `ExampleNewClient_withClientCredentials` is in pkg/c8y/api/example_oauth2_test.go:214, but no program under examples/ uses it, and there is no TFA example. docs/V2.md:268-269 still lists "OAuth2 / SSO authentication (planned)" and "Extensible token renewal (planned)", which both exist.
3. **No testing guide.** docs/OFFLINE_TESTING.md describes the internal fake server, which code outside the module cannot import. A user who wants to fake the SDK in a unit test has no guide (the public `c8ytest` package is after v2.0.0, decided).
4. **A plain-HTTP warning in every local test.** resty logs "Using sensitive credentials in HTTP mode is not secure" for any request with credentials over `http://` (resty middleware.go:300), which the SDK maps to INFO (resty_logger.go:43-49). Every test against `httptest.NewServer` gets it.
5. **Middleware cannot name a request.** A `api.Middleware` sees an `*http.Request` with the final URL (`/inventory/managedObjects/12345`), so a tracing span or a metric label has one value per id. The path template (`/inventory/managedObjects/{id}`) is known in `httpcore.ExecuteResponseOnly` and lost.
6. **Godoc errors.** A first-word scan of the exported declarations (go/ast, 2,997 doc comments) found 56 whose comment does not start with the name (`DeleteList` "Remove alarm collections...", `ListenServe` "Listen and serve..."). The package doc of `pkg/c8y/api` (doc.go:26) has `for alarm, err := range result.Items()` with `err` unused, so it does not compile when copied. The 35 service fields of `api.Client` (client.go:170-207) have no comments, next to the dead line `// Context *ContextService` (client.go:170; also client.go:732). `ClientOptions.Transport` (client.go:279) has no doc.
7. **Examples cover 14 packages.** 29 `Example` functions in 14 packages; services such as devices, device groups, identity, registration and Notification 2.0 have only a snippet in doc.go.
8. **Maintainer documents next to user documents.** docs/ holds assessment.md, V2_STABILIZATION_REVIEW.md, API_GEN.md, API_GEN_DECISIONS.md, FAKESERVER_COVERAGE.md and IMPLEMENTATION_PATTERNS.md next to the user guides.

### Corrections to the assessment

- The synthesis counted 58 godoc first-word mismatches; the scan on origin/v2 at 6d290d0f finds 56 (some were fixed by round 6).
- The synthesis asked for new Examples "with WithDryRun + WithMockResponses and // Output:". The public-surface rule "Examples can be copied" (archived round 5) says every Example creates its client with `api.NewClientFromEnvironment`, and a hidden `TestExample` runs it against the internal fake server (for example operations/example_run_test.go). New Examples follow that rule. The 10 services were picked by fake-server coverage (docs/FAKESERVER_COVERAGE.md): every endpoint they use is handled.
- The synthesis named the new type `api.Operation{Method, PathTemplate}` with `api.OperationFromContext`. `Operation` is a Cumulocity resource (device operations, `jsonmodels.Operation`), so a middleware author would read `api.Operation` as that. This change uses `api.RequestTemplate{Method, Path}` and `api.RequestTemplateFromContext(ctx) (RequestTemplate, bool)`, which follows the `XFromContext` rule of service-shape.
- The synthesis said every constructor sets `AuthType`. `authentication.AuthType` has no certificate value (`Unset`, `None`, `Basic`, `Bearer`), and `AuthTypeBasic` turns the token exchange off. So `Basic` sets `AuthTypeBasic`, a new `Password` leaves `AuthType` unset (the default: username and password are exchanged for a token), `Bearer` and `FromTokenSource` set `AuthTypeBearer`, and `Certificate` leaves it unset.
- Moving documents to docs/maintainers/ also moves the path that openspec/config.yaml names in its proposal rule (docs/V2_STABILIZATION_REVIEW.md) and the README links; both are part of the move.

## What Changes

- `authentication.Password(tenant, username, password)`, `Basic(tenant, username, password)`, `Bearer(token)`, `Certificate(certificate, key)` and `FromTokenSource(ts)`, each returning an `AuthOptions`. README "Configuration" shows them. (Q4)
- examples/oauth2-client-credentials and examples/tfa-login, each its own Go module, built by `task check-examples`. (Q4)
- docs/TESTING.md for users: a consumer-defined interface faked with `op.OK` and `jsonmodels.New...`; `httptest` or a `RoundTripper` with `authentication.Basic` (no token exchange), `RetryNone` and a discard logger; `WithDryRun`, `WithRequestHook` and `WithMockResponses`. docs/OFFLINE_TESTING.md says in its first line that it is for SDK contributors. (Q4)
- No plain-HTTP credentials message for loopback hosts (127.0.0.0/8, ::1, localhost): the SDK's resty logger drops it when the request host is a loopback host. (Q4)
- `api.RequestTemplate{Method, Path string}` and `api.RequestTemplateFromContext(ctx) (RequestTemplate, bool)`, set by `httpcore.ExecuteResponseOnly` on the request context before it is sent. docs/OBSERVABILITY.md: a middleware that names spans and metrics by template, and the slog attributes of the debug log; no OpenTelemetry dependency. (Q4)
- Godoc: a rule in `TestAPISurfaceRules_Docs` that a doc comment starts with the name (an article first is allowed for types), and the 56 fixes; a test that type-checks the indented Go code of every package doc; one-line comments on the `api.Client` service fields, grouped by area; the dead `ContextService` lines removed; the doc of `ClientOptions.Transport`.
- Examples for 10 services (devices, devicegroups, binaries, tenants/tenantoptions, usergroups, microservices, identity, devices/registration, notification2, remoteaccess/configurations), each with its hidden `TestExample`.
- docs/maintainers/: assessment.md, V2_STABILIZATION_REVIEW.md, API_GEN.md, API_GEN_DECISIONS.md, FAKESERVER_COVERAGE.md (and its generator path) and IMPLEMENTATION_PATTERNS.md; README and openspec/config.yaml links updated; the status checklist of docs/V2.md replaced by a link to the README feature list.
- Small doc fixes found by the round 7 check: `Client.Use`, `Iterator.Err`, the error check of the pagination example, the alias docs of `devices`, the `Revert` comment of measurements, `op.IgnoreStatusCodes` and `HTTPStatus`, the "the CLI" remark of `microservices/loggers.Set`, the pseudo-example of `core` artifacts, `misspell` with the US locale, the import path line of the README, and the package doc of `spec`.

## Capabilities

### New Capabilities

- `auth-constructors`: the `AuthOptions` constructors.

### Modified Capabilities

- `public-surface`: doc comments start with the name; package doc code compiles; the `Client` fields are documented; Examples for the 10 services; a testing guide.
- `request-context-options`: the request template is on the request context.
- `client-lifecycle`: no plain-HTTP credentials message for loopback hosts.

## Impact

- go-c8y: pkg/c8y/api/authentication (constructors), pkg/c8y/api (`RequestTemplate`, `Client` comments, resty logger), pkg/c8y/internal/httpcore (one context value), doc comments in many packages (comment text only), new Example files, docs/, examples/, tools/scripts (snippet check), README.
- No exported symbol is renamed or removed; the new ones are four functions, one more constructor, one type and one context getter.
- Compile cost: none. The constructors return a struct; `RequestTemplateFromContext` reads a non-generic context key; Example files are test code.
- go-c8y-cli v3: no change. The CLI keeps its `AuthOptions` literals. Its offline test tests/offline/common/output_parity.yaml:103 asserts that the plain-HTTP message is absent with `--verbose`; it stays true.

## Open questions for the maintainer

Q4 (which additive items go into v2.0.0) is asked in the operations-and-streams proposal; its answer covers the tasks marked (Q4) here too. With answer (c), docs/TESTING.md and the two example programs still ship in v2.0.0, without the constructors. The godoc, Example and docs/maintainers tasks (PR 7h) do not depend on it.

Answer (2026-12-08): (a) Recommended, as given to Q4 in operations-and-streams.
