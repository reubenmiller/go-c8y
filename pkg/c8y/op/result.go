package op

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// Status represents the outcome of an operation
type Status string

const (
	// StatusOK means an existing resource was retrieved.
	StatusOK Status = "OK"
	// StatusCreated means a new resource was created.
	StatusCreated Status = "Created"
	// StatusUpdated means an existing resource was modified.
	StatusUpdated Status = "Updated"
	// StatusNoContent means the response does not contain any content.
	StatusNoContent Status = "NoContent"
	// StatusSkipped means the operation was skipped, for example an update which
	// would change nothing.
	StatusSkipped Status = "Skipped"
	// StatusDuplicate means the resource already exists (a conflict).
	StatusDuplicate Status = "Duplicate"
	// StatusNoMatch means no match was found.
	StatusNoMatch Status = "NoMatch"
	// StatusFailed means the operation failed.
	StatusFailed Status = "Failed"
	// StatusPartial means part of a batch request was written before it failed (see
	// core.BatchError).
	StatusPartial Status = "Partial"
)

// Result wraps operation results with comprehensive metadata.
//
// Unlike the standard Go `value, err := f()` idiom, Result carries additional
// context that is useful for observability and advanced control flow: HTTP status
// code, operation duration, retry/idempotency flags, arbitrary metadata, the
// originating HTTP request (for dry-run inspection), and deferred execution
// support.
//
// For callers who only need the data and error, [Result.Unwrap] provides the
// standard two-value form:
//
//	alarm, err := client.Alarms.Get(ctx, id, alarms.GetOptions{}).Unwrap()
//
// See docs/API_DESIGN.md §"Result Type" for the full design rationale.
type Result[T any] struct {
	Data       T      // The actual result data
	Status     Status // Operation outcome
	HTTPStatus int    // HTTP status of the response; 0 when no request was sent or no response came (see IgnoreStatusCodes)
	Err        error  // Error if operation failed

	// Operation characteristics
	// Retryable reports whether sending the same request again is safe and may
	// succeed: a temporary error of an idempotent request, or of any request
	// the server did not process (429, 503 with Retry-After, an open circuit, a
	// refused connection). A POST or PATCH that failed with a 5xx or a timeout
	// is not Retryable, because Cumulocity may have processed it. api.IsTemporary(Err)
	// gives the plain classification.
	Retryable bool
	// Idempotent reports that sending the request twice has the effect of
	// sending it once (GET, PUT, DELETE, ... and operations made so by
	// IgnoreNotFound or get-or-create). It is what lets Retryable be true for
	// a 5xx or a timeout.
	Idempotent bool
	Meta       Meta // Additional metadata (collection statistics: see the Meta accessors)

	// Operation tracking
	Attempts  int           // Times the request was sent, the first attempt included (3 after two retries); 0 when not sent (dry run). A get-or-create reports the Attempts of its last request (the create, or the read of the found object)
	Duration  time.Duration // Total operation duration
	RequestID string        // The X-Request-ID response header; empty when the server sent none
	Timestamp time.Time     // When the operation completed

	// Request details for inspection (e.g., dry run, debugging)
	Request *http.Request // The HTTP request that was (or would be) sent

	// DryRun is true when the request was prepared in dry-run mode
	// (api.WithDryRun) and not sent. Without api.WithMockResponses the result
	// has Status StatusSkipped and the zero value as Data; with mock responses
	// Data holds the mock response. Request holds the request.
	DryRun bool

	// Response is the raw response body exactly as received from the server.
	// It is retained for collection results so callers can access the full
	// envelope (items array, statistics, paging links) rather than the plucked
	// items in Data, and for the child references of the inventory, whose Data is
	// the child. Empty when Data already holds the whole body.
	Response []byte

	// Header holds the response headers. It is set by Client.Request, which
	// returns the response as is; typed service methods leave it nil.
	Header http.Header

	// Deferred execution support
	executor func(context.Context) Result[T] // Function to execute the actual operation
}

// OK creates a successful result for retrieved resource
func OK[T any](data T, meta ...map[string]any) Result[T] {
	r := Result[T]{
		Data:      data,
		Status:    StatusOK,
		Timestamp: time.Now(),
		Meta:      make(map[string]any),
	}
	if len(meta) > 0 && meta[0] != nil {
		r.Meta = meta[0]
	}
	return r
}

