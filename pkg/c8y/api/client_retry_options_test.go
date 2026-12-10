package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// statusServer answers every request with the status and the Retry-After
// header (when not empty) and counts the requests.
func statusServer(t *testing.T, status int, retryAfter string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func retryOptionsClient(t *testing.T, srv *httptest.Server, retry *RetryOptions) *Client {
	t.Helper()
	return mustNewClient(ClientOptions{
		BaseURL: srv.URL,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Retry:   retry,
	})
}

// A RetryOptions with only a wait keeps the default of 3 retries.
func TestRetryOptions_OnlyAWaitKeepsTheDefaultCount(t *testing.T) {
	srv, requests := statusServer(t, http.StatusServiceUnavailable, "")
	client := retryOptionsClient(t, srv, &RetryOptions{WaitMin: time.Millisecond, WaitMax: time.Millisecond})

	result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	require.Error(t, result.Err)
	assert.Equal(t, int32(4), requests.Load())
	assert.Equal(t, 4, result.Attempts)
}

// RetryOptions{} retries like nil does.
func TestRetryOptions_ZeroValueIsTheDefault(t *testing.T) {
	srv, requests := statusServer(t, http.StatusServiceUnavailable, "")
	client := retryOptionsClient(t, srv, &RetryOptions{})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	// the default wait (2s or more) is longer than the deadline: one retry at most
	_ = client.ManagedObjects.List(ctx, managedobjects.ListOptions{})
	assert.Equal(t, int32(1), requests.Load(), "the first attempt, then the wait of the default schedule")
	assert.Equal(t, defaultRetryCount, retryCount(0))
}

func TestRetryOptions_RetryNoneAndNegativeSendOnce(t *testing.T) {
	for _, count := range []int{RetryNone, -5} {
		srv, requests := statusServer(t, http.StatusServiceUnavailable, "")
		client := retryOptionsClient(t, srv, &RetryOptions{Count: count, WaitMin: time.Millisecond, WaitMax: time.Millisecond})

		result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
		require.Error(t, result.Err)
		assert.Equal(t, int32(1), requests.Load(), "Count %d", count)
		assert.Equal(t, 1, result.Attempts)
	}
}

func TestRetryOptions_RetryCount(t *testing.T) {
	assert.Equal(t, 3, retryCount(0))
	assert.Equal(t, 0, retryCount(RetryNone))
	assert.Equal(t, 0, retryCount(-7))
	assert.Equal(t, 1, retryCount(1))
	assert.Equal(t, 9, retryCount(9))
}

// A Retry-After longer than RetryAfterMax is not waited for.
func TestRetryOptions_LongRetryAfterIsReturnedAtOnce(t *testing.T) {
	srv, requests := statusServer(t, http.StatusTooManyRequests, "3600")
	client := retryOptionsClient(t, srv, &RetryOptions{WaitMin: time.Millisecond, WaitMax: time.Millisecond})

	start := time.Now()
	result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	require.Error(t, result.Err)
	assert.Less(t, time.Since(start), time.Second)
	assert.Equal(t, http.StatusTooManyRequests, result.HTTPStatus)
	assert.Equal(t, int32(1), requests.Load())

	var apiErr core.Error
	require.True(t, errors.As(result.Err, &apiErr))
	wait, ok := apiErr.RetryAfter()
	assert.True(t, ok)
	assert.Equal(t, time.Hour, wait)
}

// A negative RetryAfterMax waits for any Retry-After: the deadline of the
// context ends the call.
func TestRetryOptions_NegativeRetryAfterMaxWaits(t *testing.T) {
	srv, requests := statusServer(t, http.StatusTooManyRequests, "3600")
	client := retryOptionsClient(t, srv, &RetryOptions{RetryAfterMax: -1})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	result := client.ManagedObjects.List(ctx, managedobjects.ListOptions{})
	require.Error(t, result.Err)
	assert.ErrorIs(t, result.Err, context.DeadlineExceeded)
	assert.Equal(t, int32(1), requests.Load(), "no second request")
}

// A Retry-After within RetryAfterMax is waited for, a longer one is not, with
// the cap of the options or the default of 2 minutes.
func TestRetryOptions_RetryAfterMaxBoundary(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		retryAfter string
		options    *RetryOptions
		wantRetry  bool
	}{
		{"within the default", http.StatusTooManyRequests, "1", &RetryOptions{}, true},
		{"above the default", http.StatusTooManyRequests, "121", &RetryOptions{}, false},
		{"within the cap", http.StatusTooManyRequests, "1", &RetryOptions{RetryAfterMax: 2 * time.Second}, true},
		{"above the cap", http.StatusTooManyRequests, "3", &RetryOptions{RetryAfterMax: 2 * time.Second}, false},
		{"no options", http.StatusTooManyRequests, "121", nil, false},
		{"no cap", http.StatusTooManyRequests, "121", &RetryOptions{RetryAfterMax: -1}, true},
		{"503 within the default", http.StatusServiceUnavailable, "1", &RetryOptions{}, true},
		{"503 above the default", http.StatusServiceUnavailable, "121", &RetryOptions{}, false},
		{"503 no cap", http.StatusServiceUnavailable, "121", &RetryOptions{RetryAfterMax: -1}, true},
		{"500 ignores Retry-After", http.StatusInternalServerError, "3600", &RetryOptions{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantRetry, retryAfterWithinCap(t, tt.status, tt.retryAfter, retryAfterMax(tt.options)))
		})
	}
}

// retryAfterWithinCap runs shouldRetry for a GET which gets the status with
// the Retry-After header.
func retryAfterWithinCap(t *testing.T, status int, retryAfter string, maxWait time.Duration) bool {
	t.Helper()
	srv, _ := statusServer(t, status, retryAfter)
	client := retryOptionsClient(t, srv, &RetryOptions{Count: RetryNone})
	res, err := client.httpClient.R().Get(srv.URL)
	require.NoError(t, err)
	return shouldRetry(res, nil, false, true, maxWait)
}

func TestRetryOptions_RetryAfterMaxDefault(t *testing.T) {
	assert.Equal(t, 2*time.Minute, retryAfterMax(nil))
	assert.Equal(t, 2*time.Minute, retryAfterMax(&RetryOptions{}))
	assert.Equal(t, time.Second, retryAfterMax(&RetryOptions{RetryAfterMax: time.Second}))
	assert.Negative(t, retryAfterMax(&RetryOptions{RetryAfterMax: -1}))
}

// The schedule keeps its bounds: the default is at least WaitMin and at most
// WaitMax, Exponential doubles WaitMin.
func TestRetryDelay(t *testing.T) {
	d := newRetryDelay(&RetryOptions{WaitMin: time.Second, WaitMax: 10 * time.Second})
	for attempt := 1; attempt <= 8; attempt++ {
		for range 20 {
			got := d.wait(attempt)
			assert.GreaterOrEqual(t, got, time.Second)
			assert.LessOrEqual(t, got, 10*time.Second)
		}
	}

	e := newRetryDelay(&RetryOptions{WaitMin: time.Second, WaitMax: 5 * time.Second, Exponential: true})
	assert.Equal(t, time.Second, e.wait(1))
	assert.Equal(t, 2*time.Second, e.wait(2))
	assert.Equal(t, 4*time.Second, e.wait(3))
	assert.Equal(t, 5*time.Second, e.wait(4))

	def := newRetryDelay(nil)
	assert.Equal(t, 2*time.Second, def.min)
	assert.Equal(t, 30*time.Second, def.max)
}
