package api_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testclient"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ErrorText_HTTPError(t *testing.T) {
	// a 404 is not retried
	client := newErrServer(t, 404, "application/json", `{"error":"inventory/notFound","message":"No managedObject for id '999'!","info":"https://cumulocity.com/api/core/"}`)
	err := client.Alarms.Get(context.Background(), "999", alarms.GetOptions{}).Err

	assert.Equal(t, "GET /alarm/alarms/999: [404] inventory/notFound: No managedObject for id '999'!", err.Error())

	var apiErr *api.Error
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "GET", apiErr.Method())
	assert.Equal(t, "/alarm/alarms/999", apiErr.Path())
	assert.Equal(t, "https://cumulocity.com/api/core/", apiErr.Info, "the info link is a field, not part of the message")
	assert.Equal(t, "No managedObject for id '999'!", apiErr.Message)
}

func Test_ErrorText_EmptyFieldsAreLeftOut(t *testing.T) {
	// a plain text 429 has no error type
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("slow down"))
	}))
	t.Cleanup(srv.Close)
	client := testclient.Must(api.ClientOptions{
		BaseURL:          srv.URL,
		SkipTenantLookup: true,
		Auth:             authentication.AuthOptions{Tenant: "t", Username: "u", Password: "p"},
		Retry:            &api.RetryOptions{},
	})
	err := client.Alarms.Get(context.Background(), "1", alarms.GetOptions{}).Err
	assert.Equal(t, "GET /alarm/alarms/1: [429]: slow down", err.Error())

	var apiErr api.Error
	require.True(t, errors.As(err, &apiErr))
	assert.Empty(t, apiErr.Type, "no invented type")

	assert.Equal(t, "[404]: x", (&api.Error{Code: 404, Message: "x"}).Error())
	assert.Equal(t, "[404] a/b", (&api.Error{Code: 404, Type: "a/b"}).Error())
}

func Test_ErrorText_TransportErrorHasNoFakeCode(t *testing.T) {
	// a port which refuses connections
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())

	client := testclient.Must(api.ClientOptions{
		BaseURL:          "http://" + addr,
		SkipTenantLookup: true,
		Auth:             authentication.AuthOptions{Tenant: "t", Username: "u", Password: "p"},
		Retry:            &api.RetryOptions{},
	})
	got := client.Alarms.Get(context.Background(), "1", alarms.GetOptions{}).Err
	require.Error(t, got)

	var apiErr *api.Error
	require.True(t, errors.As(got, &apiErr))
	assert.Zero(t, apiErr.Code, "no HTTP status was received")
	assert.NotContains(t, got.Error(), "[00")
	assert.Equal(t, "GET", apiErr.Method())
	assert.Equal(t, "/alarm/alarms/1", apiErr.Path())
	_, ok := api.StatusCode(got)
	assert.False(t, ok)
	assert.False(t, api.IsNotFound(got))
	assert.True(t, api.IsTemporary(got), "a refused connection may work later")
	assert.False(t, api.IsTimeout(got))

	var urlErr interface{ Timeout() bool }
	assert.True(t, errors.As(got, &urlErr), "the cause stays reachable through Unwrap")
}

func Test_ErrorsIsDoesNotMatchErrorsWithoutStatus(t *testing.T) {
	a := core.NewError(errors.New("one"))
	b := core.NewError(errors.New("two"))
	assert.False(t, errors.Is(a, b))
	assert.False(t, errors.Is(a, api.ErrNotFound))
	assert.Equal(t, "one", a.Error())
}

// errors.As finds the error whichever form (pointer or value) is asked for.
func Test_ErrorAsPointerAndValue(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", error(&api.Error{Code: 409, Message: "x"}))

	var p *api.Error
	require.True(t, errors.As(err, &p))
	assert.Equal(t, 409, p.Code)

	var v api.Error
	require.True(t, errors.As(err, &v), "the value form works for an error which is a pointer")
	assert.Equal(t, 409, v.Code)

	// and for the sentinels, which are values
	err = fmt.Errorf("wrapped: %w", api.ErrConflict)
	p = nil
	require.True(t, errors.As(err, &p))
	assert.Equal(t, 409, p.Code)
	require.True(t, errors.As(err, &v))
}

