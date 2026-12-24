# go-c8y

Unofficial Go client for the [Cumulocity](https://cumulocity.com/api/core/) REST API.

[![tests](https://github.com/reubenmiller/go-c8y/actions/workflows/v2.yml/badge.svg?branch=v2)](https://github.com/reubenmiller/go-c8y/actions/workflows/v2.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/reubenmiller/go-c8y/v2.svg)](https://pkg.go.dev/github.com/reubenmiller/go-c8y/v2/pkg/c8y/api)

## Requirements

- Go 1.27 or later. The SDK uses generic methods, which Go 1.27 introduced.

## Install

```sh
go get github.com/reubenmiller/go-c8y/v2/pkg/c8y/api@latest
```

The module path `github.com/reubenmiller/go-c8y/v2` has no package of its own, so `go get` of the bare path fails. Get the client package as above. After the first import in your code, run `go mod tidy` to add the other packages you use.

### Before v2.0.0

v2.0.0 is not tagged yet, so `@latest` does not find the module. Depend on a commit of the `v2` branch instead:

```sh
go get github.com/reubenmiller/go-c8y/v2/pkg/c8y/api@<commit>
```

Use the full or the short commit hash of the head of the [`v2` branch](https://github.com/reubenmiller/go-c8y/commits/v2). Go writes a pseudo-version (`v2.0.0-<date>-<commit>`) into your go.mod, as go-c8y-cli does. A branch name such as `@v2` does not work. Once v2.0.0 is tagged, `@latest` works and this section is removed.

The module needs Go 1.27. With an older `go` command and the default `GOTOOLCHAIN=auto`, `go get` downloads the 1.27 toolchain and raises the `go` directive of your go.mod.

`github.com/reubenmiller/go-c8y/v2/pkg/c8y/api` is the client, and each service has a package under `pkg/c8y/api` (for example `.../pkg/c8y/api/alarms`). The packages you import next to it:

| Import path (below `github.com/reubenmiller/go-c8y/v2/pkg/c8y`) | What it holds |
|---|---|
| `op` | `op.Result[T]`, the result of every call, and the helpers `op.Single`, `op.Failed` and `op.FailedWithStatus` |
| `jsonmodels` | The response views: `ManagedObject`, `Alarm`, `Event`, `Measurement`, `Operation` and the others |
| `jsondoc` | The JSON document under every view: read by path, decode into your own type |
| `notification2` | The websocket consumer of a Notification 2.0 subscription (`Client`) |
| `smartrest` | SmartREST rows of devices: `Row`, `Encode`, `Parse`, functions for common messages and a catalog of the static templates. It does not use the network |
| `mqtt` | A connection to Core MQTT or the MQTT Service: `Connect`, `Publish`, `Subscribe`, with the login and the network settings of the API client |
| `mqttmsg` | `Message`, the MQTT message which `smartrest.Message` builds |
| `api/model` | Request side models: fragments, the inventory query builder, typed enums |
| `api/pagination` | `Iterator`, the result of every `ListAll`, and the paging options |
| `api/pipeline` | Helpers for streams of items: `ForEach`, `Collect`, `Batch`, `Merge` |
| `api/core` | Types shared by every service: `core.UploadFileOptions`, `core.DryRunID`, the error types (`core.Error`) and the result data `core.NoContent` and `core.BinaryResponse` |
| `api/authentication` | The credentials for `api.ClientOptions.Auth`: `authentication.Password`, `Basic`, `Bearer`, `Certificate` and `FromTokenSource` |
| `api/notification2` | The Notification 2.0 service (`client.Notification2`): subscriptions, tokens and `SubscribeStream`; it also exports `Client`, `ErrSubscriptionRejected` and `ErrClientClosed` |
| `api/users`, `api/usergroups`, `api/userroles` | Users, user groups and global roles |
| `api/userroles/roleusers`, `api/userroles/rolegroups`, `api/userroles/inventoryroles`, `api/usergroups/groupusers` | The options of the assignments: roles of a user (`client.UserRoles.Users`), roles of a group (`client.UserRoles.Groups`), inventory roles (`client.UserRoles.Inventory`) and the members of a group (`client.UserGroups.Users`) |

The runtime of a microservice is outside `pkg/c8y`: `github.com/reubenmiller/go-c8y/v2/pkg/microservice` (`microservice.New`, `SubscribeNotifications` and `WatchSubscriptions`).

## Quick start

Set the connection details as environment variables:

```sh
export C8Y_HOST=https://example.cumulocity.com
export C8Y_TENANT=t12345
export C8Y_USER=username
export C8Y_PASSWORD=password
```

Then list the major alarms:

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

func main() {
	// Reads C8Y_HOST, C8Y_TENANT, C8Y_USER, C8Y_PASSWORD (or C8Y_TOKEN)
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not create the client:", err)
		os.Exit(1)
	}
	defer client.Close()

	result := client.Alarms.List(context.Background(), alarms.ListOptions{
		Severity: []types.AlarmSeverity{types.AlarmSeverityMajor},
	})
	if result.Err != nil {
		fmt.Fprintln(os.Stderr, "could not list alarms:", result.Err)
		os.Exit(1)
	}

	for alarm, err := range result.Items() {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(alarm.ID(), alarm.Text())
	}
}
```

To send a measurement, build the value fragment with `model.MeasurementValue` (or `model.Series("c8y_Power").Value("L1", 1.2, "kW").Value("L2", 1.4, "kW")` for several series). A NaN or infinite value fails before the request:

```go
created := client.Measurements.Create(ctx, measurements.CreateOptions{
	Source: managedobjects.ByName("my-device"),
	Type:   "c8y_TemperatureMeasurement",
	Values: []model.MeasurementFragment{model.MeasurementValue("c8y_Temperature", "T", 21.5, "C")},
})
```

Every call returns an `op.Result[T]` with the data, the error, the HTTP status, and request metadata: `Duration`, `Attempts` (the first attempt included), `Idempotent`, `Retryable` (for a failed request: sending it again is safe and may succeed; see the error table below) and `RequestID` (the `X-Request-ID` response header, when the server sends one). A call that sends several requests (a get-or-create) reports the `Attempts` of its last request: the create, or the read of the found object.

A response which is not 2xx is always an error: `Delete` of something missing returns the 404, `Create` of something that exists returns the 409. To make a call idempotent, say so at the call site: `client.Events.Delete(ctx, id, events.DeleteOptions{}).IgnoreNotFound()` (or `.IgnoreConflict()`, or `op.IgnoreStatusCodes(result, 404, 422)` for other statuses). `Result` keeps a small set of methods; the rest are functions of `op` (`op.IsSuccess(result)`, `op.IsDeferred(result)`, `op.Seq(result)`), and the error is the field: `result.Err != nil`, `api.IsNotFound(result.Err)`. A dry run (`api.WithDryRun`) sends no request which changes data and returns a `Skipped` result with `DryRun == true`. The GET requests which look up a reference, and the lookup and read of a `GetOrCreate`, are still sent. A `List` or `ListAll` sends nothing and yields nothing. A create returns a value with `ID() == core.DryRunID` and the fields of the body; do not pass that id to another call, and test `result.DryRun` before you use an id. Mock data needs `api.WithMockResponses`.

A `List` returns one page: the `Data` of its result is the page as a JSON array, not an item (`result.Data.ID()` is empty). Read the page with `result.Items()` or `result.Collect()`, and use `ListAll` for every page. `Iterator.Collect()` reads a `ListAll` into a slice and returns the items read before the first error together with that error; `Iterator.Seq()` stops at the first error, so check `Err()` after the loop.

## Client lifecycle

`api.NewClient` and `api.NewClientFromEnvironment` send no request and start no goroutine, so they work without a server and an unreachable server is not an error of the constructor. What the client needs is done when it is first needed:

- the bearer token is requested on the first request, or by `client.Login(ctx)`;
- the tenant is looked up (`GET /tenant/currentTenant`) on the first request whose path needs `{tenantId}` when no tenant is set (`ClientOptions.Auth.Tenant`, `C8Y_TENANT`, `api.WithTenant`). Concurrent first requests share one lookup, it is cancelled with the context of the request (but does not take the request's options, such as extra headers or query parameters), and a failed lookup is the error of that request and is tried again by the next one. Call `client.ResolveTenant(ctx)` to do it early;
- the realtime client is created on the first `client.Realtime()` or `SubscribeStream`.

Call `client.Close()` (usually `defer client.Close()`) when the client is no longer needed. It stops the realtime client and closes the idle connections of the transport the client created (not one passed in `ClientOptions.Transport`). It is safe to call more than once and from several goroutines, it does not cancel requests in flight, and requests made afterwards still work, but a new websocket connection fails with `api.ErrClientClosed`.

## Configuration

`api.NewClientFromEnvironment` fills the host and the credentials from environment variables (what you set in `ClientOptions` wins). When a setting has several variables, the first one with a non-empty value is used.

| Setting | Variables | Read by |
|---|---|---|
| Host | `C8Y_BASEURL`, `C8Y_URL`, `C8Y_HOST` | `api.NewClientFromEnvironment`, `authentication.HostFromEnvironment` |
| Tenant | `C8Y_TENANT` | `api.NewClientFromEnvironment`, `authentication.FromEnvironment` |
| Username | `C8Y_USERNAME`, `C8Y_USER` | `api.NewClientFromEnvironment`, `authentication.FromEnvironment` |
| Password | `C8Y_PASSWORD` | `api.NewClientFromEnvironment`, `authentication.FromEnvironment` |
| Token | `C8Y_TOKEN` | `api.NewClientFromEnvironment`, `authentication.FromEnvironment` |
| Certificate | `C8Y_CERTIFICATE_FILE` | `api.NewClientFromEnvironment`, `authentication.FromEnvironment` |
| Certificate key | `C8Y_CERTIFICATE_KEY_FILE` | `api.NewClientFromEnvironment`, `authentication.FromEnvironment` |
| Microservice base URL, tenant, service user | `C8Y_BASEURL`, `C8Y_TENANT`, `C8Y_USER`, `C8Y_PASSWORD` | `microservice.New` |
| Microservice bootstrap user | `C8Y_BOOTSTRAP_TENANT`, `C8Y_BOOTSTRAP_USER`, `C8Y_BOOTSTRAP_PASSWORD` | `microservice.New` |
| Microservice name and isolation | `APPLICATION_NAME`, `C8Y_MICROSERVICE_ISOLATION` | `microservice.New` |
| Show sensitive values in the debug log | `C8Y_LOGGER_HIDE_SENSITIVE` (`false` shows them) | `api.NewClient` |

Set the credentials in code with one call of package `authentication` per kind of auth. Each returns an `AuthOptions` for `ClientOptions.Auth`, and you can change the value before you pass it:

| Call | Sends | Use it for |
|---|---|---|
| `authentication.Password(tenant, user, password)` | A token that the client gets for the credentials, and renews | Most programs |
| `authentication.Basic(tenant, user, password)` | `Authorization: Basic` on every request, with no token request | Tests, and tenants that allow Basic auth |
| `authentication.Bearer(token)` | `Authorization: Bearer` with a fixed token | A token you already have |
| `authentication.Certificate(certFile, keyFile)` | A token that the client gets with a device certificate (a path or PEM content) | Devices |
| `authentication.FromTokenSource(ts)` | A bearer token from your `TokenSource`, renewed by it | OAuth2, see [oauth2-client-credentials](https://github.com/reubenmiller/go-c8y/tree/v2/examples/oauth2-client-credentials) |

`Password` and `Basic` look alike: `Basic` never asks for a token, `Password` does. For a two-factor login, see [tfa-login](https://github.com/reubenmiller/go-c8y/tree/v2/examples/tfa-login).

When `AuthOptions` holds a token and also a username and password, the client sends the token. It signs in with the password only when the token has expired, when a request with it gets a 401, or when the realtime client reconnects after a lost connection. Set `DisableAutoLogin` to stop the client from ever signing in by itself.

A username of the form `tenant/user` is split, and the tenant claim of a token takes precedence over `C8Y_TENANT`. The variable names are not exported; a test keeps this table and the code in step.

Other client settings are fields of `ClientOptions`: `UserAgent` (default `go-c8y/<version> (<go version>; <os>/<arch>)`), `Retry` (default: 3 retries, 2 s to 30 s between them, no circuit breaker; POST and PATCH are retried only on 429 and on 503 with `Retry-After`, unless `RetryOptions.RetryNonIdempotent` is set) and `Timeout` (default: none, so set a context deadline for a limit on the whole call). Bulk requests (`CreateBulk`, `UpdateBulk`, `Measurements.CreateMany`) follow the POST rule; a response with a `bulkRequest` error is never sent again, and a bulk registration (a multipart request) is sent once. With the default count, a refused connection and an unknown host are not retried: the call fails at once with the dial error. Set `Count` above 0 (3 too) to retry them, for example while a local platform starts. A field of `RetryOptions` which is 0 keeps its default (`RetryOptions{}` retries like no options). `RetryOptions{Count: api.RetryNone}` turns retries off (see below), and `RetryOptions.RetryAfterMax` (default 2 minutes, negative for no cap) is the longest `Retry-After` the client waits for. See "Retry and Idempotency" in [API_DESIGN.md](./docs/API_DESIGN.md).

To send every request once, for example when your code does its own retries:

```go
client, err := api.NewClient(api.ClientOptions{
	Retry: &api.RetryOptions{Count: api.RetryNone},
})
```

## Errors

Check errors with `errors.Is` against the sentinels in the `api` package, or with the helpers. The HTTP status is available for every error response, also when the body is not JSON.

```go
result := client.Alarms.Get(ctx, "12345", alarms.GetOptions{})
if errors.Is(result.Err, api.ErrNotFound) { // or api.IsNotFound(result.Err)
	// no such alarm; also true for Result.First() on an empty collection
}
if api.IsUnauthorized(result.Err) || api.IsForbidden(result.Err) || api.IsConflict(result.Err) {
	// ...
}
if code, ok := api.StatusCode(result.Err); ok {
	fmt.Println("HTTP status:", code)
}
```

What to call to find out what went wrong:

| Question | Check |
|---|---|
| Does it not exist? | `api.IsNotFound(err)` |
| Already exists, or a constraint is broken? | `api.IsConflict(err)` |
| Bad credentials, or no permission? | `api.IsUnauthorized(err)`, `api.IsForbidden(err)` |
| Too many requests? | `api.IsRateLimited(err)`; `Error.RetryAfter()` returns `(wait, ok)`: how long to wait, and false when the response has no usable `Retry-After` header |
| Did the server fail? | `api.IsServerError(err)` (5xx) |
| Did it time out? | `api.IsTimeout(err)` (context deadline, network timeout, 408, 504) |
| Might it work if I wait? | `api.IsTemporary(err)` (timeouts, 429, 5xx, connection failures; never a canceled context) |
| Is sending the same request again safe? | `result.Retryable`: `IsTemporary` and the request is idempotent (GET, PUT, DELETE) or the server did not process it (429, 503 with `Retry-After`, open circuit, refused connection). A POST or PATCH which failed with a 5xx or a timeout is not `Retryable`: look the resource up first (`GetOrCreate`) |
| Was an id empty? | `errors.Is(err, api.ErrEmptyID)`: the call failed before any request was sent |
| Did a lookup of a name or reference fail? | `api.IsLookupError(err)` is true for any failure while the reference was resolved (a 401, a 500, a timeout or no match). Use `api.NameNotFound(err)` for "no match" |
| Did a reference match more than one resource? | `api.IsAmbiguous(err)` |

An error is an `*api.Error`; `errors.As` finds it as `*api.Error` or as `api.Error`. For an error response `Code` is the HTTP status and `Method()`, `Path()`, `Header(key)` and `RetryAfter()` describe the request which failed. When no response was received (connection refused, timeout) `Code` is 0 and `errors.Unwrap` gives the cause. The text is for people, for example `GET /inventory/managedObjects/1: [404] inventory/notFound: No managedObject for id '1'!`; do not match it.

See "Error Handling" in [API_DESIGN.md](./docs/API_DESIGN.md) for details.

## Logging

The SDK logs with `log/slog`. Give the client its own logger with `ClientOptions.Logger`; without one the default logger (`slog.Default()`, read when a message is logged) is used. Everything a client creates logs to it: the HTTP layer, the realtime and Notification 2.0 clients, the dry run output and the services.

```go
client, err := api.NewClient(api.ClientOptions{
	BaseURL: "https://example.cumulocity.com",
	Logger:  slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})),
	Debug:   true, // log every request, response and retry at debug level (credentials are redacted unless ShowSensitive is set)
})
if err != nil {
	return err
}
defer client.Close()
```

`Debug` writes the records `request`, `response` and `retry` to the logger at debug level, with the attributes `method`, `path`, `status`, `duration`, `attempt` and `request_id` and the headers and the body in groups; the handler must accept `slog.LevelDebug` to print them. With `Debug` and no `Logger` the records go to standard error as text. Protocol traces (the realtime frames, token handling) are logged at debug level; connection state and failures at info level and above. A normal close of a stream or a client is logged at debug level, and so is a dry run. Log messages are constant; the values are attributes, and a duration attribute is duration text. [docs/OBSERVABILITY.md](./docs/OBSERVABILITY.md) lists the records of the websocket clients. The warning about credentials sent over plain HTTP is logged once per client. Set `C8Y_LOGGER_HIDE_SENSITIVE=false` to show sensitive values in the debug output. `microservice.Options.Logger` does the same for microservices.

## Pagination

`List` returns one page. `ListAll` returns an iterator which fetches the next page when needed. The page size, the maximum number of items, the paging strategy and the number of parallel page requests are set with the embedded `PaginationOptions`:

```go
opts := managedobjects.ListOptions{
	Type:              "c8y_Device",
	PaginationOptions: pagination.PaginationOptions{PageSize: 100, MaxItems: 1000},
}
for mo, err := range client.ManagedObjects.ListAll(ctx, opts).Items() {
	if err != nil {
		return err // a failed page request ends the iteration
	}
	fmt.Println(mo.ID(), mo.Name())
}
```

`pipeline` has helpers to filter, batch and process the items with bounded concurrency.

## Dry run

`api.WithDryRun` builds and reports a request without sending it. The request is kept in `result.Request`, or passed to a handler:

```go
package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
)

