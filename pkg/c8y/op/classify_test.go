package op

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func statusError(code int, retryAfter string) error {
	e := core.Error{Code: code, Response: &http.Response{Header: http.Header{}}}
	if retryAfter != "" {
		e.Response.Header.Set("Retry-After", retryAfter)
	}
	return e
}

var fastRetry = RetryConfig{MaxAttempts: 3, InitialInterval: time.Millisecond, MaxInterval: time.Millisecond, Multiplier: 1}

// The helpers classify errors by type, not by the text of the message: a 404
// whose text happens to hold "500" is a not-found error, not a server error.
func TestGetOrCreate_ClassifiesByType(t *testing.T) {
	notFoundWithDigits := errors.New("GET /inventory/managedObjects/15003: [404] no such object 500")
	calls := 0
	get := func(context.Context, string) (item, error) { calls++; return item{}, notFoundWithDigits }
	create := func(context.Context, item) (item, error) { t.Fatal("create must not run"); return item{}, nil }

	res, err := TryGetOrCreate(get, create, key, fastRetry)(context.Background(), item{Key: "a"})
	require.Error(t, err)
	assert.False(t, res.Retryable)
	assert.Equal(t, 1, calls, "an error with the digits of a status in its text is not retried")
}

func TestTryGetOrCreate_DoesNotResendACreateAfter500(t *testing.T) {
	creates := 0
	get := func(context.Context, string) (item, error) { return item{}, ErrNotFound }
	create := func(context.Context, item) (item, error) { creates++; return item{}, statusError(500, "") }

	res, err := TryGetOrCreate(get, create, key, fastRetry)(context.Background(), item{Key: "a"})
	require.Error(t, err)
	assert.False(t, res.Retryable, "the server may have created it")
	assert.Equal(t, 1, creates)
}

func TestTryGetOrCreate_ResendsACreateAfter503WithRetryAfter(t *testing.T) {
	creates := 0
	get := func(context.Context, string) (item, error) { return item{}, ErrNotFound }
	create := func(_ context.Context, v item) (item, error) {
		creates++
		if creates < 3 {
			return item{}, statusError(503, "1")
		}
		return v, nil
	}

	res, err := TryGetOrCreate(get, create, key, fastRetry)(context.Background(), item{Key: "a"})
	require.NoError(t, err)
	assert.Equal(t, StatusCreated, res.Status)
	assert.Equal(t, 3, creates, "the server said it did not process the request")
}

func TestTryGetOrCreate_ResendsALookupAfter503(t *testing.T) {
	gets := 0
	get := func(context.Context, string) (item, error) {
		gets++
		if gets == 1 {
			return item{}, statusError(503, "")
		}
		return item{Key: "a"}, nil
	}
	create := func(context.Context, item) (item, error) { t.Fatal("create must not run"); return item{}, nil }

	res, err := TryGetOrCreate(get, create, key, fastRetry)(context.Background(), item{Key: "a"})
	require.NoError(t, err)
	assert.Equal(t, StatusOK, res.Status)
	assert.Equal(t, 2, gets, "a GET is idempotent")
}

func TestUpsertWithConflictResolution_ClassifiesByType(t *testing.T) {
	t.Run("a 409 is retried", func(t *testing.T) {
		updates := 0
		get := func(context.Context, string) (item, error) { return item{Key: "a"}, nil }
		update := func(_ context.Context, v item) (item, error) {
			updates++
			if updates == 1 {
				return item{}, fmt.Errorf("update: %w", statusError(409, ""))
			}
			return v, nil
		}
		create := func(context.Context, item) (item, error) { t.Fatal("create must not run"); return item{}, nil }

		res, err := UpsertWithConflictResolution(get, update, create, key, 3)(context.Background(), item{Key: "a"})
		require.NoError(t, err)
		assert.Equal(t, StatusUpdated, res.Status)
		assert.Equal(t, 2, updates)
	})

	t.Run("an error with the text conflict is not a conflict", func(t *testing.T) {
		updates := 0
		get := func(context.Context, string) (item, error) { return item{Key: "a"}, nil }
		update := func(context.Context, item) (item, error) {
			updates++
			return item{}, errors.New("conflict in the message only")
		}
		create := func(context.Context, item) (item, error) { return item{}, nil }

		_, err := UpsertWithConflictResolution(get, update, create, key, 3)(context.Background(), item{Key: "a"})
		require.Error(t, err)
		assert.Equal(t, 1, updates)
	})

	t.Run("a lookup error whose text contains 500 is not retried", func(t *testing.T) {
		// a typed 404 is a not found (the helper creates); an error of
		// another type is classified by its type, never by digits in its text
		gets := 0
		get := func(context.Context, string) (item, error) {
			gets++
			return item{}, errors.New("GET /inventory/managedObjects/15003: [404] no managedObject for id 15003")
		}
		update := func(_ context.Context, v item) (item, error) { return v, nil }
		create := func(context.Context, item) (item, error) { t.Fatal("create must not run"); return item{}, nil }

		res, err := UpsertWithConflictResolution(get, update, create, key, 3)(context.Background(), item{Key: "a"})
		require.Error(t, err)
		assert.False(t, res.Retryable)
		assert.Equal(t, 1, gets)
	})

	t.Run("a lookup is not retried after the context ended", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
		defer cancel()
		<-ctx.Done()
		gets := 0
		get := func(ctx context.Context, _ string) (item, error) { gets++; return item{}, ctx.Err() }
		update := func(_ context.Context, v item) (item, error) { return v, nil }
		create := func(context.Context, item) (item, error) { return item{}, nil }

		_, err := UpsertWithConflictResolution(get, update, create, key, 3)(ctx, item{Key: "a"})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 1, gets)
		_, err = UpsertWithOptimisticLocking(get, update, create, key, func(item) string { return "" }, 3)(ctx, item{Key: "a"})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 2, gets)
	})

	t.Run("a temporary lookup error is retried", func(t *testing.T) {
		gets := 0
		get := func(context.Context, string) (item, error) {
			gets++
			if gets == 1 {
				return item{}, statusError(502, "")
			}
			return item{Key: "a"}, nil
		}
		update := func(_ context.Context, v item) (item, error) { return v, nil }
		create := func(context.Context, item) (item, error) { return item{}, nil }

		res, err := UpsertWithConflictResolution(get, update, create, key, 3)(context.Background(), item{Key: "a"})
		require.NoError(t, err)
		assert.Equal(t, StatusUpdated, res.Status)
		assert.Equal(t, 2, gets)
	})
}
