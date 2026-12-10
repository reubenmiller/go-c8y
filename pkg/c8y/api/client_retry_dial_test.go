package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dialClient(t *testing.T, baseURL string, retry *RetryOptions) *Client {
	t.Helper()
	return mustNewClient(ClientOptions{
		BaseURL: baseURL,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Retry:   retry,
	})
}

// closedAddress returns a loopback address which refuses connections.
func closedAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())
	return "http://" + addr
}

func TestRetryDial_RefusedConnectionFailsFastWithDefaultOptions(t *testing.T) {
	client := dialClient(t, closedAddress(t), nil)

	start := time.Now()
	result := client.ManagedObjects.Get(context.Background(), "1", managedobjects.GetOptions{})
	require.Error(t, result.Err)
	assert.Less(t, time.Since(start), 500*time.Millisecond)
	assert.Equal(t, 1, result.Attempts)
	assert.True(t, errors.Is(result.Err, syscall.ECONNREFUSED), "%v", result.Err)
	assert.True(t, result.Retryable)
}

func TestRetryDial_UnknownHostFailsFastWithDefaultOptions(t *testing.T) {
	client := dialClient(t, "http://does-not-exist.invalid", nil)

	result := client.ManagedObjects.Get(context.Background(), "1", managedobjects.GetOptions{})
	require.Error(t, result.Err)
	assert.Equal(t, 1, result.Attempts)
	var dns *net.DNSError
	assert.True(t, errors.As(result.Err, &dns), "%v", result.Err)
}

func TestRetryDial_RefusedConnectionWithExplicitCountIsRetried(t *testing.T) {
	client := dialClient(t, closedAddress(t), &RetryOptions{Count: 2, WaitMin: 10 * time.Millisecond, WaitMax: 20 * time.Millisecond})

	result := client.ManagedObjects.Get(context.Background(), "1", managedobjects.GetOptions{})
	require.Error(t, result.Err)
	assert.Equal(t, 3, result.Attempts)
	assert.True(t, errors.Is(result.Err, syscall.ECONNREFUSED), "%v", result.Err)
}

// A reset connection can be a short outage of a running server: still retried.
func TestRetryDial_ResetConnectionIsStillRetriedWithDefaultOptions(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1"}`))
	}))
	t.Cleanup(srv.Close)
	client := dialClient(t, srv.URL, &RetryOptions{WaitMin: time.Millisecond, WaitMax: time.Millisecond})

	result := client.ManagedObjects.Get(context.Background(), "1", managedobjects.GetOptions{})
	require.NoError(t, result.Err)
	assert.Equal(t, 2, result.Attempts)
}

func TestIsDialRefused(t *testing.T) {
	assert.True(t, isDialRefused(&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}))
	assert.True(t, isDialRefused(&net.OpError{Op: "dial", Err: wsaeconnrefused}))
	assert.True(t, isDialRefused(&net.DNSError{Err: "no such host", IsNotFound: true}))
	assert.False(t, isDialRefused(&net.DNSError{Err: "timeout", IsTimeout: true}))
	assert.False(t, isDialRefused(syscall.ECONNRESET))
}