// Created creates a result for newly created resource
func Created[T any](data T, meta ...map[string]any) Result[T] {
	r := Result[T]{
		Data:       data,
		Status:     StatusCreated,
		HTTPStatus: 201,
		Idempotent: false,
		Timestamp:  time.Now(),
		Meta:       make(map[string]any),
	}
	if len(meta) > 0 && meta[0] != nil {
		r.Meta = meta[0]
	}
	return r
}

// Updated creates a result for updated resource
func Updated[T any](data T, meta ...map[string]any) Result[T] {
	r := Result[T]{
		Data:       data,
		Status:     StatusUpdated,
		HTTPStatus: 200,
		Timestamp:  time.Now(),
		Meta:       make(map[string]any),
	}
	if len(meta) > 0 && meta[0] != nil {
		r.Meta = meta[0]
	}
	return r
}

// NoContent returns the result of a request which succeeded and returned no
// body, with the status StatusNoContent. The optional meta is the metadata of
// the result.
func NoContent[T any](data T, meta ...map[string]any) Result[T] {
	r := Result[T]{
		Data:       data,
		Status:     StatusNoContent,
		HTTPStatus: http.StatusNoContent,
		Idempotent: false,
		Timestamp:  time.Now(),
		Meta:       make(map[string]any),
	}
	if len(meta) > 0 && meta[0] != nil {
		r.Meta = meta[0]
	}
	return r
}

// Skipped creates a result for skipped operation
func Skipped[T any](data T, reason string) Result[T] {
	return Result[T]{
		Data:       data,
		Status:     StatusSkipped,
		Idempotent: true,
		Timestamp:  time.Now(),
		Meta: map[string]any{
			"reason": reason,
		},
	}
}

// Duplicate creates a result for duplicate/conflict scenarios
func Duplicate[T any](data T, meta ...map[string]any) Result[T] {
	r := Result[T]{
		Data:       data,
		Status:     StatusDuplicate,
		HTTPStatus: 409,
		Idempotent: true,
		Timestamp:  time.Now(),
		Meta:       make(map[string]any),
	}
	if len(meta) > 0 && meta[0] != nil {
		r.Meta = meta[0]
	}
	return r
}

// NoMatch returns a result for "not found", though generally this is not an error.
func NoMatch[T any](meta ...map[string]any) Result[T] {
	var zero T
	r := Result[T]{
		Data:       zero,
		Status:     StatusNoMatch,
		Idempotent: true,
		Timestamp:  time.Now(),
		Meta:       make(map[string]any),
	}
	if len(meta) > 0 && meta[0] != nil {
		r.Meta = meta[0]
	}
	return r
}

// Failed creates a failed result with error
func Failed[T any](err error, retryable bool) Result[T] {
	var zero T
	return Result[T]{
		Data:      zero,
		Status:    StatusFailed,
		Err:       err,
		Retryable: retryable,
		Timestamp: time.Now(),
		Meta:      make(map[string]any),
	}
}

// FailedWithStatus creates a failed result of a request which got an HTTP
// status, or which is reported with one (the not-found error of a lookup that
// found nothing). It is Failed with HTTPStatus set. Callers copy Attempts,
// Duration, RequestID and Meta from the call it stands for.
func FailedWithStatus[T any](err error, httpStatus int, retryable bool) Result[T] {
	r := Failed[T](err, retryable)
	r.HTTPStatus = httpStatus
	return r
}

// IsDeferred returns true if r has deferred execution: it was built with
// api.WithDeferredExecution and Execute has not run it yet. It is a function
// and not a method of Result to keep the method set small (see the package
// documentation).
func IsDeferred[T any](r Result[T]) bool {
	return r.executor != nil
}

// Execute runs the deferred operation if present, otherwise returns self
// This allows: prepared := client.Events.Delete(ctx, id, events.DeleteOptions{}); result := prepared.Execute(ctx)
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (r Result[T]) Execute(ctx context.Context) Result[T] {
	if r.executor != nil {
		return r.executor(ctx)
	}
	return r // Already executed
}

