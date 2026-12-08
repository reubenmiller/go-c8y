package op

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/retryrule"
)

type contextKey string

// ErrNotFound is returned when an operation finds no result (for example
// [Result.First] on an empty collection). It is a 404 [core.Error], so
// errors.Is(err, api.ErrNotFound) is true for it, and errors.Is(err,
// op.ErrNotFound) is also true for a real 404 response.
var ErrNotFound error = &core.Error{Code: http.StatusNotFound, Type: "NoResult", Message: "resource not found"}

// GetFunc retrieves a resource by key
type GetFunc[T any] func(ctx context.Context, key string) (T, error)

// CreateFunc creates a new resource
type CreateFunc[T any] func(ctx context.Context, obj T) (T, error)

// FindFunc searches for resources matching a predicate
type FindFunc[T any] func(ctx context.Context, predicate func(T) bool) ([]T, error)

// KeyFunc extracts a key from a resource
type KeyFunc[T any] func(T) string

// GetOrCreate retrieves a resource or creates it if not found
// Returns Result with StatusOK if found, StatusCreated if created
func GetOrCreate[T any](
	getter GetFunc[T],
	creator CreateFunc[T],
	keyFunc KeyFunc[T],
) func(context.Context, T) (Result[T], error) {
	return func(ctx context.Context, obj T) (Result[T], error) {
		start := time.Now()
		key := keyFunc(obj)
		return getElseCreate(ctx, getter, creator, key, obj, start, func(existing T) (Result[T], error) {
			return WithDuration(OK(existing, map[string]any{
				"key":    key,
				"cached": false,
			}), time.Since(start)), nil
		})
	}
}

// getElseCreate gets the resource with the key and passes it to found. If
// it does not exist, obj is created instead.
func getElseCreate[T any](
	ctx context.Context,
	getter GetFunc[T],
	creator CreateFunc[T],
	key string,
	obj T,
	start time.Time,
	found func(existing T) (Result[T], error),
) (Result[T], error) {
	existing, err := getter(ctx, key)
	if err == nil {
		return found(existing)
	}
	if !errors.Is(err, ErrNotFound) {
		return failedLookup[T](err)
	}
	created, err := creator(ctx, obj)
	if err != nil {
		return failedWrite[T](err)
	}
	return WithDuration(Created(created, map[string]any{
		"key": key,
	}), time.Since(start)), nil
}

// failedLookup returns the failed result of a lookup (the getter or the
// finder, a GET): Retryable when sending it again is safe and may succeed
// (retryrule.Resendable for an idempotent request).
func failedLookup[T any](err error) (Result[T], error) {
	return Failed[T](err, retryrule.Resendable(err, true)), err
}

// failedWrite returns the failed result of a creator or an updater. The helper
// does not know the method: a create is a POST and an update may be a PUT or
// a POST, so it assumes the request is not idempotent, which is the safe side.
// The result is Retryable only when the server did not process the request
// (429, 503 with Retry-After, open circuit, refused connection), so
// TryGetOrCreate does not send a create again after a 500.
func failedWrite[T any](err error) (Result[T], error) {
	return Failed[T](err, retryrule.Resendable(err, false)), err
}

// GetOrCreateWithFind uses a find operation instead of get by key
// Useful when searching by non-unique criteria
func GetOrCreateWithFind[T any](
	finder FindFunc[T],
	creator CreateFunc[T],
	matcher func(T) bool,
) func(context.Context, T) (Result[T], error) {
	return func(ctx context.Context, obj T) (Result[T], error) {
		start := time.Now()

		// Try to find matching resource
		found, err := finder(ctx, matcher)
		if err != nil {
			return failedLookup[T](err)
		}

		// If found, return first match
		if len(found) > 0 {
			return WithDuration(OK(found[0], map[string]any{
				"matchCount": len(found),
			}), time.Since(start)), nil
		}

		// Not found, create it
		created, err := creator(ctx, obj)
		if err != nil {
			return failedWrite[T](err)
		}

		return WithDuration(Created(created), time.Since(start)), nil
	}
}

// GetOrCreateIdempotent wraps GetOrCreate with idempotency guarantees
// Uses idempotency key to prevent duplicate creates on retry
func GetOrCreateIdempotent[T any](
	getter GetFunc[T],
	creator CreateFunc[T],
	keyFunc KeyFunc[T],
	idempotencyKey string,
) func(context.Context, T) (Result[T], error) {
	return func(ctx context.Context, obj T) (Result[T], error) {
		// Add idempotency key to context if provided
		if idempotencyKey != "" {
			// Store in context for use by HTTP layer
			ctx = context.WithValue(ctx, contextKey("X-Idempotency-Key"), idempotencyKey)
		}

		fn := GetOrCreate(getter, creator, keyFunc)
		result, err := fn(ctx, obj)

		if err == nil {
			result.Idempotent = true
		}

		return result, err
	}
}

// TryGetOrCreate attempts get-or-create with retry logic
func TryGetOrCreate[T any](
	getter GetFunc[T],
	creator CreateFunc[T],
	keyFunc KeyFunc[T],
	retryConfig RetryConfig,
) func(context.Context, T) (Result[T], error) {
	baseFunc := GetOrCreate(getter, creator, keyFunc)

	return func(ctx context.Context, obj T) (Result[T], error) {
		var lastResult Result[T]
		var lastErr error
		interval := retryConfig.InitialInterval

		for attempt := 0; attempt < retryConfig.MaxAttempts; attempt++ {
			result, err := baseFunc(ctx, obj)

			if err == nil {
				return WithAttempts(result, attempt+1), nil
			}

			lastResult = result
			lastErr = err

			// Check if retryable
			if !result.Retryable {
				return result, err
			}

			// Wait before retry
			if attempt < retryConfig.MaxAttempts-1 {
				sleepDuration := calculateBackoff(interval, retryConfig.MaxInterval, retryConfig.Multiplier, retryConfig.Jitter)

				select {
				case <-time.After(sleepDuration):
				case <-ctx.Done():
					return lastResult, ctx.Err()
				}

				interval = time.Duration(float64(interval) * retryConfig.Multiplier)
			}
		}

		return WithAttempts(lastResult, retryConfig.MaxAttempts), lastErr
	}
}

// GetOrCreateR is a Result-based get-or-create pattern
// finder returns (result, found) - if found is true, returns the result
// creator is only called if finder returns found=false
// Automatically sets Meta["found"] to indicate if resource was found or created
func GetOrCreateR[T any](
	ctx context.Context,
	finder func(context.Context) (Result[T], bool),
	creator func(context.Context) Result[T],
) Result[T] {
	// Try to find existing resource
	result, found := finder(ctx)
	if found {
		if result.Meta == nil {
			result.Meta = make(map[string]any)
		}
		result.Meta["found"] = true
		return result
	}

	// Not found, create it
	createResult := creator(ctx)
	if createResult.Meta == nil {
		createResult.Meta = make(map[string]any)
	}
	createResult.Meta["found"] = false
	return createResult
}
