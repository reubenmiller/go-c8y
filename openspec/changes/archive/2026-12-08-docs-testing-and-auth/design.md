## Context

- Checked on go-c8y origin/v2 at 6d290d0f and go-c8y-cli origin/v3 at 046836d8b. The godoc counts come from a throwaway go/ast scan of the exported declarations of the module (deleted afterwards): 2,997 doc comments, 56 that do not start with the name.
- This change lands last in round 7, so its docs and Examples use the names of names-types-and-surface and the helpers of operations-and-streams. Two SDK PRs: 7g (auth, examples, TESTING.md, the request template, OBSERVABILITY.md, the loopback log; tasks marked (Q4)) and 7h (godoc rule and fixes, the snippet check, `Client` comments, Examples, the docs move; not dependent on Q4). No CLI PR.
- The rules that apply: public-surface "Every public package has a package doc" and "Examples can be copied" (archived round 5); `TestAPISurfaceRules_Docs` (api_surface_docs_test.go:120) already fails for an exported declaration with no doc comment.

## Goals / Non-Goals

**Goals:**
- A user can configure each kind of auth in one call, and finds an example program for OAuth2 client credentials and for TFA.
- A user knows how to unit-test code that calls the SDK without a tenant and without the internal fake server.
- Middleware can name a request by its template.
- pkg.go.dev reads correctly: every doc comment starts with its name, package doc code compiles, every `Client` service field says what it is for, and the main services have runnable Examples.

**Non-Goals:**
- The public `c8ytest` package: after v2.0.0 (decided). TESTING.md says so.
- An OpenTelemetry dependency or a tracing middleware in the SDK: OBSERVABILITY.md shows a recipe.
- New auth behavior. The constructors fill the struct the client already reads.
- A stable name for each method (an operation id such as `alarms.List`): after v2.0.0, it needs a generator change.

## Decisions

### D1 Auth constructors

```go
// Password returns the options to log in with a username and a password. The
// client exchanges them for a token, as the login options of the tenant say.
func Password(tenant, username, password string) AuthOptions

// Basic returns the options to send username and password as Basic auth on
// every request, with no token exchange (AuthTypeBasic). Use it for tests and
// for tenants that allow Basic auth.
func Basic(tenant, username, password string) AuthOptions

// Bearer returns the options to send token as a bearer token (AuthTypeBearer).
func Bearer(token string) AuthOptions

// Certificate returns the options to log in with a device certificate. Each
// argument is a file path or PEM content, as AuthOptions.Certificate is.
func Certificate(certificate, key string) AuthOptions

// FromTokenSource returns the options to take bearer tokens from ts
// (AuthTypeBearer), for example an OAuth2 client (pkg/oauth/clientcredentials).
func FromTokenSource(ts TokenSource) AuthOptions
```

- `Password` exists because `Basic` turns the token exchange off (middleware.go:435, :477, :483); a constructor named `Basic` that did the token exchange would contradict `AuthTypeBasic`. Most users want `Password`; tests want `Basic`.
- The result is a value that the caller can change (`opt := authentication.Certificate(c, k); opt.CertificateTransport = ...`). No functional options: `ClientOptions.Auth` is a struct field.
- README "Configuration" gets a table of the five, next to the environment variables. examples/certificate-login uses `Certificate`.

### D2 Two example programs

- examples/oauth2-client-credentials: `clientcredentials.Config` from flags or environment variables, `authentication.FromTokenSource`, one `client.Users.CurrentUser.Get` call, with `-dry-run`. Its own go.mod (like the eight example modules with a go.mod today), so `task check-examples` builds it and the SDK module gets no new dependency.
- examples/tfa-login: `client.LoginWithOptions(ctx, api.LoginOptions{TOTPCode: ...})` (client.go:1789; `TOTPCode` is the callback at client.go:1720) with the code read from stdin, then one call. Its own go.mod.
- docs/V2.md:268-269 lose the "planned" marks (with D7, the checklist goes away).

### D3 docs/TESTING.md

