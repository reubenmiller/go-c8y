package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mwServer records requests and can fail the first N requests with 503.
type mwServer struct {
	mu        sync.Mutex
	requests  []*http.Request
	bodies    []string
	failFirst int32
	server    *httptest.Server
}

func newMWServer(t *testing.T) *mwServer {
	t.Helper()
	ms := &mwServer{}
	ms.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ms.mu.Lock()
		ms.requests = append(ms.requests, r.Clone(context.Background()))
		ms.bodies = append(ms.bodies, string(b))
		ms.mu.Unlock()
		if atomic.AddInt32(&ms.failFirst, -1) >= 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":5},"name":"server"}`))
	}))
	t.Cleanup(ms.server.Close)
	return ms
}

func (ms *mwServer) count() int {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return len(ms.requests)
}

func (ms *mwServer) last(t *testing.T) *http.Request {
	t.Helper()
	ms.mu.Lock()
	defer ms.mu.Unlock()
	require.NotEmpty(t, ms.requests)
	return ms.requests[len(ms.requests)-1]
}

func newMWClient(ms *mwServer, mw ...Middleware) *Client {
	return newMWClientRetry(ms, nil, mw...)
}

// fastRetry retries count times with a negligible wait.
func fastRetry(count int) *RetryOptions {
	// 0 means no retry here, which is RetryNone in RetryOptions.
	if count == 0 {
		count = RetryNone
	}
	return &RetryOptions{Count: count, WaitMin: time.Millisecond, WaitMax: time.Millisecond}
}

func newMWClientRetry(ms *mwServer, retry *RetryOptions, mw ...Middleware) *Client {
	return mustNewClient(ClientOptions{
		BaseURL: ms.server.URL,
		Retry:   retry,
		Auth: authentication.AuthOptions{
			Tenant:   "t100",
			Username: "user",
			Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
		Middleware: mw,
	})
}

func get(c *Client, ctx context.Context) op.Result[jsondoc.JSONDoc] {
	return c.Request(ctx, RequestOptions{Method: http.MethodGet, Path: "/inventory/managedObjects"})
}

func Test_Middleware_AddsHeader(t *testing.T) {
	ms := newMWServer(t)
	addHeader := func(next http.RoundTripper) http.RoundTripper {
		return RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			r.Header.Set("X-Test", "1")
			return next.RoundTrip(r)
		})
	}
	client := newMWClient(ms, addHeader)

	require.NoError(t, get(client, context.Background()).Err)
	require.NoError(t, get(client, context.Background()).Err)
	assert.Equal(t, 2, ms.count())
	assert.Equal(t, "1", ms.last(t).Header.Get("X-Test"))
}

func Test_Middleware_Order(t *testing.T) {
	ms := newMWServer(t)
	var mu sync.Mutex
	var events []string
	record := func(name string) Middleware {
		return func(next http.RoundTripper) http.RoundTripper {
			return RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
				mu.Lock()
				events = append(events, name+":request")
				mu.Unlock()
				resp, err := next.RoundTrip(r)
				mu.Lock()
				events = append(events, name+":response")
				mu.Unlock()
				return resp, err
			})
		}
	}
	client := newMWClient(ms, record("A"), record("B"))

	require.NoError(t, get(client, context.Background()).Err)
	assert.Equal(t, []string{"A:request", "B:request", "B:response", "A:response"}, events)
}

func Test_Middleware_UseAfterCreation(t *testing.T) {
	ms := newMWServer(t)
	client := newMWClient(ms)
	var n int64
	client.Use(countRequests(&n))

	require.NoError(t, get(client, context.Background()).Err)
	assert.EqualValues(t, 1, atomic.LoadInt64(&n))
}

func Test_countRequests(t *testing.T) {
	ms := newMWServer(t)
	var n int64
	client := newMWClient(ms, countRequests(&n))

	for range 3 {
		require.NoError(t, get(client, context.Background()).Err)
	}
	assert.EqualValues(t, 3, atomic.LoadInt64(&n))
}

func Test_countRequests_CountsRetryAttempts(t *testing.T) {
	ms := newMWServer(t)
	ms.failFirst = 1
	var n int64
	client := newMWClientRetry(ms, fastRetry(3), countRequests(&n))

	result := get(client, context.Background())
	require.NoError(t, result.Err)
	assert.Equal(t, http.StatusOK, result.HTTPStatus)
	assert.Equal(t, 2, ms.count(), "the server should see the failed attempt and the retry")
	assert.EqualValues(t, 2, atomic.LoadInt64(&n))
}

