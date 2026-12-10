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
