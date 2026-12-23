# Testing code that uses the SDK

This page shows how to test your own code that calls the SDK, with no tenant and without the SDK's fake server. To test the SDK itself, see [OFFLINE_TESTING.md](./OFFLINE_TESTING.md).

There are four ways. Pick the first one that fits (the first one also shows how to fake a `ListAll` and a failed call):

1. Fake the SDK behind an interface that you define.
2. Run the real client against an `httptest` server.
3. Run the real client against a `RoundTripper` function.
4. Check a request without sending it, with the dry-run switches.

## 1. Define the interface you need

The SDK has no interface for its services, on purpose: your code needs three methods, not a hundred. Declare the methods you call. A service of the SDK satisfies the interface, and a test fakes it.

```go
package main

import (
	"context"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// alarmLister is all that countActive needs from the SDK. *alarms.Service
// satisfies it, so production code passes client.Alarms.
type alarmLister interface {
	List(ctx context.Context, opt alarms.ListOptions) op.Result[jsonmodels.Alarm]
}

// countActive counts the alarms that List returns.
func countActive(ctx context.Context, svc alarmLister) (int, error) {
	count := 0
	for _, err := range svc.List(ctx, alarms.ListOptions{}).Items() {
		if err != nil {
			return 0, err
		}
		count++
	}
	return count, nil
}

// fakeAlarms answers with a canned collection. op.OK builds a successful result.
type fakeAlarms struct{}

func (fakeAlarms) List(context.Context, alarms.ListOptions) op.Result[jsonmodels.Alarm] {
	return op.OK(jsonmodels.NewAlarm([]byte(`[{"id":"1","text":"hot"},{"id":"2","text":"cold"}]`)))
}

func main() {
	n, err := countActive(context.Background(), fakeAlarms{})
	if err != nil {
		panic(err)
	}
	fmt.Println(n)
}
```

A failing call is `op.Failed[jsonmodels.Alarm](err, false)`. The second argument says whether a resend may succeed (`Result.Retryable`).

### Fake a `ListAll` and a failed call

`ListAll` returns a `*pagination.Iterator[T]`. A fake builds one from a sequence with `pagination.NewIterator`, so your code uses `Items()`, `Seq()` and `Collect()` as it does on a real one. For a failed call that carries an HTTP status, use `op.FailedWithStatus`. `IgnoreConflict` and `IgnoreNotFound` work on such a result, so a test can check the code that treats a 409 as "already there".

```go
package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// alarmService is what the code under test needs: *alarms.Service satisfies it.
type alarmService interface {
	ListAll(ctx context.Context, opt alarms.ListOptions) *pagination.Iterator[jsonmodels.Alarm]
	Create(ctx context.Context, opt alarms.CreateOptions) op.Result[jsonmodels.Alarm]
}

type fakeAlarms struct{}

// ListAll yields two alarms. A fake can also yield an error as the second
// value, to test the handling of a failed page.
func (fakeAlarms) ListAll(context.Context, alarms.ListOptions) *pagination.Iterator[jsonmodels.Alarm] {
	return pagination.NewIterator(func(yield func(jsonmodels.Alarm, error) bool) {
		for _, text := range []string{"hot", "cold"} {
			if !yield(jsonmodels.NewAlarm([]byte(`{"text":"`+text+`"}`)), nil) {
				return
			}
		}
	})
}

// Create fails with a 409, as the platform does for a duplicate.
func (fakeAlarms) Create(context.Context, alarms.CreateOptions) op.Result[jsonmodels.Alarm] {
	return op.FailedWithStatus[jsonmodels.Alarm](api.ErrConflict, http.StatusConflict, false)
}

func main() {
	var svc alarmService = fakeAlarms{}
	ctx := context.Background()

	items, err := svc.ListAll(ctx, alarms.ListOptions{}).Collect()
	fmt.Println(len(items), err)

	created := svc.Create(ctx, alarms.CreateOptions{}).IgnoreConflict()
	fmt.Println(created.Err == nil, created.Status == op.StatusDuplicate)
}
```

## 2. An httptest server

To test how your code builds requests and reads responses, run the real client against `httptest.NewServer`. These options keep the test quiet and fast:

- `authentication.Basic` sends the credentials on every request, so there is no token request.
- `RetryOptions{Count: api.RetryNone}` sends a failing request once, so an error shows at once.
- A discard logger hides the log output.

The SDK does not log its warning about credentials over plain HTTP for `127.0.0.1` and `localhost`.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
)

func main() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println(r.Method, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"alarms":[{"id":"1","text":"hot"}],"statistics":{"currentPage":1,"pageSize":5}}`))
	}))
	defer srv.Close()

	client, err := api.NewClient(api.ClientOptions{
		BaseURL: srv.URL,
		Auth:    authentication.Basic("t12345", "alice", "secret"),
		Retry:   &api.RetryOptions{Count: api.RetryNone},
		Logger:  slog.New(slog.DiscardHandler),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	result := client.Alarms.List(context.Background(), alarms.ListOptions{})
	if result.Err != nil {
		log.Fatal(result.Err)
	}
	for alarm := range result.Items() {
		fmt.Println(alarm.ID())
	}
}
```

