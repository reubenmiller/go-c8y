package api_test

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"

	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
)

// A test of code that uses the SDK runs the real client against an httptest
// server (docs/TESTING.md, "An httptest server"). Basic auth sends no token
// request, RetryNone sends a failing request once, and the discard logger
// keeps the test quiet. The server sees exactly one request.
func Example_testingWithHTTPTest() {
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
	// Output:
	// GET /alarm/alarms
	// 1
}