Sections, each with a short code block that `tools/scripts/check-doc-examples.sh` builds when it starts with `package main`:

1. Define the interface you need (`type alarmLister interface { List(ctx, alarms.ListOptions) op.Result[jsonmodels.Alarm] }`) and fake it with `op.OK` and `jsonmodels.NewAlarm`. No per-service interfaces in the SDK (decided).
2. `httptest.NewServer` with `ClientOptions{BaseURL: srv.URL, Auth: authentication.Basic(...), Retry: &api.RetryOptions{Count: api.RetryNone}, Logger: slog.New(slog.DiscardHandler)}`, so a test sends one request with no token exchange, no retry and no log output. (`api.RetryNone` is answer (b) of Q2 in result-semantics; with another answer the line follows it.)
3. A `RoundTripper` function instead of a server.
4. `api.WithDryRun`, `api.WithRequestHook` and `api.WithMockResponses` to check a request without sending it.
5. What is not public: the fake server (internal), and when `c8ytest` comes (after v2.0.0).

docs/OFFLINE_TESTING.md gets a first line: "This page is for contributors to the SDK. To test code that uses the SDK, see TESTING.md."

### D4 No plain-HTTP message for loopback hosts

The message comes from resty and has no request in its arguments. The SDK's resty middleware chain sees the request before resty logs: a request middleware (`OnBeforeRequest`, internal) sets `r.SetLogger(quiet)` for a request whose URL host is `localhost` or an IP for which `net.IP.IsLoopback` is true, where `quiet` is the same `restyLogger` with a flag that drops the one warning text. Other warnings of that request still log. If resty has no per-request logger in rc.4, the alternative is a host check in `restyLogger.Warnf` through a per-client flag set when the base URL is a loopback host (a client talks to one host). The PR picks the first that works and pins it with a test; both are internal.

### D5 Request template on the context

```go
// RequestTemplate is the method and the path template of an SDK request, for
// example GET /inventory/managedObjects/{id}.
type RequestTemplate struct {
    Method string
    Path   string
}

// RequestTemplateFromContext returns the template of the SDK request whose
// context ctx is. Middleware reads it from req.Context().
func RequestTemplateFromContext(ctx context.Context) (RequestTemplate, bool)
```

- `httpcore.ExecuteResponseOnly` (non-generic, the one path every request takes) puts the value on the request context before the request is sent: the method and the URL template that the request builder passed to `SetURL`, before path parameters are filled. A request built from a full URL (`client.Do` with `RequestOptions`) gets the path as given.
- The context key lives in pkg/c8y/internal/contexthelpers; `api` re-exports the getter (service-shape "Context switches and getters": `XFromContext(ctx) (T, bool)`).
- docs/OBSERVABILITY.md: a `Middleware` that times each request and labels it with the template; the attributes of the debug records of result-semantics D6; how to pass a trace header with `WithRequestHook`. Plain standard library code; one sentence on how an otelhttp transport fits as `ClientOptions.Transport`.

### D6 Godoc rules

- `TestAPISurfaceRules_Docs` gets the first-word rule: the doc comment of an exported declaration starts with its name; for a type, `A`, `An` or `The` may come first. Comments of a group (`const (...)`, `var (...)`) are exempt, as in the existing rule. No exception table. The 56 comments are rewritten (comment text only).
- A snippet check, tools/scripts/check-doc-snippets.sh, run by `task check-docs` (CI runs it, .github/workflows/v2.yml:81): for every public package, it takes the indented code blocks of the package doc (`go doc` output), wraps each in `func _() error { ...; return nil }` in a file of a temporary package inside the module (as check-doc-examples.sh does for `package main` blocks), imports the documented package itself (so a name such as `notification2`, which two packages of the module have, resolves to the right one), adds the other imports with `go run golang.org/x/tools/cmd/goimports@<pinned version>` (the same pattern as `gorelease` in check-api-compat.sh, so the module gets no new dependency) and runs `go vet` on it. It fails with the package and the line. A block that is not Go (a shell command, a URL) starts with `// not Go` and is skipped. A script, not a Go test, so it needs no heuristic importer and no new module dependency.
- The `api` package doc example checks `err` in the loop (doc.go:26). The `auditrecords` and `softwareversions` doc loops are checked by the same test.
- `api.Client`: one comment line per service field, grouped by area (inventory, device management, data, tenants and users, applications, realtime and notifications, repository, platform services), and the `// Context *ContextService` line (client.go:170) and the commented line at client.go:732 removed. `ClientOptions.Transport` says what happens to TLS settings, idle connections on `Close`, and that it is the place for a caching or tracing transport.