// IgnoreNotFound clears the error if the request got a 404 Not Found, or if
// the reference of the request resolved to nothing (a name, an external id or
// a query which matches no resource: core.IsNotFound is true for the error).
// This is the opt-in for idempotent DELETE, unassign and unsubscribe calls
// where a missing resource means the desired state is reached. A service
// method never does this on its own (rule R10).
// The result will have StatusSkipped and Idempotent: true, and keeps its
// HTTPStatus and Request.
//
// Example:
//
//	deleteResult := client.Events.Delete(ctx, id, events.DeleteOptions{}).IgnoreNotFound()
//	if deleteResult.Err != nil {
//	    // Only real errors, not 404s
//	}
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (r Result[T]) IgnoreNotFound() Result[T] {
	if r.HTTPStatus == 404 || (r.Err != nil && core.IsNotFound(r.Err)) {
		r.Err = nil
		r.Status = StatusSkipped
		r.Idempotent = true
		r = WithMeta(r, "ignoredStatus", 404)
	}
	return r
}

// IgnoreConflict clears the error if the request got a 409 Conflict: the
// HTTPStatus is 409 or the error carries the status 409 (a result which a test
// fake built with op.Failed(api.ErrConflict, false) has no HTTPStatus).
// This is the opt-in for idempotent create, assign and subscribe calls where a
// 409 means the resource already exists (desired state achieved). A service
// method never does this on its own (rule R10).
// The result will have StatusDuplicate and Idempotent: true.
//
// Example:
//
//	subscribeResult := client.Notification2.Create(ctx, notification2.CreateOptions{}).IgnoreConflict()
//	if subscribeResult.Err != nil {
//	    // Only real errors, not 409s
//	}
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (r Result[T]) IgnoreConflict() Result[T] {
	if r.HTTPStatus == 409 || core.ErrHasStatus(r.Err, 409) {
		r.Err = nil
		r.Status = StatusDuplicate
		r.Idempotent = true
		r = WithMeta(r, "ignoredStatus", 409)
	}
	return r
}

// IgnoreStatusCodes clears the error if the HTTP status is one of codes. The
// Status becomes StatusDuplicate for 409 and StatusSkipped for any other code,
// and Idempotent is set, like IgnoreNotFound and IgnoreConflict do.
//
// It matches HTTPStatus and the status the error carries (core.ErrHasStatus),
// so a result which a test fake built with op.Failed and an error of that
// status matches too. A name, an external id or a query which matched no
// resource fails before a request is sent (HTTPStatus 0), but its error has the
// status 404, so 404 matches it, as IgnoreNotFound does.
//
//	result := op.IgnoreStatusCodes(client.Events.Update(ctx, id, events.UpdateOptions{Body: data}), 404, 409)
//
// It is a function and not a method of Result to keep the method set small
// (see the package documentation). Not inlined, see
// pkg/c8y/internal/compilecost.
//
//go:noinline
func IgnoreStatusCodes[T any](r Result[T], codes ...int) Result[T] {
	for _, code := range codes {
		if r.HTTPStatus == code || core.ErrHasStatus(r.Err, code) {
			r.Err = nil
			r.Status = StatusSkipped
			if code == http.StatusConflict {
				r.Status = StatusDuplicate
			}
			r.Idempotent = true
			r = WithMeta(r, "ignoredStatus", code)
			break
		}
	}
	return r
}

// IsSuccess reports whether the operation succeeded: no error, and a Status
// which stands for a 2xx response (StatusOK, StatusCreated, StatusUpdated,
// StatusNoContent) or an operation that was skipped because there was nothing
// to do or it was not executed (StatusSkipped: idempotent no-op, ignored 404,
// dry run).
//
// StatusDuplicate (409), StatusNoMatch, StatusPartial and StatusFailed are not
// success, and neither is a result with a non-nil Err or an empty Status (a
// deferred result which has not been executed yet).
//
// It is a function and not a method of Result to keep the method set small
// (see the package documentation). Not inlined, see
// pkg/c8y/internal/compilecost.
//
//go:noinline
func IsSuccess[T any](r Result[T]) bool {
	if r.Err != nil {
		return false
	}
	switch r.Status {
	case StatusOK, StatusCreated, StatusUpdated, StatusNoContent, StatusSkipped:
		return true
	}
	return false
}

