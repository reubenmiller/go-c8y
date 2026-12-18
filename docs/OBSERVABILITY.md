# Observability

This page shows how to time requests, label them, and pass a trace header. It uses the standard library only. The SDK has no OpenTelemetry dependency.

## Name a request by its template

A `Middleware` wraps the HTTP transport of the client. It sees every request. `api.RequestTemplateFromContext(req.Context())` gives the method and the path template of the SDK request, for example `GET /alarm/alarms/{id}`. The path holds the placeholders, not the ids of one call, so it is a safe label for a metric: the number of different values is small.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
)

// timeRequests logs how long each request took, labeled with its template.
func timeRequests(logger *slog.Logger) api.Middleware {
	return func(next http.RoundTripper) http.RoundTripper {
		return api.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			start := time.Now()
			resp, err := next.RoundTrip(req)

			// A request that did not come from the SDK has no template.
			tpl, _ := api.RequestTemplateFromContext(req.Context())
			status := 0
			if resp != nil {
				status = resp.StatusCode
			}
			logger.Info("request", "method", tpl.Method, "path", tpl.Path,
				"status", status, "duration", time.Since(start).Round(time.Millisecond), "error", err)
			return resp, err
		})
	}
}

func main() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"12","text":"hot"}`))
	}))
	defer srv.Close()

	client, err := api.NewClient(api.ClientOptions{
		BaseURL:    srv.URL,
		Auth:       authentication.Basic("t12345", "alice", "secret"),
		Middleware: []api.Middleware{timeRequests(slog.Default())},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	result := client.Alarms.Get(context.Background(), "12", alarms.GetOptions{})
	fmt.Println(result.Err)
}
```

The template of this call is `GET /alarm/alarms/{id}`, not `GET /alarm/alarms/12`.

A request of `Client.Request` has the path of `RequestOptions.Path`, without the query. The token request of a login has a template too (`POST /tenant/oauth/token`). A context that no SDK request carries returns `false`.

## The debug records

With `ClientOptions.Debug` set, the client logs three records through its `Logger` at `slog.LevelDebug`. Their attributes are the same on every call, so a log pipeline can index them.

| Record | Attributes |
|---|---|
| `request` | `method`, `path`, `host`, `proto`, `attempt`, `request_id` (when present), the request headers and `body` |
| `response` | `method`, `path`, `status`, `duration`, `attempt`, `request_id` (when present), `proto`, `received_at`, the response headers and `body` |
| `retry` | `method`, `path`, `status`, `attempt`, `wait` |

Headers with credentials are redacted unless you ask for them, see [REQUEST_INSPECTION.md](./REQUEST_INSPECTION.md).

## The log records of the websocket clients

The realtime client, the Notification 2.0 client, `pkg/microservice` and `pkg/remoteaccess` log through the logger of the client (`ClientOptions.Logger`). Every message is a constant string. The values are attributes, so a log pipeline can count a message and index its attributes. An attribute that holds a duration is written as duration text, for example `"retryIn":"1s"` in a JSON handler and `retryIn=1s` in a text handler. `time.ParseDuration` reads it back. The same holds for `duration` and `wait` of the debug records above.

| Message | Level | Attributes | Client |
|---|---|---|---|
| `Retrying` | Info (realtime), Warn (Notification 2.0) | `retryIn` | both |
| `Establishing connection` | Debug | `url` | both |
| `Subscribing` | Debug | `subscription` | Notification 2.0 |
| `Subscribing to pattern` | Debug | `value` | realtime |
| `Notification subscription failed, retrying` | Warn | `tenant`, `err`, `retryIn` | microservice |
| `Notification subscription rejected, creating it again` | Warn | `tenant`, `err`, `retryIn` | microservice |
| `Proxying traffic` | Info | `remote`, `via`, `client` | remote access |
| `DRY RUN`, `DRY RUN headers`, `DRY RUN subscribe` | Debug | see [REQUEST_INSPECTION.md](./REQUEST_INSPECTION.md) | all |

A normal close is quiet. Closing a stream, closing a client or canceling the context of a stream logs nothing above Debug: `ws ReadJSON`, `Connection has been closed by the client`, `Context cancelled, unsubscribing`, `Context cancelled before subscription completed`, `Successfully disconnected with server`, `websocket error` (after the client was closed), `Channel has been closed`, `Worker is shutting down` and `unsubscribing`. A lost connection is still logged at Info or above. The records are:

- `ws ReadJSON` with the error (the read which found the connection lost);
- `Handling connection error. You need to reconnect`;
- `Failed to send JSON message` with the error (Info; a write on a connection that is already lost, for example a ping or a subscribe sent while the connection drops. It is kept at Info because go-c8y-cli v2.59.0 prints it and maps it in `pkg/cmdutil/wslog.go`);
- `Retrying` with `retryIn`, before each new attempt.