### D7 Examples and the docs layout

- An `Example` (with a hidden `TestExample` that runs it against the fake server) for devices, devicegroups, binaries, tenants/tenantoptions, usergroups, microservices, identity, devices/registration, notification2 (subscriptions and tokens, no websocket) and remoteaccess/configurations. Each uses the round 7 names and the helpers that exist when it is written (devicegroups uses `GetOrCreate` if operations-and-streams landed).
- docs/maintainers/ gets assessment.md, V2_STABILIZATION_REVIEW.md, API_GEN.md, API_GEN_DECISIONS.md, FAKESERVER_COVERAGE.md and IMPLEMENTATION_PATTERNS.md, with `git mv` so history follows. The generator of FAKESERVER_COVERAGE.md (internal/pkg/fakeserver/coverage_test.go) writes the new path. Links in README, docs/, openspec/config.yaml (the proposal rule) and the archived changes are updated with a single search for each file name (archived changes keep their text; only links are changed).
- docs/V2.md: the status checklist is replaced by a link to the README feature list; the rest of the page stays.

## Risks / Trade-offs

- [The snippet check is flaky on imports] -> it builds inside the module like check-doc-examples.sh and resolves only module and standard library packages; a block that needs anything else is marked as not Go, and the script prints the generated file on failure.
- [`Password` and `Basic` look alike] -> the godoc of each says what is sent, and README shows both with one line on when to use which.
- [A request template exposes internal URL constants] -> they are the platform's documented paths; the type is two strings and can grow fields in a minor release.
- [The loopback rule hides a warning someone wants] -> only for loopback hosts, where the traffic does not leave the machine.
- [Moving docs breaks external links to github.com/.../docs/V2_STABILIZATION_REVIEW.md] -> a one-line stub at each old path for one release would be a shim; instead the CHANGELOG lists the moves. These are maintainer documents.

## Test strategy

- 7g: unit tests of each constructor (fields and `AuthType`), and a fake-server test per constructor that the client sends the expected `Authorization` header (Basic with no token request; Password with the token exchange; Bearer; FromTokenSource); `task check-examples` builds the two new modules; the TESTING.md code blocks build with check-doc-examples.sh; the loopback test (a `slog` handler that records: no message for 127.0.0.1, ::1 and localhost; one message for another `http://` host, through a test `RoundTripper`); `RequestTemplateFromContext` in a middleware for `Alarms.Get` (`GET /alarm/alarms/{id}`), a list, a `Do` call, and absent outside a request.
- 7h: the first-word rule with a negative fixture in the existing `TestAPISurfaceRules_DocsAreFound` tree; the snippet check run once on a package doc with an unused variable (it must fail) before the fixes; the 10 `TestExample` tests; `go vet ./...`; check-doc-examples.sh and check-examples.sh after the move.
- All offline. go-c8y-cli: no PR; its offline suite is run against the 7g head once to confirm that tests/offline/common/output_parity.yaml still passes.

## Implementation notes (7g)

