package api

import (
	"errors"
	"net/http"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
)

// ErrHasStatus reports whether err is an API error whose HTTP status is one of
// code.
func ErrHasStatus(err error, code ...int) bool {
	return core.ErrHasStatus(err, code...)
}

// IsNotFound reports whether err is a 404 Not Found error, including the "no
// result" error of the op package.
func IsNotFound(err error) bool {
	return core.IsNotFound(err)
}

// ErrNameNotFound matches (errors.Is) the error of a lookup by name which found
// nothing, for any resource. See [NameNotFound] for the resource and the name.
var ErrNameNotFound = core.ErrNameNotFound

// NameNotFoundError is the error of a lookup by name which found nothing.
type NameNotFoundError = core.NameNotFoundError

// LookupError marks an error which happened while a reference (a name, an
// external id, a query) was resolved to an id, as opposed to an error of the
// request the caller asked for. Use errors.As to find it, or [IsLookupError].
type LookupError = core.LookupError

// NameNotFound reports whether err is the error of a lookup by name which found
// nothing, and returns the kind of resource ("managed object") and the name.
func NameNotFound(err error) (resource, name string, ok bool) {
	return core.NameNotFound(err)
}

// IsLookupError reports whether err happened while a reference was being
// resolved to an id (see [LookupError]).
func IsLookupError(err error) bool {
	return core.IsLookupError(err)
}

// ErrAmbiguous matches (errors.Is) the error of a lookup which found more than
// one resource, for any resource. Use errors.As with [AmbiguousError] for the
// resource, the reference and the matches.
var ErrAmbiguous = core.ErrAmbiguous

// AmbiguousError is the error of a lookup which matched more than one resource,
// so a reference could not be resolved to a single id.
type AmbiguousError = core.AmbiguousError

// ErrWrongKind matches (errors.Is) the error of a reference which names an object
// of another kind, e.g. the external id of a group where a device is needed.
var ErrWrongKind = core.ErrWrongKind

// WrongKindError is the error of an "ext:" reference whose managed object is not
// of the kind which is looked up. It has the id of the object.
type WrongKindError = core.WrongKindError

// IsAmbiguous reports whether err happened because a reference (a name, a
// query) matched more than one resource (see [AmbiguousError]).
func IsAmbiguous(err error) bool {
	return core.IsAmbiguous(err)
}

// IsUnauthorized reports whether err is an HTTP 401 error.
func IsUnauthorized(err error) bool {
	return core.ErrHasStatus(err, http.StatusUnauthorized)
}

// IsForbidden reports whether err is a 403 Forbidden error.
func IsForbidden(err error) bool {
	return core.ErrHasStatus(err, http.StatusForbidden)
}

// IsConflict reports whether err is a 409 Conflict error.
func IsConflict(err error) bool {
	return core.ErrHasStatus(err, http.StatusConflict)
}

// IsTimeout reports whether err is a timeout: a context deadline, a network
// timeout, or an HTTP 408 or 504 response. A canceled context is not a timeout.
func IsTimeout(err error) bool {
	return core.IsTimeout(err)
}

// IsRateLimited reports whether err is a 429 Too Many Requests error. See
// [Error.RetryAfter] for how long the server asks to wait.
func IsRateLimited(err error) bool {
	return core.IsRateLimited(err)
}

// IsServerError reports whether err is an HTTP 5xx error response.
func IsServerError(err error) bool {
	return core.IsServerError(err)
}

// IsTemporary reports whether sending the request again later may succeed: a
// timeout, a 429, a 5xx response, a failure to connect, or a request which the
// circuit breaker rejected ([ErrCircuitOpen]). A canceled context,
// a certificate which can not be verified and 4xx responses which say the
// request is wrong are not temporary.
func IsTemporary(err error) bool {
	return core.IsTemporary(err)
}

// ErrCircuitOpen is the error of a request which the circuit breaker rejected
// without sending it. The circuit breaker is off unless
// [CircuitBreakerOptions].Enabled is true. Match it with errors.Is; the
// request may succeed when it is sent again after
// [CircuitBreakerOptions].ResetTimeout ([IsTemporary] is true).
var ErrCircuitOpen = core.ErrCircuitOpen

// ErrEmptyID is the error of a call which failed before a request was sent
// because an identity it needs is empty or blank: a path parameter, an
// unresolved {name} placeholder of the path, or an empty reference. Match it
// with errors.Is. It is never temporary, so Retryable of the result is false for it.
var ErrEmptyID = core.ErrEmptyID

// StatusCode returns the HTTP status code carried by err (or an error it
// wraps). The second result is false when err has no HTTP status, for example
// a transport failure or a validation error.
func StatusCode(err error) (int, bool) {
	var e core.Error
	if errors.As(err, &e) && e.Code >= 100 && e.Code < 600 {
		return e.Code, true
	}
	return 0, false
}

// Error is the error of a request, see [core.Error]. errors.As finds it as
// *Error or as Error.
type Error = core.Error

// The errors below match (errors.Is) every error with the same HTTP status,
// whatever its message, e.g. errors.Is(err, api.ErrConflict). Cumulocity
// documents the statuses at https://cumulocity.com/api/core/#section/Error-reporting.
var (
	// ErrBadRequest matches HTTP 400: the request was unacceptable, often due to a missing or invalid parameter.
	ErrBadRequest = Error{Code: 400}

	// ErrUnauthorized matches HTTP 401: authentication has failed, or credentials were required but not provided.
	ErrUnauthorized = Error{Code: 401}

	// ErrForbidden matches HTTP 403: the credentials are valid but do not give access to the resource.
	ErrForbidden = Error{Code: 403}

	// ErrMethodNotAllowed matches HTTP 405: the HTTP method cannot be used on this resource (for example, using PUT on a read-only resource).
	ErrMethodNotAllowed = Error{Code: 405}

	// ErrNotAcceptable matches HTTP 406: the server could not produce a response matching the list of accepted types defined in the request.
	ErrNotAcceptable = Error{Code: 406}

	// ErrConflict matches HTTP 409: the data is correct but it breaks some constraints (for example, the application version limit is exceeded).
	ErrConflict = Error{Code: 409}

	// ErrUnprocessableEntity matches HTTP 422: the data was sent in a valid form but cannot be processed: a query
	// could not be understood, the resource cannot be updated, or mandatory
	// fields are missing on the executed operation.
	ErrUnprocessableEntity = Error{Code: 422}

	// ErrTooManyRequests matches HTTP 429: too many requests were sent. See [Error.RetryAfter].
	ErrTooManyRequests = Error{Code: 429}

	// ErrServer500 matches HTTP 500: something went wrong on Cumulocity's end.
	ErrServer500 = Error{Code: 500}

	// ErrServer501 matches HTTP 501: the server does not support the requested functionality.
	ErrServer501 = Error{Code: 501}

	// ErrServer502 matches HTTP 502: a gateway received an invalid response.
	ErrServer502 = Error{Code: 502}

	// ErrServer503 matches HTTP 503: the service is unavailable, usually temporarily.
	ErrServer503 = Error{Code: 503}
)