A dry run logs at Debug only, with or without a dry-run handler. To see the requests of a dry run, register a handler with `api.WithDryRunHandler`, read `Result.Request`, or use a logger at Debug level.

## See the retries

A retry is logged at Debug, not at Info, so a default logger shows nothing when the client sends a request again. Each retry is one `retry` record with the `attempt` which failed (1 for the first send), the `status` it got and the `wait` before the next attempt. The `wait` is the `Retry-After` of a 429 or 503 when the response has one, and the backoff of the client otherwise. To see them, set `Debug` and give the logger a handler which accepts `slog.LevelDebug`:

```go
client, err := api.NewClient(api.ClientOptions{
	BaseURL: "https://example.cumulocity.com",
	Logger:  slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})),
	Debug:   true,
})
if err != nil {
	return err
}
defer client.Close()
```

A request which fails once with a 503 and then works logs this (the time and the other records are left out):

```text
level=DEBUG msg=retry method=GET path=/alarm/alarms status=503 attempt=1 wait=2s
```

Without `Debug` the client logs no retry, but `Result.Attempts` says how often a request was sent: more than 1 means it was retried. `RetryOptions{Count: api.RetryNone}` sends every request once, so no `retry` record appears.

A refused connection or an unknown host is not retried with the default options, so a call against a host which is down fails at once with the dial error (`dial tcp 127.0.0.1:8080: connect: connection refused`), `Result.Attempts` is 1 and `Result.Retryable` is true. To wait for a platform which is starting, set an explicit count, for example `RetryOptions{Count: 10, WaitMin: time.Second, WaitMax: 5 * time.Second}`: each retry then logs a `retry` record. A reset connection or a dial timeout keeps the default retries.

When the context of a call ends while the client waits before a retry (a deadline on a server which is down), the error keeps the failure which caused the retry: `context deadline exceeded (last attempt: dial tcp 127.0.0.1:8080: connect: connection refused)`. `errors.Is` matches `context.DeadlineExceeded` and the cause, so a log line can tell a slow server from a dead one.

## See the state of a websocket connection

The realtime client and the Notification 2.0 client report the state of their connection to a callback. Both use one type, `stream.State`, so one handler serves both. The realtime client takes it in `ClientOptions.OnStateChange` or with `SetOnStateChange` on the client that `client.Realtime()` returns. The Notification 2.0 client takes it in `ConnectionOptions.OnStateChange` (`microservice.NotificationOptions.OnStateChange` adds the tenant).

| State | Meaning |
|---|---|
| `StateConnected` | The websocket is open. The realtime client reports it after the handshake, and after a reconnect once the server answered the channels that were active again. |
| `StateReconnecting` | The connection dropped and the client will try again. The error is the cause. |
| `StateRejected` | The client stopped for good and the error says why: the platform rejected the subscription (Notification 2.0), the handshake or the upgrade of a reconnect (realtime, `realtime.ErrHandshakeFailed`, with the HTTP status and the platform message in the text), or advised not to reconnect (`realtime.ErrServerNoReconnect`). |
| `StateClosed` | The caller closed the client. Not reported after a rejection. |

The calls are serialized and in order. The realtime client runs them in a goroutine of its own, so a callback may call `Close`. Return quickly, because the next call waits for it.

The platform does not replay the events it published while the client reconnected. To catch up, list what you need on `StateConnected` after `StateReconnecting`. The realtime client reports `StateConnected` after the new subscriptions are active, so an event created after that list reaches the stream.

```go
package main

import (
	"context"
	"log"
	"log/slog"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

func main() {
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: "https://example.cumulocity.com",
		Auth:    authentication.Basic("t12345", "alice", "secret"),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	reconnected := false
	rt := client.Realtime()
	rt.SetOnStateChange(func(state stream.State, err error) {
		switch state {
		case stream.StateReconnecting:
			reconnected = true
			slog.Warn("realtime connection lost", "err", err)
		case stream.StateConnected:
			if reconnected {
				slog.Info("realtime connection restored: list what was missed now")
			}
		case stream.StateRejected:
			slog.Error("realtime client stopped", "err", err)
		}
	})

	if err := rt.ConnectContext(context.Background()); err != nil {
		log.Print(err)
	}
}
```

## Receive the operations of a device without missing one

`SubscribeStream` returns when the platform has acknowledged the subscription, so an operation created after it returned reaches the stream. A device agent needs three steps, in this order:

1. Subscribe. The call fails at once with `realtime.ErrSubscriptionRejected` when the device id does not exist, and with `Retryable` true when the platform did not answer within 10 seconds.
2. List the operations which are pending now, once. They were created before the subscription was active.
3. Read the stream. On `StateConnected` after `StateReconnecting`, list the pending operations again, because the platform does not replay what it published while the client reconnected. Keep the state callback short: start the list in a goroutine.