// Unwrap returns the data and error in the standard Go two-value form,
// allowing Result to be used with the familiar idiom:
//
//	value, err := client.Alarms.Get(ctx, id, alarms.GetOptions{}).Unwrap()
//
// Use this when you only need data and error and don't require the additional
// metadata (HTTPStatus, Duration, Meta, etc.) carried by Result.
func (r Result[T]) Unwrap() (T, error) {
	return r.Data, r.Err
}

// First returns the first decoded item from a collection result.
// Returns [ErrNotFound] if the collection is empty, or the result's own error
// if the request itself failed.
//
//	first, err := collection.First()
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (r Result[T]) First() (T, error) {
	for item, err := range r.Items() {
		return item, err
	}
	return *new(T), ErrNotFound
}

// Items returns an iterator over the decoded items in a collection result.
// Each iteration yields an item and any decoding error.
//
// This is designed to work directly with range loops without needing to import
// additional packages. For the first item only, use [Result.First]:
//
//	for item, err := range collection.Items() { fmt.Println(item, err) }
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (r Result[T]) Items() iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		if r.Err != nil {
			yield(*new(T), r.Err)
			return
		}
		if iterable, ok := any(r.Data).(types.CollectionIterator); ok {
			for item := range iterable.IterBytes() {
				var decoded T
				if err := json.Unmarshal(item.Bytes(), &decoded); err != nil {
					if !yield(*new(T), err) {
						return
					}
					continue
				}
				if !yield(decoded, nil) {
					return
				}
			}
		}
	}
}

// Combine merges two results, preferring errors
func Combine[T, U, V any](r1 Result[T], r2 Result[U], fn func(T, U) V) Result[V] {
	if r1.Err != nil {
		return Result[V]{
			Status:    r1.Status,
			Err:       r1.Err,
			Timestamp: time.Now(),
		}
	}
	if r2.Err != nil {
		return Result[V]{
			Status:    r2.Status,
			Err:       r2.Err,
			Timestamp: time.Now(),
		}
	}

	return Result[V]{
		Data:      fn(r1.Data, r2.Data),
		Status:    StatusOK,
		Timestamp: time.Now(),
	}
}

// Unwrapper is a constraint for types that can provide their raw bytes
type Unwrapper interface {
	Bytes() []byte
}

// Single converts a Result containing a single item into an iterator that yields
// either the item (if successful) or an error (if the operation failed).
//
// This is designed for pipeline composition where you need to convert single
// operation results into the Seq2[T, error] iterator form.
//
// Example:
//
//	result := client.Operations.Update(ctx, id, operations.UpdateOptions{Body: data})
//	for op, err := range op.Single(result) {
//	    if err != nil {
//	        log.Printf("update failed: %v", err)
//	        continue
//	    }
//	    fmt.Printf("Updated: %s\n", op.ID())
//	}
func Single[T any](r Result[T]) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		if r.Err != nil {
			yield(*new(T), r.Err)
			return
		}
		yield(r.Data, nil)
	}
}

// SingleWithItem converts a Result containing a single item into an iterator,
// preserving the original item when there's an error. This is useful for error
// correlation in pipelines where you need to know which item failed.
//
// When the Result has an error, original is yielded instead of a zero-value.
// This allows OnError callbacks to access the actual item that was being processed.
//
// Example in a pipeline:
//
//	pipeline.Expand(ops, func(operation jsonmodels.Operation) iter.Seq2[jsonmodels.Operation, error] {
//	    result := client.Operations.Update(ctx, operation.ID(), operations.UpdateOptions{Body: updates})
//	    // If update fails, 'operation' (not zero-value) will be available in OnError
//	    return op.SingleWithItem(operation, result)
//	})
func SingleWithItem[T any](original T, r Result[T]) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		if r.Err != nil {
			yield(original, r.Err)
			return
		}
		yield(r.Data, nil)
	}
}

// ToSlice converts an iterator to a slice, collecting all items.
// Returns the slice and the first error encountered (if any).
// Stops iteration on first error.
//
// Example:
//
//	alarms, err := op.ToSlice(alarmCollection.Items())
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Found %d alarms\n", len(alarms))
func ToSlice[T any](items iter.Seq2[T, error]) ([]T, error) {
	var result []T
	for item, err := range items {
		if err != nil {
			return result, err
		}
		result = append(result, item)
	}
	return result, nil
}
