package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// retryOutcome is one way a request can fail.
type retryOutcome struct {
	name string

	// serve answers the request (nil: the server is not used, see dial).
	status     int
	retryAfter string

	// dial prepares the server and returns the base URL, for the outcomes
	// which are not an HTTP status.
	dial func(t *testing.T, handler http.Handler) string

	// timeout is ClientOptions.Timeout, and the server answers only after
	// it has passed (a request which may have been processed).
	timeout time.Duration

	// sends reports how often a request of this method is sent when it keeps
	// failing and Retry.Count is 2.
	sends func(idempotent, nonIdempotent bool) int
}

func always(n int) func(bool, bool) int { return func(bool, bool) int { return n } }

// byMethod sends 3 times when the method is retried (GET, PUT, DELETE, or any
// method with RetryNonIdempotent) and once otherwise.
func byMethod(idempotent, nonIdempotent bool) int {
	if idempotent || nonIdempotent {
		return 3
	}
	return 1
}

func retryOutcomes() []retryOutcome {
	return []retryOutcome{
		{name: "503 without Retry-After", status: 503, sends: byMethod},
		{name: "503 with Retry-After", status: 503, retryAfter: "0", sends: always(3)},
		{name: "429", status: 429, sends: always(3)},
		{name: "429 with Retry-After", status: 429, retryAfter: "0", sends: always(3)},
		{name: "500", status: 500, sends: byMethod},
		{name: "502", status: 502, sends: byMethod},
		{name: "501", status: 501, sends: always(1)},
		{name: "404", status: 404, sends: always(1)},
		{name: "422", status: 422, sends: always(1)},
		{name: "client timeout", status: 201, timeout: 100 * time.Millisecond, sends: byMethod},
		{name: "connection refused", sends: byMethod, dial: func(t *testing.T, h http.Handler) string {
			srv := httptest.NewServer(h)
			url := srv.URL
			srv.Close()
			return url
		}},
		{name: "untrusted TLS certificate", sends: always(1), dial: func(t *testing.T, h http.Handler) string {
			srv := httptest.NewTLSServer(h)
			t.Cleanup(srv.Close)
			return srv.URL
		}},
	}
}

// The retry rule of the client by method and outcome (design D4): GET, PUT
// and DELETE are retried on network errors, 429 and 5xx except 501; POST and
// PATCH only on 429 and on 503 with Retry-After, unless RetryNonIdempotent.
func TestRetryRule_MethodAndOutcome(t *testing.T) {
	methods := []struct {
		method     string
		idempotent bool
	}{
		{http.MethodGet, true},
		{http.MethodHead, true},
		{http.MethodPut, true},
		{http.MethodDelete, true},
		{http.MethodPost, false},
		{http.MethodPatch, false},
	}
	for _, nonIdempotent := range []bool{false, true} {
		for _, outcome := range retryOutcomes() {
			for _, m := range methods {
				name := m.method + "/" + outcome.name
				if nonIdempotent {
					name += "/RetryNonIdempotent"
				}
				t.Run(name, func(t *testing.T) {
					var (
						mu     sync.Mutex
						hits   int
						bodies []string
					)
					handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						mu.Lock()
						hits++
						buf := make([]byte, 64)
						n, _ := r.Body.Read(buf)
						bodies = append(bodies, string(buf[:n]))
						mu.Unlock()
						if outcome.timeout > 0 {
							select {
							case <-time.After(10 * outcome.timeout):
							case <-r.Context().Done():
							}
						}
						if outcome.retryAfter != "" {
							w.Header().Set("Retry-After", outcome.retryAfter)
						}
						w.WriteHeader(outcome.status)
					})
					var baseURL string
					if outcome.dial != nil {
						baseURL = outcome.dial(t, handler)
					} else {
						srv := httptest.NewServer(handler)
						t.Cleanup(srv.Close)
						baseURL = srv.URL
					}
					client := mustNewClient(ClientOptions{
						BaseURL: baseURL,
						Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
						Retry:   &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: 2 * time.Millisecond, RetryNonIdempotent: nonIdempotent},
						Timeout: outcome.timeout,
					})
					var body any
					if m.method == http.MethodPost || m.method == http.MethodPatch || m.method == http.MethodPut {
						body = map[string]any{"type": "t"}
					}
					result := client.Request(context.Background(), RequestOptions{Method: m.method, Path: "/alarm/alarms", Body: body})
					require.Error(t, result.Err)

					want := outcome.sends(m.idempotent, nonIdempotent)
					assert.Equal(t, want, result.Attempts, "Attempts")
					mu.Lock()
					defer mu.Unlock()
					switch {
					case outcome.timeout > 0:
						// An attempt can time out before the server sees it
						// (slow runners), so only an upper bound holds.
						assert.LessOrEqual(t, hits, want, "requests received")
					case outcome.dial == nil:
						assert.Equal(t, want, hits, "requests received")
						if body != nil {
							for i, b := range bodies {
								assert.Contains(t, b, `"type"`, "the body is sent again, request %d", i+1)
							}
						}
					case outcome.name == "untrusted TLS certificate":
						assert.Zero(t, hits)
					}
				})
			}
		}
	}
}

