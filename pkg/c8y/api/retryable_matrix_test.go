package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Result.Retryable means that sending the same request again is safe and may
// succeed: a temporary error of an idempotent request, or of a request the
// server did not process (requirement "One retry answer"). The table covers the
// methods against each failure.
func TestRetryable_MethodByFailure(t *testing.T) {
	type answer struct {
		status     int
		retryAfter string
	}
	responses := map[string]answer{
		"500":                   {500, ""},
		"502":                   {502, ""},
		"503":                   {503, ""},
		"503 with Retry-After":  {503, "30"},
		"429":                   {429, ""},
		"404 (never temporary)": {404, ""},
	}
	methods := []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPost, http.MethodPatch}
	idempotent := map[string]bool{http.MethodGet: true, http.MethodPut: true, http.MethodDelete: true}
	// the server did not process these, so a resend is safe for every method
	notProcessed := map[string]bool{"503 with Retry-After": true, "429": true}

	for name, a := range responses {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if a.retryAfter != "" {
				w.Header().Set("Retry-After", a.retryAfter)
			}
			w.WriteHeader(a.status)
			_, _ = w.Write([]byte(`{"error":"x/y","message":"m"}`))
		}))
		t.Cleanup(ts.Close)
		c := newHonestyClient(t, ts.URL)
		for _, m := range methods {
			t.Run(m+" "+name, func(t *testing.T) {
				result := c.Request(context.Background(), RequestOptions{Method: m, Path: "/inventory/managedObjects"})
				require.Error(t, result.Err)
				assert.Equal(t, idempotent[m], result.Idempotent)
				want := a.status != 404 && (idempotent[m] || notProcessed[name])
				assert.Equal(t, want, result.Retryable, "Retryable")
				if a.status != 404 {
					assert.True(t, IsTemporary(result.Err), "IsTemporary keeps the plain classification")
				}
			})
		}
	}
}

func TestRetryable_ServiceMethods(t *testing.T) {
	status, retryAfter := 500, ""
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"x/y","message":"m"}`))
	}))
	t.Cleanup(ts.Close)
	c := newHonestyClient(t, ts.URL)
	ctx := context.Background()

	create := func() (bool, bool) {
		r := c.Events.Create(ctx, events.CreateOptions{Source: "1", Type: "t", Text: "x"})
		return r.Retryable, IsTemporary(r.Err)
	}
	get := func() (bool, bool) {
		r := c.Events.Get(ctx, "1", events.GetOptions{})
		return r.Retryable, IsTemporary(r.Err)
	}

	retryable, temporary := create()
	assert.False(t, retryable, "a POST which failed with a 500 may have been processed")
	assert.True(t, temporary)
	retryable, _ = get()
	assert.True(t, retryable, "a GET which failed with a 500 can be sent again")

	status, retryAfter = 503, "5"
	retryable, _ = create()
	assert.True(t, retryable, "a 503 with Retry-After says the request was not processed")

	status, retryAfter = 429, ""
	retryable, _ = create()
	assert.True(t, retryable, "a 429 says the request was not processed")
}

func TestRetryable_Network(t *testing.T) {
	t.Run("refused connection is retryable for a POST", func(t *testing.T) {
		c := honestyUnreachableClient(t)
		r := c.Events.Create(context.Background(), events.CreateOptions{Source: "1", Type: "t", Text: "x"})
		require.Error(t, r.Err)
		assert.True(t, r.Retryable, "nothing reached the server")
	})

	t.Run("timeout is retryable for a GET and not for a POST", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		t.Cleanup(ts.Close)
		c := newHonestyClient(t, ts.URL)

		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		post := c.Request(ctx, RequestOptions{Method: http.MethodPost, Path: "/inventory/managedObjects"})
		require.Error(t, post.Err)
		assert.True(t, IsTemporary(post.Err))
		assert.False(t, post.Retryable, "the POST may have been processed")

		ctx2, cancel2 := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel2()
		get := c.Request(ctx2, RequestOptions{Method: http.MethodGet, Path: "/inventory/managedObjects"})
		require.Error(t, get.Err)
		assert.True(t, get.Retryable)
	})

	t.Run("open circuit is retryable for a POST", func(t *testing.T) {
		client, _ := circuitBreakerClient(t, &CircuitBreakerOptions{Enabled: true, FailureThreshold: 2})
		for i := 0; i < 2; i++ {
			_ = client.Request(context.Background(), RequestOptions{Method: http.MethodGet, Path: "/x"})
		}
		r := client.Request(context.Background(), RequestOptions{Method: http.MethodPost, Path: "/x"})
		require.ErrorIs(t, r.Err, ErrCircuitOpen)
		assert.True(t, r.Retryable, "the circuit breaker did not send the request")
	})
}