func main() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		panic(err)
	}

	ctx := api.WithDryRun(context.Background(), true)
	ctx = api.WithDryRunHandler(ctx, func(req *http.Request) {
		fmt.Println(req.Method, req.URL.Path)
	})

	result := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "sensor-01"})
	fmt.Println("error:", result.Err)
}
```

Dry run also applies to realtime, Notification 2.0 and remote access: nothing connects, and the websocket upgrade request is reported the same way.

## Request hooks, progress and raw requests

`api.WithRequestHook` runs a function on the final `*http.Request` of every call made with the context. `api.WithUploadProgress` and `api.WithDownloadProgress` report the bytes transferred, and the `Progress` field of the upload options (`binaries.CreateOptions`, `core.UploadFileOptions`) reports the file bytes of a typed upload. `Client.Request` calls an endpoint which has no typed method and returns an `op.Result[jsondoc.JSONDoc]`:

```go
ctx = api.WithRequestHook(ctx, func(req *http.Request) error {
	req.Header.Set("X-Trace", "abc")
	return nil
})
result := client.Request(ctx, api.RequestOptions{Method: http.MethodGet, Path: "/inventory/managedObjects/12345"})
if result.Err != nil {
	return result.Err
}
```

A body which is too large to buffer is streamed with `RequestOptions.Output`: a successful (below 400) response body is copied to the writer as it is read, `Result.Response` stays empty, and an error response is still buffered, so the error keeps its message:

```go
f, err := os.Create("firmware.bin")
if err != nil {
	return err
}
defer f.Close()
result := client.Request(ctx, api.RequestOptions{
	Method: http.MethodGet,
	Path:   "/inventory/binaries/" + id,
	Accept: "application/octet-stream",
	Output: f,
})
if result.Err != nil {
	return result.Err
}
```

There is no way to reach the HTTP library of the client: use `Middleware` (a `RoundTripper` wrapper), the `RequestOptions` hooks and `RequestOptions.Output` instead.

## Realtime, Notification 2.0 and remote access

`SubscribeStream` on alarms, events, measurements, operations and managed objects connects to the realtime API and returns a typed stream. Notification 2.0 has its own service (`client.Notification2`) for subscriptions and tokens, and a stream for consuming them. Remote access is the REST API for the configurations (`client.RemoteAccess.Configurations`) plus the websocket proxy in `pkg/remoteaccess`:

```go
result := client.Alarms.SubscribeStream(ctx, "12345", alarms.SubscribeStreamOptions{}) // a device id
if result.Err != nil {
	return result.Err
}
stream := result.Data
defer stream.Close()
for message, err := range stream.Items() {
	if err != nil {
		return err
	}
	fmt.Println(message.Action, message.Data.Text())
}
```

`SubscribeStream` returns when the platform has acknowledged the subscription, so an event created after it returned reaches the stream. It fails with `realtime.ErrSubscriptionRejected` (`Retryable` false) when the id does not exist, and with `Retryable` true when the platform gave no answer within 10 seconds. The recipe for a device agent (subscribe, list what is pending once, read the stream, list again after a reconnect) is in [docs/OBSERVABILITY.md](./docs/OBSERVABILITY.md).

Streams are `stream.Stream[T]` (package `pkg/c8y/stream`; the Notification 2.0 stream embeds it and adds `AcknowledgeMessage`), and `Items` is the one way to read them. The options are given when subscribing and apply to `Items` and `Documents`: `alarms.SubscribeStreamOptions{Actions: []string{stream.ActionCreate}, MaxMessages: 10}` (the actions are `stream.ActionCreate`, `stream.ActionUpdate` and `stream.ActionDelete`) keeps the CREATE messages and ends after ten. For a time limit use `context.WithTimeout`. `client.Realtime().SubscribeStream(ctx, patterns, realtime.SubscribeStreamOptions{})` merges several channel patterns into one stream, and `client.Notification2.SubscribeStream(ctx, notification2.SubscribeStreamOptions{ClientOptions: ...})` takes the client options and the stream options in one struct.

A stream ends in one of three ways, and `Items` tells which: `stream.Close()` ends it without an error, a cancelled context yields the error of the context once, and a client which stopped for good (for example a rejected handshake after a lost connection) yields the client's error once (`errors.Is(err, realtime.ErrHandshakeFailed)`), which `stream.Err()` returns too. `Close` never waits for the consumer, is safe to call twice and from any goroutine, and closing one stream does not end another stream on the same channel. The Notification 2.0 client reconnects with a back-off after a network error, a timeout or a 5xx, but it stops when the platform rejects the subscription (a websocket upgrade answered with a 4xx status, or a token request that fails with one): `Items` then yields an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true. Create the subscription again and use a new client. To stream a client that you created yourself, call `notification2.StreamClient(ctx, client, stream.Options{})` of `pkg/c8y/api/notification2` before you connect the client, so that no message which the platform sends at connect is lost. A deleted subscription is not such a rejection: the socket stays open and goes quiet, and a token request for its name still answers 200, so a stream does not end when its subscription is deleted (live check of Notification 2.0, see the "Deleted subscriptions and expired tokens" section of the [api/notification2 package doc](./pkg/c8y/api/notification2/doc.go)). The SDK does not handle signals: end a stream with your own context (`signal.NotifyContext`) or with `Close`. The realtime client reconnects by itself after a lost connection and restores the subscriptions, but messages that the server publishes meanwhile are lost.

For a long-running consumer in a microservice use `microservice.SubscribeNotifications` (package `github.com/reubenmiller/go-c8y/v2/pkg/microservice`) and not a bare stream. It reconnects with a fresh token and a back-off, creates the subscription again when `NotificationOptions.Subscription` is set, and acknowledges a message after the handler returns nil. A multi-tenant service starts one call per tenant in `WatchSubscriptions`. A service with one tenant (`C8Y_MICROSERVICE_ISOLATION=PER_TENANT`) gets its tenant from `C8Y_TENANT`, `C8Y_USER` and `C8Y_PASSWORD`; after `Bootstrap`, `GetServiceUser("")` returns its one service user, and the `Tenant` of that user is the tenant to pass.

All three use the TLS, proxy and authentication settings of the client. To give the websocket connections other settings than the HTTP requests, set `ClientOptions.Websocket` (`api.WebsocketOptions`: `InsecureSkipVerify`, `Proxy`, `HandshakeTimeout`, `IgnoreDryRun`), pass the options for one connection to `Client.DialWebsocketWith`, or give one websocket client its own connector with `client.WebsocketConnector(opts)` (for example `client.Realtime().SetConnector(...)`). The setting is called `InsecureSkipVerify` everywhere.

## MQTT

`pkg/c8y/mqtt` connects to Core MQTT (port 8883) or, with `Endpoint: mqtt.Service`, to the MQTT Service (port 9883). `pkg/c8y/smartrest` writes and reads the SmartREST rows. The API client does not import either package, so only programs which use them compile the MQTT libraries.

```go
conn, err := mqtt.Connect(ctx, client, mqtt.Options{ClientID: "device01"})
if err != nil {
	return err
}
defer conn.Close()