// A POST is sent again after the server says it did not process it, and the
// result is the created resource.
func TestRetryRule_PostAfterRetryAfter(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		buf := make([]byte, 256)
		n, _ := r.Body.Read(buf)
		bodies = append(bodies, string(buf[:n]))
		if len(bodies) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1","type":"t","text":"x","severity":"MAJOR","status":"ACTIVE","time":"2024-01-01T00:00:00Z"}`))
	}))
	t.Cleanup(srv.Close)
	client := mustNewClient(ClientOptions{
		BaseURL: srv.URL,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Retry:   &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond},
	})
	result := client.Alarms.Create(context.Background(), alarms.CreateOptions{
		Source: "1", Type: "t", Text: "x", Severity: "MAJOR",
	})
	require.NoError(t, result.Err)
	assert.Equal(t, 2, result.Attempts)
	require.Len(t, bodies, 2)
	assert.Equal(t, bodies[0], bodies[1], "the same body is sent again")
	assert.NotEmpty(t, bodies[0])
}

// POST gets a 503 without Retry-After once, also when Retry.Count is 2.
func TestRetryRule_PostAfterGatewayError(t *testing.T) {
	client, attempts := retryTestClient(t, &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond})
	result := client.Alarms.Create(context.Background(), alarms.CreateOptions{Source: "1", Type: "t", Text: "x", Severity: "MAJOR"})
	require.Error(t, result.Err)
	assert.Equal(t, int32(1), attempts.Load())
	assert.Equal(t, 1, result.Attempts)
}

// The default policy keeps retrying a GET after a gateway error: 502 twice,
// then 200 with Retry.Count 2 is OK after 3 attempts.
func TestRetryRule_GetAfterServerError(t *testing.T) {
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		cur := n
		mu.Unlock()
		if cur <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1"}`))
	}))
	t.Cleanup(srv.Close)
	client := mustNewClient(ClientOptions{
		BaseURL: srv.URL,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Retry:   &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond},
	})
	result := client.Alarms.Get(context.Background(), "1", alarms.GetOptions{})
	require.NoError(t, result.Err)
	assert.Equal(t, 3, result.Attempts)
}

// RetryNonIdempotent: a POST which gets 502 and then 201 is sent twice.
func TestRetryRule_OptInRetriesPost(t *testing.T) {
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		cur := n
		mu.Unlock()
		if cur == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1"}`))
	}))
	t.Cleanup(srv.Close)
	client := mustNewClient(ClientOptions{
		BaseURL: srv.URL,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Retry:   &RetryOptions{Count: 1, WaitMin: time.Millisecond, WaitMax: time.Millisecond, RetryNonIdempotent: true},
	})
	result := client.Alarms.Create(context.Background(), alarms.CreateOptions{Source: "1", Type: "t", Text: "x", Severity: "MAJOR"})
	require.NoError(t, result.Err)
	assert.Equal(t, 2, result.Attempts)
	assert.Equal(t, 2, n)
}

// A cancelled context stops the retries of an idempotent request.
func TestRetryRule_CancelledContextIsNotRetried(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.Close()
	client := mustNewClient(ClientOptions{
		BaseURL: srv.URL,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Retry:   &RetryOptions{Count: 3, WaitMin: time.Millisecond, WaitMax: time.Millisecond},
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := client.Request(ctx, RequestOptions{Method: http.MethodGet, Path: "/alarm/alarms"})
	require.Error(t, result.Err)
	assert.LessOrEqual(t, result.Attempts, 1)
}

// A request whose error response names a batch item ("bulkRequest") is never
// sent again, also when its builder does not turn the retries off and the
// method would be retried (PUT, or POST with RetryNonIdempotent).
func TestRetryRule_BulkRequestErrorIsNotRetried(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"inventory/Internal Server Error","message":"failed","bulkRequest":{"failedIndex":1,"batchId":"c8y_BatchId_abc"}}`))
			}))
			t.Cleanup(srv.Close)
			client := mustNewClient(ClientOptions{
				BaseURL: srv.URL,
				Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
				Retry:   &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond, RetryNonIdempotent: true},
			})
			result := client.Request(context.Background(), RequestOptions{Method: method, Path: "/inventory/managedObjects", Body: map[string]any{"managedObjects": []any{}}})
			require.Error(t, result.Err)
			assert.Equal(t, int32(1), hits.Load())
			assert.Equal(t, 1, result.Attempts)
		})
	}
}