- The request template is set in `ExecuteResponseOnly` as designed, and also in `executeBinary` (a download does not call `ExecuteResponseOnly`) and in `Client.send` (the raw `Request` path does not either). Without these two, the "Do call" scenario and downloads would carry no template.
- The current-user service is `client.Users.Current`, so the examples use `client.Users.Current.Get`, not `CurrentUser`.
- D4 works with the first option: resty rc.4 has `Request.SetLogger`, and a request middleware registered with `AddRequestMiddleware` runs before `PrepareRequestMiddleware`, which adds the credentials and logs the warning. The middleware decides by the host of the request URL, or of the base URL for a path.
- Two existing tests (`Test_ClientOptions_Logger`, `TestClientWarnsOnceAboutPlainHTTPCredentials`) expected the warning from an `httptest` (127.0.0.1) server. They now use a `RoundTripper` and the host `http://example.test`, as the spec scenario "Remote plain HTTP host" says.
- 7g.7: `tests/offline/common/output_parity.yaml` of go-c8y-cli v3 asserts that `--verbose` shows no "Using sensitive credentials" text. The CLI hides the message itself, so the loopback rule changes no CLI output.
- Review: `Client.Request` sends a full URL in `RequestOptions.Path` to the base URL with only its path, so its template is that path too (`httpcore.TemplatePath`, shared with the request core), not the full URL. The httptest recipe of TESTING.md also runs as `Example_testingWithHTTPTest` with `// Output:`, so `go test` checks it.

## Implementation notes (7h)

- The first-word scan finds 72 comments, not 56: it also reads the comments of members of a `var (...)` group (the `ErrBadRequest` family of helpers.go began with a status number), a type whose comment began with a different type name, and three comments which a stray block comment had joined to their declaration. All 72 are fixed (comment text only). A member of a group with its own comment is checked, a comment on the group is exempt, as the design says.
- `//go:embed` is not a doc comment: `enrollment.DeviceRegistrationHeader` had only the directive, so it got a real comment.
- check-doc-snippets.sh type-checks with `go build`, not `go vet`: a block which ends with `return err` would give a vet "unreachable code" finding after the `return nil` that the wrapper adds, and the compile errors (an unused variable, an undefined name) are what the check is for. `ctx` (a `context.Context`) and `client` (an `*api.Client`) are declared at the package level of the generated file, because the docs say "with a client and ctx in scope" and a snippet may write `client, err := ...` itself. goimports is installed once with `go install` at a pinned version and run on each file, because it stops at a file which does not parse. The first run found 11 blocks of 79 which did not compile (the `api` doc loop, an undefined `created`, a bare struct literal, a pseudo-example for `core` artifacts, a JSON block, and aliases such as `groupusers` that the doc used and no import declared); all are fixed. A block was checked once with an unused `err` before the fix: the script failed with the package, the file and line, and the compiler message.
- misspell with `locale: US`: 42 findings are on lines which changed since `new-from-rev`, so they would fail the lint job. They are fixed in comments and in unexported names. Two log texts of the realtime client ("Context cancelled ...") keep their spelling with `//nolint:misspell`, because a log text is output (the CLI behavior guard). The 142 findings on older lines stay, as `new-from-rev` gates new code only.
- The `measurements` `Revert` comment came from the first line of the OAS description. The overlay now has its own doc for the field (`fields.revert.doc`), and the generated file is regenerated.
- `Result.HTTPStatus` and `op.IgnoreStatusCodes` now say that a call which failed before it sent a request (a name which matches no resource) has status 0; `IgnoreStatusCodes(r, 404)` does not clear it and `IgnoreNotFound` does. A test pins it (`TestLookupFailureHasNoHTTPStatus`).
- `ClientOptions.Transport` documents what the code does today: the client replaces the `TLSClientConfig` of a given `*http.Transport` with one that holds `InsecureSkipVerify` only. This is documented, not changed.
- `TestClientFieldsAreDocumented` covers the "Client fields are documented" requirement (a doc comment on every exported field, no commented-out field).
- Review: two moved documents linked the user documents that stayed in docs/ (`../CONTRIBUTING.md`, `./API_DESIGN.md` and four more); the links are fixed. The build outputs of examples/oauth2-client-credentials and examples/tfa-login (committed with 7g) are removed and ignored. The snippet check fails when it finds no block, so a failed `go list` does not pass as a clean run.