// s/e has the rows which the platform could not process
replies := conn.Subscribe(ctx, smartrest.TopicErrors)
if err := replies.Err(); err != nil {
	return err
}
if err := conn.Publish(ctx, smartrest.Message(smartrest.Temperature(25.5))); err != nil {
	return err
}
```

The login is the username and password of the client. A device uses `mqtt.Password("device_<id>", password)` or a device certificate (`mqtt.CertificateFiles`). A client which has only a token cannot connect: the platform accepts no token over MQTT. Connect one client at a time per client ID and endpoint. The package documentation has complete programs, also a loop for programs which have to run for a long time.

## Features

- MQTT and SmartREST for devices: `pkg/c8y/mqtt` and `pkg/c8y/smartrest`
- Typed services for the Cumulocity core API, checked against the published OpenAPI spec in CI: inventory (managed objects, devices, groups, child references; `GetOrCreate` for devices, agents, groups and device profiles), alarms, events, measurements, operations (with `Wait` for a status) and bulk operations, `Count` for events, measurements and operations, binaries, identity, audit records, retention rules
- Device and software management: device registration, certificate enrollment, the repository (software, firmware and configuration, with versions and patches), device profiles, Device Data Hub, data broker, digital twin (DTM) and data preparation
- Platform administration: tenants and tenant options, applications and application versions, microservices, UI plugins, users, groups, roles and inventory roles, login options, trusted certificates and the certificate authority, feature toggles, usage statistics
- `op.Result[T]` results with metadata, an iterator for every `ListAll`, and `errors.Is` support with `api.IsNotFound`, `api.IsConflict` and other helpers
- JSON documents with both typed accessors and raw access
- References are plain strings: an ID, or a resolver form (`name:`, `ext:`, `query:`) built with `managedobjects.ByName`, `ByExternalID` and the other `By*` functions. A `name:` or `query:` reference which matches more than one object of the inventory (or the repository) fails with `api.IsAmbiguous(err)` and the ids of the first two matches; set `ClientOptions.NameLookup` (or `api.WithNameLookup` for one call) to `api.NameLookupFirstMatch` to take the first match of a name (a query is always strict). An `ext:` reference of an agent, a group, a software item and so on fails with `api.ErrWrongKind` when the external id belongs to an object of another kind. `ResolveID` for managed objects, users, tenants, binaries, user groups and the repository
- Bulk managed object create and update, with partial-failure reporting and recovery, and `pipeline` helpers for streams of items
- Realtime, Notification 2.0 and Cloud Remote Access over websockets, with a shared dialer, authentication and dry run
- Authentication: basic, token, OAuth2 and SSO (browser and device flow), TFA callbacks, certificate login (RSA over HTTPS, or mTLS on port 8443) and enabling certificate authentication for users
- Multi-tenant microservices: subscription watching, per-tenant settings, Notification 2.0, and caller validation
- Context options for dry run, deferred execution, request approval, extra headers, extra query parameters, tenant selection and processing mode
- Request hooks, upload and download progress, HTTP middleware, `Client.Request` for endpoints without a typed method, and a file-backed response cache
- An in-process fake server (`internal/pkg/fakeserver`) for offline tests: see [OFFLINE_TESTING.md](./docs/OFFLINE_TESTING.md)

## API stability

v2 follows [semantic versioning](https://semver.org). From `v2.0.0` on, exported identifiers in this module are not removed or changed incompatibly within the v2 major version. Packages under `internal/` are not part of the API. CI runs an API compatibility check against the latest v2 tag on every pull request.

Releases before `v2.0.0` (pseudo-versions and pre-releases) may still change.

The v1 module (`github.com/reubenmiller/go-c8y`, `v0.x` tags) is a separate module. See the [CHANGELOG](./CHANGELOG.md) for migration notes.

## Documentation

- [API_DESIGN.md](./docs/API_DESIGN.md): API architecture and usage patterns
- [V2.md](./docs/V2.md): feature overview
- [MICROSERVICE_TENANT_CONTEXT.md](./docs/MICROSERVICE_TENANT_CONTEXT.md): multi-tenant microservices
- [GROUP_TREES.md](./docs/GROUP_TREES.md): device groups, subgroups and devices, and a program which reads the devices below a group
- [MICROSERVICE_LOCAL.md](./docs/MICROSERVICE_LOCAL.md): run a microservice on your machine, with the fake server or a real tenant
- [DEFERRED_EXECUTION.md](./docs/DEFERRED_EXECUTION.md): confirmation prompts before a request runs
- [DEVICE_RESOLVER_PATTERN.md](./docs/DEVICE_RESOLVER_PATTERN.md): device resolution
- [REQUEST_INSPECTION.md](./docs/REQUEST_INSPECTION.md): request debugging and redaction
- [IMPLEMENTATION_PATTERNS.md](./docs/maintainers/IMPLEMENTATION_PATTERNS.md): pipelines, upsert, and retry
- [TESTING.md](./docs/TESTING.md): testing code that uses the SDK, with no tenant
- [OBSERVABILITY.md](./docs/OBSERVABILITY.md): timing and labeling requests, and trace headers
- [OFFLINE_TESTING.md](./docs/OFFLINE_TESTING.md): testing the SDK itself against the fake server (for contributors)
- [docs/maintainers](./docs/maintainers): documents for SDK maintainers (the stabilization review, the code generator, the fake server coverage, implementation patterns)

## Examples

Every public package has a package comment, and every exported identifier has a doc comment (a test fails otherwise). Every service package has a package comment with a usage snippet (see [pkg.go.dev](https://pkg.go.dev/github.com/reubenmiller/go-c8y/v2/pkg/c8y/api)). Each `Example` function creates its client with `api.NewClientFromEnvironment` (or `api.NewClient`, for the dry-run and authentication examples), checks the error and closes the client, so its whole body can be copied into a program. An example which needs a server has no `// Output:` comment, so `go test` compiles it and does not run it; a test of the package (`TestExample...`) runs it offline against the in-process fake server and checks what it prints:

- [managed objects](./pkg/c8y/api/inventory/managedobjects/example_test.go): create, get, `ListAll`, `ResolveID`
- [alarms](./pkg/c8y/api/alarms/example_test.go), [events](./pkg/c8y/api/events/example_test.go), [measurements](./pkg/c8y/api/measurements/example_test.go), [operations](./pkg/c8y/api/operations/example_test.go)
- [software item and version](./pkg/c8y/api/repository/software/example_test.go)
- [applications](./pkg/c8y/api/applications/example_test.go)
- [users and `ResolveID` with a wildcard](./pkg/c8y/api/users/example_test.go)
- [devices](./pkg/c8y/api/devices/example_test.go) (`GetOrCreate`, `Find`), [device groups](./pkg/c8y/api/devicegroups/example_test.go), [identity](./pkg/c8y/api/identity/example_test.go) and [device registration](./pkg/c8y/api/devices/registration/example_test.go)
- [binaries](./pkg/c8y/api/binaries/example_test.go): upload from a reader, download, list and delete
- [tenant options](./pkg/c8y/api/tenants/tenantoptions/example_test.go), [user groups](./pkg/c8y/api/usergroups/example_test.go) and [microservices](./pkg/c8y/api/microservices/example_test.go)
- [Notification 2.0 subscriptions and tokens](./pkg/c8y/api/notification2/example_test.go) and [remote access configurations](./pkg/c8y/api/remoteaccess/configurations/example_test.go)
- [pagination](./pkg/c8y/api/pagination/example_test.go)
- [errors and dry run](./pkg/c8y/api/example_errors_dryrun_test.go)
- [request hook and upload progress](./pkg/c8y/api/example_request_hook_test.go)
- [realtime under dry run](./pkg/c8y/api/example_websocket_test.go)
- [authentication](./pkg/c8y/api/example_oauth2_test.go)

