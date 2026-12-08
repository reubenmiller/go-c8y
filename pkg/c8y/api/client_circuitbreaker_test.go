package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	resty "resty.dev/v3"
)

func circuitBreakerClient(t *testing.T, cb *CircuitBreakerOptions) (*Client, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	return mustNewClient(ClientOptions{
		BaseURL: srv.URL,
		Retry:   &RetryOptions{Count: RetryNone, CircuitBreaker: cb},
	}), &hits
}

func TestClient_CircuitBreaker_Configurable(t *testing.T) {
	client, hits := circuitBreakerClient(t, &CircuitBreakerOptions{Enabled: true, FailureThreshold: 2})
	for i := 0; i < 5; i++ {
		_ = client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	}
	assert.Equal(t, int32(2), hits.Load(), "the breaker opens after 2 failures: later requests are not sent")
}

// The circuit breaker is opt-in: with the default options every request is sent.
func TestClient_CircuitBreaker_OffByDefault(t *testing.T) {
	for name, cb := range map[string]*CircuitBreakerOptions{
		"no options":          nil,
		"thresholds only":     {FailureThreshold: 2},
		"explicitly disabled": {Enabled: false},
	} {
		t.Run(name, func(t *testing.T) {
			client, hits := circuitBreakerClient(t, cb)
			for i := 0; i < 20; i++ {
				_ = client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
			}
			assert.Equal(t, int32(20), hits.Load())
		})
	}
}

func TestClient_CircuitBreaker_DefaultThresholdWhenEnabled(t *testing.T) {
	client, hits := circuitBreakerClient(t, &CircuitBreakerOptions{Enabled: true})
	for i := 0; i < 15; i++ {
		_ = client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	}
	assert.Equal(t, int32(10), hits.Load())
}

// A rejected request fails with ErrCircuitOpen, which is temporary, and keeps
// matching the sentinel of the HTTP library through errors.Is.
func TestClient_CircuitBreaker_ErrCircuitOpen(t *testing.T) {
	client, hits := circuitBreakerClient(t, &CircuitBreakerOptions{Enabled: true, FailureThreshold: 3})
	for i := 0; i < 3; i++ {
		result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
		require.Error(t, result.Err)
		assert.NotErrorIs(t, result.Err, ErrCircuitOpen)
	}
	require.Equal(t, int32(3), hits.Load())

	result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	require.Error(t, result.Err)
	assert.Equal(t, int32(3), hits.Load(), "the request is not sent")
	assert.ErrorIs(t, result.Err, ErrCircuitOpen)
	assert.ErrorIs(t, result.Err, resty.ErrCircuitBreakerOpen)
	assert.True(t, IsTemporary(result.Err))
	assert.True(t, result.Retryable)

	// Client.Request reports it the same way.
	raw := client.Request(context.Background(), RequestOptions{Method: http.MethodGet, Path: "/inventory/managedObjects"})
	assert.ErrorIs(t, raw.Err, ErrCircuitOpen)
	assert.True(t, IsTemporary(raw.Err))
	assert.Equal(t, int32(3), hits.Load())
}