An operation can arrive twice (listed and streamed), so keep the ids you handled. The program `examples/device-agent` follows this recipe in full: it sets a flag on `StateReconnecting` and lists again in a goroutine on the next `StateConnected`, and it keeps the set of handled ids.

When the subscription is rejected (`realtime.ErrSubscriptionRejected`), the device id no longer exists. Check with `Get` and `api.IsNotFound`, register the device again (`Devices.GetOrCreate` with an `ext:` reference), and subscribe again with the new id:

```go
// device is the id which the subscription rejected
if got := client.Devices.Get(ctx, device, devices.GetOptions{}); api.IsNotFound(got.Err) {
	registered := client.Devices.GetOrCreate(ctx, "ext:c8y_Serial:my-device-001", devices.CreateOptions{Name: "my-device-001"})
	if registered.Err != nil {
		return registered.Err
	}
	device = registered.Data.ID()
	// subscribe again, list the pending operations again, and read the stream
}
```

To stop on Ctrl-C, take the context from `signal.NotifyContext`, range over `Items` of the stream, and treat `context.Canceled` as a clean stop. Send the final reports with `context.WithoutCancel(ctx)` and a timeout, so the report of the operation in progress is not canceled with the rest. Do not start a goroutine that closes the stream: canceling the context ends `Items` and `defer stream.Close()` releases it.

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
defer stop()

subscription := client.Operations.SubscribeStream(ctx, device, operations.SubscribeStreamOptions{})
if subscription.Err != nil {
	return subscription.Err
}
defer subscription.Data.Close()

for message, err := range subscription.Data.Items() {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			break // Ctrl-C: a clean stop
		}
		return err
	}
	_ = message // handle it
}

// final reports: the context of the run is canceled, so use one of its own
reportCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
defer cancel()
_ = reportCtx
```

```go
package main