Complete programs are under the [examples](https://github.com/reubenmiller/go-c8y/tree/v2/examples) folder of the repository. Ten examples have their own `go.mod`, and their links below point to GitHub. These examples are in the repository, not in the module download, so the module zip and `go doc` do not have them. Clone the repository to read or run them. Start with the first three:

- [create-measurement](https://github.com/reubenmiller/go-c8y/tree/v2/examples/create-measurement): send one measurement for a device (an id or a `name:` reference), with `-dry-run`
- [list-devices-by-query](https://github.com/reubenmiller/go-c8y/tree/v2/examples/list-devices-by-query): list the devices which match an inventory query with `ListAll`
- [device-agent](https://github.com/reubenmiller/go-c8y/tree/v2/examples/device-agent): receive the operations of a device with `SubscribeStream` and report `EXECUTING`, then `SUCCESSFUL` or `FAILED` (the caller side is `client.Operations.Wait`); it also lists the pending operations again after a reconnect
- [client-quickstart](./examples/client-quickstart): a tour of lists, iterators, a concurrent pipeline and a binary upload
- [realtime-client-simple](./examples/realtime-client-simple) and [notification2-client-cli](./examples/notification2-client-cli): realtime and Notification 2.0 streams
- [dry-run](./examples/dry-run), [pipeline](./examples/pipeline), [cached-client](./examples/cached-client) and [measurement-series](./examples/measurement-series): one feature each
- [alarms-cli](https://github.com/reubenmiller/go-c8y/tree/v2/examples/alarms-cli): a [cobra](https://github.com/spf13/cobra) CLI whose flags come from the SDK option structs
- [certificate-login](./examples/certificate-login), [cli-login-preference](https://github.com/reubenmiller/go-c8y/tree/v2/examples/cli-login-preference) and [device-enrollment](https://github.com/reubenmiller/go-c8y/tree/v2/examples/device-enrollment): login and enrollment
- [oauth2-client-credentials](https://github.com/reubenmiller/go-c8y/tree/v2/examples/oauth2-client-credentials) and [tfa-login](https://github.com/reubenmiller/go-c8y/tree/v2/examples/tfa-login): an OAuth2 token source, and a login with a TOTP code
- [software-uploader](https://github.com/reubenmiller/go-c8y/tree/v2/examples/software-uploader) and [tenant-sync](https://github.com/reubenmiller/go-c8y/tree/v2/examples/tenant-sync): larger tools
- [microservice](./examples/microservice): three microservices, one of which ([notification2-microservice](./examples/microservice/notification2-microservice)) consumes Notification 2.0 with a `TypeFilter`

An example with its own `go.mod` points at this checkout with a `replace` directive; `task check-examples` builds all of them and checks that their `go.mod` and `go.sum` are tidy (CI runs it).

## Development

### Running the tests

To run the tests you will need to install [go-task](https://taskfile.dev/installation/), or use the dev container which includes go-task.

1. Create a dotenv file `.env` to the root folder and add your Cumulocity credentials to use for the tests

    ```sh
    C8Y_HOST=https://cumulocity.com
    C8Y_TENANT=mycompany
    C8Y_USER=username
    C8Y_PASSWORD=password
    ```

2. Execute the tests

    ```sh
    task test
    ```
