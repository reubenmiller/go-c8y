package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func batchTestClient(url string, retry *RetryOptions) *Client {
	return mustNewClient(ClientOptions{
		BaseURL: url,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Retry:   retry,
	})
}

const measurementCollection = `{"measurements":[{"source":{"id":"1"},"type":"t","time":"2026-01-01T00:00:00Z","c8y_Temperature":{"T":{"value":1,"unit":"C"}}}]}`

// A measurement collection is sent again after a 429, like any POST.
func TestBatchRetry_MeasurementCollectionAfter429(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"general/tooManyRequests","message":"slow down"}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"measurements":[]}`))
	}))
	t.Cleanup(srv.Close)
	client := batchTestClient(srv.URL, &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond})

	result := client.Measurements.CreateMany(context.Background(), measurements.CreateManyOptions{Body: []byte(measurementCollection)})
	require.NoError(t, result.Err)
	assert.Equal(t, int32(2), hits.Load())
	assert.Equal(t, 2, result.Attempts)
}

// A bulk create answered with a bulkRequest error is never sent again, also
// with RetryNonIdempotent. A plain 500 is sent again with it.
func TestBatchRetry_BulkCreate(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want int32
	}{
		{"bulkRequest error", `{"error":"inventory/Internal Server Error","message":"failed","bulkRequest":{"failedIndex":1,"fragmentType":"c8y_BatchId_abc"}}`, 1},
		{"plain 500", `{"error":"general/internalError","message":"failed"}`, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			client := batchTestClient(srv.URL, &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond, RetryNonIdempotent: true})

			result := client.ManagedObjects.CreateBulk(context.Background(), managedobjects.CreateBulkOptions{Items: []any{map[string]any{"name": "a"}, map[string]any{"name": "b"}}})
			require.Error(t, result.Err)
			assert.Equal(t, tc.want, hits.Load())
		})
	}
}

// Without RetryNonIdempotent a plain 500 of a bulk create is sent once.
func TestBatchRetry_BulkCreate500WithoutOptIn(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	client := batchTestClient(srv.URL, &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: time.Millisecond})
	result := client.ManagedObjects.CreateBulk(context.Background(), managedobjects.CreateBulkOptions{Items: []any{map[string]any{"name": "a"}}})
	require.Error(t, result.Err)
	assert.Equal(t, int32(1), hits.Load())
	assert.False(t, result.Retryable, "a POST which got a 500 may have been processed")
}

// Retryable of a throttled batch is true: the platform did not process it.
func TestBatchRetry_RetryableOfThrottledBatch(t *testing.T) {
	for name, header := range map[string]string{"429": "", "503 with Retry-After": "1"} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if header != "" {
					w.Header().Set("Retry-After", header)
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			t.Cleanup(srv.Close)
			client := batchTestClient(srv.URL, &RetryOptions{Count: RetryNone})
			result := client.Measurements.CreateMany(context.Background(), measurements.CreateManyOptions{Body: []byte(measurementCollection)})
			require.Error(t, result.Err)
			assert.True(t, result.Retryable)
		})
	}
}

// A deadline during the wait before a retry keeps the cause, and both errors
// match with errors.Is.
func TestRetryCause_ClosedPortDeadline(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	client := batchTestClient(url, &RetryOptions{Count: 3, WaitMin: 5 * time.Second, WaitMax: 5 * time.Second})

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	result := client.Request(ctx, RequestOptions{Method: http.MethodGet, Path: "/inventory/managedObjects"})
	require.Error(t, result.Err)
	assert.True(t, errors.Is(result.Err, context.DeadlineExceeded), "%v", result.Err)
	if runtime.GOOS != "windows" { // Windows reports WSAECONNREFUSED, which is not syscall.ECONNREFUSED
		assert.True(t, errors.Is(result.Err, syscall.ECONNREFUSED), "%v", result.Err)
	}
	assert.Contains(t, result.Err.Error(), "refused")
	assert.Contains(t, result.Err.Error(), "(last attempt: ")
}

// The cause is also kept for a typed call and for an error response.
func TestRetryCause_DeadlineAfterErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	client := batchTestClient(srv.URL, &RetryOptions{Count: 3, WaitMin: 5 * time.Second, WaitMax: 5 * time.Second})

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	result := client.ManagedObjects.List(ctx, managedobjects.ListOptions{})
	require.Error(t, result.Err)
	assert.True(t, errors.Is(result.Err, context.DeadlineExceeded), "%v", result.Err)
	assert.Contains(t, result.Err.Error(), "(last attempt: ")
	assert.Contains(t, result.Err.Error(), "502")
}

// A context which ends during the first attempt keeps its error.
func TestRetryCause_FirstAttemptKeepsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	client := batchTestClient(srv.URL, &RetryOptions{Count: 3})

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	result := client.ManagedObjects.List(ctx, managedobjects.ListOptions{})
	require.Error(t, result.Err)
	assert.True(t, errors.Is(result.Err, context.DeadlineExceeded))
	assert.NotContains(t, result.Err.Error(), "last attempt")
}