import (
	"context"
	"log"
	"sync"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

func main() {
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: "https://example.cumulocity.com",
		Auth:    authentication.Basic("t12345", "alice", "secret"),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()
	device := "12345"

	// an operation can arrive twice (listed and streamed): handle it once
	var mu sync.Mutex
	handled := map[string]bool{}
	handle := func(id string) {
		mu.Lock()
		defer mu.Unlock()
		if !handled[id] {
			handled[id] = true
			log.Printf("handle %s", id)
		}
	}
	listPending := func() {
		pending := client.Operations.ListAll(ctx, operations.ListOptions{DeviceID: device, Status: types.OperationStatusPending})
		for operation, err := range pending.Items() {
			if err != nil {
				log.Print(err)
				return
			}
			handle(operation.ID())
		}
	}

	// 3. after a reconnect, list again: the platform does not replay events
	reconnected := false
	client.Realtime().SetOnStateChange(func(state stream.State, _ error) {
		switch state {
		case stream.StateReconnecting:
			reconnected = true
		case stream.StateConnected:
			if reconnected {
				go listPending()
			}
		}
	})

	// 1. subscribe: it returns when the subscription is active
	subscription := client.Operations.SubscribeStream(ctx, device, operations.SubscribeStreamOptions{})
	if subscription.Err != nil {
		log.Fatal(subscription.Err)
	}
	defer subscription.Data.Close()

	// 2. list what is pending now, once
	listPending()

	// read the stream
	for message, err := range subscription.Data.Items() {
		if err != nil {
			log.Fatal(err)
		}
		handle(message.Data.ID())
	}
}
```

## Subscribe to a group

A Notification 2.0 subscription of the context `mo` on a device group delivers different items per API. These facts come from a live check (run [50282116952](https://github.com/reubenmiller/go-c8y/actions/runs/50282116952), 2026-12-18) with a group G, a subgroup S, a device D in S and a device E directly in G. Each of G, S, E and D got an alarm, an event, a measurement, an update and an operation.

| API | Items that arrived, by source |
|---|---|
| `alarmsWithChildren` | G, S, E and D, one each |
| `eventsWithChildren` | G, S, E and D, one each |
| `alarms` | G only |
| `events` | G only |
| `measurements` | G only (there is no variant with children) |
| `managedobjects` | G only |
| `operations` | nothing, for G, S, E or D |

So only the two `WithChildren` APIs reach the whole tree, including the nested subgroup and its device. For measurements, and for the other APIs when you need more than the group itself, create one subscription per device (a token of one name consumes all subscriptions of that name), or create a subscription of the context `tenant` and keep the messages whose source is a member of the group. `notification2.DescriptionSource` reads the source id of a message from its `Description`:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
)

func main() {
	ctx := context.Background()
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: "https://example.cumulocity.com",
		Auth:    authentication.Basic("t12345", "alice", "secret"),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	// The alarms of the group and of everything below it.
	created := client.Notification2.Create(ctx, notification2.CreateOptions{
		Context:            "mo",
		Subscription:       "group-alarms",
		Source:             "12345", // the id of the group
		SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarmsWithChildren"}},
	})
	if created.Err != nil {
		log.Fatal(created.Err)
	}

	res := client.Notification2.SubscribeStream(ctx, notification2.SubscribeStreamOptions{ClientOptions: notification2.ClientOptions{
		Consumer: "group-consumer",
		Options:  notification2.CreateTokenOptions{Subscription: "group-alarms"},
	}})
	if res.Err != nil {
		log.Fatal(res.Err)
	}
	defer res.Data.Close()

	for message, err := range res.Data.Items() {
		if err != nil {
			log.Fatal(err)
		}
		// The payload of a DELETE is not JSON: read the id from the description.
		kind, source, ok := notification2.DescriptionSource(message.Description)
		if !ok {
			continue
		}
		if message.Action == "DELETE" {
			fmt.Println(kind, source, "deleted")
		} else {
			// the source of the alarm, which may be a device below the group
			fmt.Println(kind, message.Data.Get("source.id").String(), message.Data.Get("text").String())
		}
		if err := res.Data.AcknowledgeMessage(message.Identifier); err != nil {
			log.Fatal(err)
		}
	}
}
```

## What a message looks like, and what a deleted subscription does

Each message has three header lines, then the payload (live check, run 50282116952):

- Line 1 is the identifier, a base64 string such as `CIjXhwMQACAAMAE=`. It is unique and rises per message. The consumer acknowledges by sending it back.
- Line 2 is the description, `/<tenant>/<api>/<sourceId>`, for example `/t12345/alarms/391020227`. The tenant is the tenant id. The live check recorded it for a subscription on a device, where the source is that device. For `alarmsWithChildren` and `eventsWithChildren` on a group it did not check whether the id is the group or the item's source; `source.id` of the payload of a `CREATE` or `UPDATE` is the item's source.
- Line 3 is the action: `CREATE`, `UPDATE` or `DELETE`.
- The payload of a `CREATE` or `UPDATE` is the full JSON of the item. Some managed objects carry `http://` self links. The payload of a `DELETE` is not JSON but a Java object string such as `com.cumulocity.notification.service.RealtimeDeletedObject$1@7fa711a4`, so do not parse it.
- A subscription on a device does not see the create of that device. Its first `managedobjects` message is an `UPDATE`.

When a subscription is deleted while a consumer is connected, the platform answers the delete with 204 and does nothing to the socket. The socket stays open, with no close frame, and nothing more arrives (checked for 90 seconds). The stream goes quiet, it does not end. A token request for the deleted name still answers a token, and the token still upgrades once the first consumer is closed. While the first consumer is connected, a second upgrade for the same subscriber answers 409 (`Exclusive consumer is already connected`), which is not a sign of a deletion. So a service that must know about a deletion lists its subscriptions now and then (`client.Notification2.List`), and when its own is gone, closes the stream and creates the subscription again.

A token with `expiresInMinutes=1` has `exp` one minute after `iat`. The platform does not close an open socket at the expiry (still open 70 seconds after the token was issued). A new upgrade with the expired token answers 401 with an HTML page whose title reads `JWT expired at <time>. Current time: <time>, a difference of N milliseconds. Allowed clock skew: 0 milliseconds.`, so there is no skew. The client of the SDK renews a token which expires within 5 seconds before it connects (`RenewToken`, also on every reconnect).

The type filter accepts one type, quoted or not, a list of two or more types joined with `or` (with single quotes, double quotes or none), and a wildcard such as `c8y_*`. An expression with `and` is refused with 422. Only the types of the filter are delivered.

## Pass a trace header

To send a trace header on a call, set it in a request hook of the context. The hook runs just before each attempt, so a retry carries the header too.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
)

func main() {
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: "https://tenant.example.test",
		Auth:    authentication.Basic("t12345", "alice", "secret"),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	// Use the trace id of your tracing library here.
	traceparent := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	ctx := api.WithRequestHook(api.WithDryRun(context.Background(), true), func(req *http.Request) error {
		req.Header.Set("traceparent", traceparent)
		return nil
	})

	result := client.Alarms.Get(ctx, "12", alarms.GetOptions{})
	fmt.Println(result.Err)
}
```

## OpenTelemetry

The SDK does not depend on OpenTelemetry. To trace every request, wrap an `http.Transport` with `otelhttp.NewTransport` in your own code and pass it as `ClientOptions.Transport`. A middleware wraps that transport, so it can read the template and set it as an attribute of the current span with your tracing library.