The SDK runs this program as `Example_testingWithHTTPTest` of package `api`, so `go test` checks its output.

In a Go test, use `t.Cleanup(srv.Close)` and `t.Context()`, and check the request that the handler saw with `assert` or `t.Errorf`.

## 3. A RoundTripper function

If you do not want a server, give the client a transport that answers from memory. `ClientOptions.Transport` replaces the HTTP transport, so no socket is opened and the test cannot reach a real host.

```go
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
)

func main() {
	transport := api.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		fmt.Println(r.Method, r.URL.Path)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"alarms":[{"id":"1"}],"statistics":{"currentPage":1,"pageSize":5}}`)),
			Request:    r,
		}, nil
	})

	client, err := api.NewClient(api.ClientOptions{
		BaseURL:   "https://tenant.example.test",
		Auth:      authentication.Basic("t12345", "alice", "secret"),
		Transport: transport,
		Retry:     &api.RetryOptions{Count: api.RetryNone},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	if result := client.Alarms.List(context.Background(), alarms.ListOptions{}); result.Err != nil {
		log.Fatal(result.Err)
	}
}
```

Return a status of 400 or more with a JSON error body to test your error handling. The result then has `Err` set, as the platform's answer would.

## 4. Dry run, request hooks and mock responses

Three switches of the request context check a request without a server:

| Switch | What it does |
|---|---|
| `api.WithDryRun(ctx, true)` | Prepares the request and reports it. Nothing is sent. The result is `Skipped` and `DryRun` is true. |
| `api.WithRequestHook(ctx, fn)` | Calls `fn` with the `*http.Request` just before it is sent. Use it to check headers, and to stop the request with an error. |
| `api.WithMockResponses(ctx, true)` | Returns canned data, so the code that reads the result has something to read. Together with a dry run, nothing is sent. |

```go
package main

import (
	"context"
	"fmt"
	"log"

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

	ctx := api.WithDryRun(context.Background(), true)
	result := client.Alarms.Get(ctx, "12", alarms.GetOptions{})
	if result.Err != nil {
		log.Fatal(result.Err)
	}
	fmt.Println(result.DryRun, result.Request.Method, result.Request.URL)
}
```

A dry-run test pins the method, the URL and the body that your code builds, and runs in microseconds.

## MQTT

`mqtt.Connect` returns a concrete `*mqtt.Conn`. Define an interface with the methods you use (`Publish`, `Subscribe`, `Close`) and give your code a fake of it. The fake server of this module has an MQTT broker, but it is internal (see [What is not public](#what-is-not-public)): test against a local broker or your fake.

## Two objects with one name

Names are not unique in the inventory, and a `name:` reference fails with `api.IsAmbiguous(err)` when it matches more than one object. To test the code that handles this, return the error from your fake. `core.NewAmbiguousError` builds the error a lookup returns, with the ids of the matches:

```go
id, err := client.ManagedObjects.ResolveID(ctx, managedobjects.ByName("dev01"), nil)
var ambiguous *core.AmbiguousError
if errors.As(err, &ambiguous) {
	// Two devices have this name: ask the user which one, or use an id.
	return fmt.Errorf("pick one of %v", ambiguous.Matches)
}
_ = id
```

In a test, a fake returns `core.NewAmbiguousError("managed object", "dev01", []string{"1", "2"}, "")`. The SDK's own fake server (see below) lists two objects with one name when you create them, and the lookup of `name:dev01` then fails in the same way. With `ClientOptions.NameLookup` set to `api.NameLookupFirstMatch` the lookup returns the first (oldest) object instead. With `api.WithMockResponses` a lookup takes the first canned object, because the canned collection is the same for any name.

## Ignore helpers on a fake

`IgnoreConflict`, `IgnoreNotFound` and `op.IgnoreStatusCodes` also match the error of a result which a fake built by hand. A fake has no `HTTPStatus`, so `op.Failed[jsonmodels.ManagedObject](api.ErrConflict, false).IgnoreConflict()` is a result with a nil `Err` and `Status == op.StatusDuplicate`, as the same call on a real 409 is.

## What is not public

- **The fake server.** The stateful in-memory server of the SDK's own tests is in `internal/pkg/fakeserver`. It keeps what you create, so a test can create an object and read it back, and it lists and pages. Code outside this module cannot import it; [OFFLINE_TESTING.md](./OFFLINE_TESTING.md) describes it. It acknowledges a realtime subscription like the platform: the answer can be delayed (`--realtime-subscribe-delay`) and a subscribe to an unknown object id is refused.
- **A public test package.** A package for the tests of SDK users (`pkg/c8y/c8ytest`) is planned for after v2.0.0, see [ROADMAP_AFTER_V2.md](./ROADMAP_AFTER_V2.md). Until then, use the four ways above.
