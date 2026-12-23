Rules for both groups: read docs/API_DESIGN.md and the design of this change first. Every exported identifier has a doc comment that starts with its name. Tests are offline, with `-race` where goroutines are involved. Never raise a budget of `TestCompiledFunctionBudget`. If the platform or a library behaves differently from the design, follow the fact, change the design in the same PR and say so in the PR text.

## 1. SDK-A: smartrest (branch feat/v2-smartrest)

- [x] 1.1 `pkg/c8y/mqttmsg`: `Message` with `MarshalJSON` (D1), package doc, tests for text, binary payload and time.
- [x] 1.2 `pkg/c8y/smartrest`: `Record`, `Row`, `Encode`, `Parse`, `Message`, `Topic`, the topic constants and `ErrUnclosedQuote` (D2). Table tests with the live examples of D2, `FuzzRoundTripUpstream`, `FuzzRoundTripDownstream`, `FuzzParse`.
- [x] 1.3 The catalog with `Templates`, `LookupTemplate`, `Field`, `Template` (D3) and the tests for the catalog rules: unique names and IDs, reserved field names, only the last field repeated, valid examples, copy on return.
- [x] 1.4 `Record.Check`, `Record.Field`, `Record.String`, `Record.MarshalJSON` and `ErrUnknownTemplate` (D3).
- [x] 1.5 The 13 functions for common messages (D4), with one table test for their rows.
- [x] 1.6 A test that the package does not import paho or `pkg/c8y/api` (except `api/types`), and that `pkg/c8y/api` imports neither new package.
- [x] 1.7 Package doc with the two quoting rules and the backslash limit, a runnable example (`ExampleMessage`, `ExampleParse`), README import table, CHANGELOG, words for cspell.json.

## 2. SDK-B: mqtt (branch feat/v2-mqtt, after SDK-A is merged)

- [x] 2.1 `stream.Config.Err` with godoc and tests: `Err()` at once, `Items` and `Documents` yield it once, `Close` still runs the cleanup.
- [x] 2.2 Options, `Endpoint`, address rules (D6) and login (D7), without a network: table tests for URLs, defaults, username completion, token only, redacted text forms.
- [x] 2.3 The connection logic above the internal interface (D8, D9, D12) tested against the fake broker (done so, not with a fake transport) and as a table for the losses of D9: concurrent publish, reference counting, buffers, slow consumer, reconnect, close during reconnect, cancelled connect, no goroutine left.
- [x] 2.4 `core.go` with paho.mqtt.golang and `service.go` with paho.golang (D12). TLS, own CA, client certificate, proxy (CONNECT and SOCKS5) and WebSocket.
- [x] 2.5 Errors and hints (D10), dry run (D11). A test that no secret is in logs or errors.
- [x] 2.6 Package doc: a complete program for each endpoint, the duplicate client ID, the loop for long-running programs, what a token cannot do. Compiled snippets for README and docs.

## 3. SDK-B: fake broker (same branch)

- [x] 3.1 Replace the literals of the fake tenant by one accessor; `--tenant`, `--domain` (separate commit).
- [x] 3.2 Core and Service listeners with the rule table of D13, TLS and client certificates, WebSocket at `/mqtt`.
- [x] 3.3 Duplicate client IDs, `keepOlder`, `drop`, `refuse` and `connections` under `/_fake/mqtt/`, and the same as methods.
- [x] 3.4 SmartREST rows to REST handlers, automatic devices and children, operations to `s/ds`, 500 to 507, the replies of 105, 123, 600 and 602, the exact texts on `s/e`. A test for every row of the text table.
- [x] 3.5 The binary prints the addresses, help text, docs/OFFLINE_TESTING.md, docs/TESTING.md, and the differences to the platform in the source of docs/maintainers/FAKESERVER_COVERAGE.md.
- [x] 3.6 Tests of `pkg/c8y/mqtt` against the fake broker for every scenario of specs/mqtt-connection.

## 4. SDK-B: finish (same branch)

- [x] 4.1 Live tests (D14) in the live suite of the PR, with cleanup. Check on the PR that they ran and left nothing behind.
- [x] 4.2 `examples/device-enrollment` uses `pkg/c8y/mqtt`; its output no longer tells users to install mosquitto.
- [x] 4.3 docs/API_DESIGN.md (streams, errors, the 0-is-default rule for QoS), README section, CHANGELOG, roadmap entry for steps 4 and 5 of the proposal.
- [x] 4.4 `openspec validate --all --strict`, check-docs, check-examples, api checks, SonarCloud gate.
