## Why

Trying a Cumulocity device feature needs an MQTT client, SmartREST template numbers and CSV quoting rules today. The SDK has device enrollment, but the step after it is a third-party client. The maintainer accepted the proposal "MQTT and SmartREST in the SDK and the CLI" on 2026-12-23 (go-c8y-cli docs/proposals/mqtt-and-smartrest.md, go-c8y-cli#930, answer (a) to Q1 to Q6). This change is the SDK part of its steps 0 to 3. The CLI part is the change with the same name in go-c8y-cli.

docs/maintainers/V2_STABILIZATION_REVIEW.md does not cover MQTT. The sources are the accepted proposal, the platform documentation (read on 2026-12-23) and a live probe on the CI tenant (platform 2026.475.0, PR #341, closed unmerged; runs [51284199259](https://github.com/reubenmiller/go-c8y/actions/runs/51284199259), [51293881525](https://github.com/reubenmiller/go-c8y/actions/runs/51293881525) and [51298020940](https://github.com/reubenmiller/go-c8y/actions/runs/51298020940)).

## What Changes

Everything is additive. Nothing here is **BREAKING**. It does not have to land before v2.0.0, but if it does, its exported API is stable from then on, so the surface is small on purpose.

- New package `pkg/c8y/smartrest`: SmartREST rows (`Row`, `Encode`, `Parse`), 13 functions for common messages, and a catalog of the static templates. It does not use the network and adds no dependency.
- New package `pkg/c8y/mqtt`: `Connect` to Core MQTT or to the MQTT Service, `Publish`, `Subscribe` as a `stream.Stream`, `Close`, typed errors with a hint, dry run, and a reconnect that never fights with another client.
- New package `pkg/c8y/mqttmsg`: the message struct that both share, so `smartrest` does not compile an MQTT library. `mqtt.Message` is an alias of it.
- One new field, `stream.Config.Err`: a stream whose subscription failed before it started.
- The fake server gets an MQTT broker for both endpoints, and `c8y-fakeserver` prints its addresses. New flags `--tenant` and `--domain` let two fake servers stand for two tenants.
- `examples/device-enrollment` uses the new package.

Not in this change: template collections (step 4), the Messaging Service (step 5), a will message, a persistent session, and settings such as the keep-alive. They can be added later without a break.

## Where the live facts change the proposal

| Proposal | Fact | This change |
|---|---|---|
| SmartREST escapes quotes with a backslash | Only from the platform to the device (`s/ds`). From the device to the platform (`s/us`) it is normal CSV: a quote is doubled, a backslash is an ordinary character, and `\"` stores a wrong text | Two rules, picked by the direction of the template (design.md D2) |
| `smartrest.Parse` returns one operation | The reply to template 500 holds several rows in one message | `Parse` returns `[]Record`, so no operation is lost |
| Connecting with a client ID in use closes the older connection | The MQTT Service always does. Core MQTT often leaves both open, and only the newer one gets operations | The SDK does not rely on it. The docs say that a connection can stay open and get nothing |
| Pending operations are not sent on the MQTT Service, ask with 500 | They are sent after subscribing to `s/ds`, as on Core MQTT | No special handling, the docs say so |
| (not known) | Core MQTT refuses a subscription to `s/ds` or `s/dt` until a device exists for the client ID | An error with a hint: send template 100 first |
| (open point) | No token is accepted on any endpoint | Only a password or a certificate. A client that has only a token gets `ErrNoCredentials` |
| (open point) | Core MQTT answers an MQTT 5 connect with reason code 0x01, which paho.golang does not report as an error | Every reason code other than 0 fails the connect |
| WebSocket with a certificate on Core MQTT is not supported | Confirmed (refused with code 5) | Error before connecting |

## Capabilities

### New Capabilities
- `smartrest`: SmartREST rows, the CSV rules of both directions, common messages and the catalog of static templates.
- `mqtt-connection`: one connection type for Core MQTT and the MQTT Service.

### Modified Capabilities
- `fake-server-fidelity`: the fake server answers MQTT like the platform.

## Impact

- New dependencies of the module: `github.com/eclipse/paho.mqtt.golang` v1.5.2 (MQTT 3.1.1, Core MQTT) and `github.com/eclipse/paho.golang` v0.24.0 (MQTT 5, MQTT Service). Only programs that import `pkg/c8y/mqtt` compile them. `github.com/mochi-mqtt/server/v2` v2.7.9 (MIT) is used by the internal fake server only.
- `api.Client` does not import `mqtt`, `mqttmsg` or `smartrest`. `TestCompiledFunctionBudget` must not rise.
- go-c8y-cli builds `cmd/c8y-fakeserver` from its own go.mod, so it needs the go.sum entries of the broker. Its change adds a `tool` directive for that.
- Docs: package docs, README (import table and an MQTT section), docs/API_DESIGN.md, docs/TESTING.md, docs/OFFLINE_TESTING.md, docs/maintainers/FAKESERVER_COVERAGE.md, CHANGELOG.