func Test_Counters_IgnoreDryRun(t *testing.T) {
	ms := newMWServer(t)
	var n int64
	stats := newRequestStats()
	client := newMWClient(ms, countRequests(&n), countByMethodAndPath(stats))

	_ = get(client, WithDryRun(context.Background(), true))
	assert.EqualValues(t, 0, atomic.LoadInt64(&n))
	assert.Equal(t, 0, ms.count())
	assert.EqualValues(t, 0, stats.Get(http.MethodGet, "/inventory/managedObjects"))
}

func Test_countByMethodAndPath(t *testing.T) {
	ms := newMWServer(t)
	stats := newRequestStats()
	client := newMWClient(ms, countByMethodAndPath(stats))

	require.NoError(t, get(client, context.Background()).Err)
	require.NoError(t, get(client, context.Background()).Err)
	assert.EqualValues(t, 2, stats.Get(http.MethodGet, "/inventory/managedObjects"))
}

func Test_PrepareRequest_ChangesRequest(t *testing.T) {
	ms := newMWServer(t)
	client := newMWClient(ms)

	result := client.Request(context.Background(), RequestOptions{
		Method: http.MethodGet,
		Path:   "/inventory/managedObjects",
		PrepareRequest: func(r *http.Request) error {
			q := r.URL.Query()
			q.Set("withParents", "true")
			r.URL.RawQuery = q.Encode()
			return nil
		},
	})
	require.NoError(t, result.Err)
	assert.Equal(t, "true", ms.last(t).URL.Query().Get("withParents"))
}

func Test_PrepareRequest_ErrorAbortsRequest(t *testing.T) {
	ms := newMWServer(t)
	client := newMWClientRetry(ms, fastRetry(0))
	hookErr := errors.New("hook failed")

	result := client.Request(context.Background(), RequestOptions{
		Method:         http.MethodGet,
		Path:           "/inventory/managedObjects",
		PrepareRequest: func(r *http.Request) error { return hookErr },
	})
	require.Error(t, result.Err)
	assert.ErrorIs(t, result.Err, hookErr)
	assert.Equal(t, 0, ms.count(), "no request should reach the server")
}

func Test_OnResponse_ReadingBodyKeepsCallerBody(t *testing.T) {
	ms := newMWServer(t)
	client := newMWClient(ms)

	var hookBody string
	result := client.Request(context.Background(), RequestOptions{
		Method: http.MethodGet,
		Path:   "/inventory/managedObjects",
		OnResponse: func(resp *http.Response) error {
			b, err := io.ReadAll(resp.Body)
			hookBody = string(b)
			return err
		},
	})
	require.NoError(t, result.Err)
	assert.Contains(t, hookBody, `"name":"server"`)
	assert.Contains(t, string(result.Response), `"name":"server"`)
}

func Test_Request_RequestBodyStaysStable(t *testing.T) {
	ms := newMWServer(t)
	client := newMWClient(ms)

	kept := client.Request(context.Background(), RequestOptions{
		Method: http.MethodPost,
		Path:   "/inventory/managedObjects",
		Body:   map[string]any{"name": "original"},
	})
	require.NoError(t, kept.Err)
	require.NotNil(t, kept.Request)

	for i := range 100 {
		r := client.Request(context.Background(), RequestOptions{
			Method: http.MethodPost,
			Path:   "/inventory/managedObjects",
			Body:   map[string]any{"name": fmt.Sprintf("other-%d", i)},
		})
		require.NoError(t, r.Err)
	}

	body, err := io.ReadAll(kept.Request.Body)
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(body), `"original"`), "kept request body changed: %s", body)
}

// requestStats counts the requests sent, by method and path.
type requestStats struct {
	mu    sync.Mutex
	count map[string]int64
}

func newRequestStats() *requestStats { return &requestStats{count: map[string]int64{}} }

func (s *requestStats) Get(method, path string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count[method+" "+path]
}

// countRequests is a middleware that counts every attempt sent to the server.
func countRequests(counter *int64) Middleware {
	return func(next http.RoundTripper) http.RoundTripper {
		return RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt64(counter, 1)
			return next.RoundTrip(r)
		})
	}
}

// countByMethodAndPath is a middleware that counts every attempt by method and path.
func countByMethodAndPath(stats *requestStats) Middleware {
	return func(next http.RoundTripper) http.RoundTripper {
		return RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			stats.mu.Lock()
			stats.count[r.Method+" "+r.URL.Path]++
			stats.mu.Unlock()
			return next.RoundTrip(r)
		})
	}
}