func Test_ErrorClassification(t *testing.T) {
	status := func(code int) error { return fmt.Errorf("w: %w", error(&api.Error{Code: code})) }

	assert.True(t, api.IsRateLimited(status(429)))
	assert.True(t, errors.Is(status(429), api.ErrTooManyRequests))
	assert.False(t, api.IsRateLimited(status(503)))

	assert.True(t, api.IsServerError(status(500)))
	assert.True(t, api.IsServerError(status(503)))
	assert.False(t, api.IsServerError(status(429)))
	assert.False(t, api.IsServerError(status(404)))
	assert.False(t, api.IsServerError(errors.New("x")))

	assert.True(t, api.IsTimeout(context.DeadlineExceeded))
	assert.True(t, api.IsTimeout(fmt.Errorf("w: %w", context.DeadlineExceeded)))
	assert.True(t, api.IsTimeout(status(408)))
	assert.True(t, api.IsTimeout(status(504)))
	assert.False(t, api.IsTimeout(context.Canceled))
	assert.False(t, api.IsTimeout(status(500)))
	assert.False(t, api.IsTimeout(nil))

	for _, code := range []int{408, 429, 500, 502, 503, 504} {
		assert.True(t, api.IsTemporary(status(code)), code)
	}
	for _, code := range []int{400, 401, 403, 404, 409, 422} {
		assert.False(t, api.IsTemporary(status(code)), code)
	}
	assert.False(t, api.IsTemporary(context.Canceled))
	assert.False(t, api.IsTemporary(nil))
	assert.False(t, api.IsTemporary(errors.New("invalid argument")))
}

func Test_ErrorRetryAfterAndHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.Header().Set("X-Request-ID", "req-1")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	client := testclient.Must(api.ClientOptions{
		BaseURL:          srv.URL,
		SkipTenantLookup: true,
		Auth:             authentication.AuthOptions{Tenant: "t", Username: "u", Password: "p"},
		Retry:            &api.RetryOptions{},
	})
	err := client.Alarms.Get(context.Background(), "1", alarms.GetOptions{}).Err
	require.True(t, api.IsRateLimited(err))

	var apiErr api.Error
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "7", apiErr.Header("Retry-After"))
	wait, ok := apiErr.RetryAfter()
	assert.True(t, ok)
	assert.Equal(t, 7*time.Second, wait)

	_, ok = (&api.Error{Code: 429}).RetryAfter()
	assert.False(t, ok)
}

// The result of a request describes the request.
func Test_ResultMetadata(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", "abc-123")
		switch r.URL.Path {
		case "/alarm/alarms/503":
			hits.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{}`))
		case "/alarm/alarms/404":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"x/notFound","message":"nope"}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			}
			_, _ = w.Write([]byte(`{"id":"1"}`))
		}
	}))
	t.Cleanup(srv.Close)
	client := testclient.Must(api.ClientOptions{
		BaseURL:          srv.URL,
		SkipTenantLookup: true,
		Auth:             authentication.AuthOptions{Tenant: "t", Username: "u", Password: "p"},
		Retry:            &api.RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: 2 * time.Millisecond},
	})
	ctx := context.Background()

	t.Run("retries are counted", func(t *testing.T) {
		res := client.Alarms.Get(ctx, "503", alarms.GetOptions{})
		require.Error(t, res.Err)
		assert.Equal(t, int32(3), hits.Load())
		assert.Equal(t, 3, res.Attempts, "the first attempt and two retries")
		assert.True(t, res.Retryable)
		assert.True(t, res.Idempotent, "GET")
		assert.Equal(t, "abc-123", res.RequestID, "from the X-Request-ID header of the error response")
	})

	t.Run("a request which succeeds at once", func(t *testing.T) {
		res := client.Alarms.Get(ctx, "1", alarms.GetOptions{})
		require.NoError(t, res.Err)
		assert.Equal(t, 1, res.Attempts)
		assert.False(t, res.Retryable)
		assert.True(t, res.Idempotent)
		assert.Equal(t, "abc-123", res.RequestID)
	})

	t.Run("a POST is not idempotent", func(t *testing.T) {
		res := client.Request(ctx, api.RequestOptions{Method: http.MethodPost, Path: "/alarm/alarms", Body: map[string]any{"type": "x"}})
		require.NoError(t, res.Err)
		assert.False(t, res.Idempotent)
		assert.Equal(t, 1, res.Attempts)
		assert.Equal(t, "abc-123", res.RequestID)

		del := client.Request(ctx, api.RequestOptions{Method: http.MethodDelete, Path: "/alarm/alarms/1"})
		assert.True(t, del.Idempotent)
	})

	t.Run("a failure which will not go away is not retryable", func(t *testing.T) {
		res := client.Alarms.Get(ctx, "404", alarms.GetOptions{})
		require.Error(t, res.Err)
		assert.Equal(t, 1, res.Attempts, "a 404 is not retried")
		assert.False(t, res.Retryable)
	})

	t.Run("a dry run sends nothing", func(t *testing.T) {
		res := client.Alarms.Get(api.WithDryRun(ctx, true), "1", alarms.GetOptions{})
		require.NoError(t, res.Err)
		assert.Zero(t, res.Attempts)
	})

	t.Run("the raw request counts the attempts", func(t *testing.T) {
		res := client.Request(ctx, api.RequestOptions{Method: http.MethodGet, Path: "/alarm/alarms/503"})
		require.Error(t, res.Err)
		assert.Equal(t, 3, res.Attempts)
		assert.True(t, res.Retryable)
	})
}
