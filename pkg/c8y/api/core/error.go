package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"resty.dev/v3"
)

// ErrNoAuth2Provider is returned by the OAuth2 login when the tenant has no
// external OAuth2 provider configured. Callers which accept another login method
// use errors.Is to fall back to it.
var ErrNoAuth2Provider = errors.New("no external oauth2 provider configured")

// ErrEmptyID is the error of a request which was not sent because an
// identity it needs is empty: a blank path parameter (a service method called
// with an empty id), a path which still holds an unresolved {name} placeholder,
// or an empty reference which a resolver was asked to look up. Match it with
// errors.Is. It is never temporary (see IsTemporary), so sending the same call
// again fails the same way.
var ErrEmptyID = errors.New("empty id")

// ErrNoTotal is the error of a count request whose response has no total:
// the response lacks statistics.totalPages, so the count is unknown (and not
// 0). It is wrapped with the request URL; match it with errors.Is.
var ErrNoTotal = errors.New("response has no total (statistics.totalPages)")

// EmptyReference returns the error of a resolver for an empty reference of
// what ("device reference", "role reference"): its text is "empty <what>" and
// errors.Is(err, ErrEmptyID) is true.
func EmptyReference(what string) error {
	return emptyReferenceError("empty " + what)
}

// emptyReferenceError is the text of an empty reference which matches ErrEmptyID.
type emptyReferenceError string

func (e emptyReferenceError) Error() string { return string(e) }

// Is makes errors.Is(err, ErrEmptyID) true.
func (e emptyReferenceError) Is(target error) bool { return target == ErrEmptyID }

// ErrInvalidResponse is the error of a list whose response body is not valid
// JSON, for example a page which was cut off. A server which does not say how
// long its response is ends it by closing the connection, so half a page looks
// like a whole one. Match it with errors.Is.
var ErrInvalidResponse = errors.New("invalid response: the body is not valid JSON")

// circuitOpenError is the type of ErrCircuitOpen.
type circuitOpenError struct{}

func (circuitOpenError) Error() string {
	return "circuit breaker is open: the request was not sent because too many recent requests failed"
}

// Unwrap keeps the sentinel of the HTTP library matching (it is not part of
// the API).
func (circuitOpenError) Unwrap() error { return resty.ErrCircuitBreakerOpen }

// ErrCircuitOpen is the error of a request which the circuit breaker rejected
// without sending it (see api.CircuitBreakerOptions). Match it with errors.Is.
var ErrCircuitOpen error = circuitOpenError{}

// WrapCircuitOpen returns err so that errors.Is(err, ErrCircuitOpen) is true
// when err is the rejection of the circuit breaker of the HTTP library, and
// returns err otherwise.
func WrapCircuitOpen(err error) error {
	if err != nil && errors.Is(err, resty.ErrCircuitBreakerOpen) && !errors.Is(err, ErrCircuitOpen) {
		return fmt.Errorf("%w: %w", ErrCircuitOpen, err)
	}
	return err
}

// Error is the error of a request: the error response of the server, or a
// failure to get one.
//
// For an error response Code is the HTTP status, Type and Message are those of
// the server (e.g. "inventory/notFound"), MessageRaw is the response body and
// Response the HTTP response. When no response was received (a transport
// failure, a canceled request, an error which was not a request) Code is 0, no
// HTTP status is carried, Message is the text of the cause and Err is the cause
// (see [Error.Unwrap]).
//
// Use [errors.As] with *Error or Error to get it, [ErrHasStatus], the Is...
// helpers of the api package or errors.Is with the api.Err... values to
// classify it, and Method, Path, Header and RetryAfter for the request which
// failed. Do not match the text of Error: it is for people.
type Error struct {
	Response *http.Response `json:"-"`

	// Code is the HTTP status of the response, or 0 when there was none.
	Code int

	// Type is the error type of the server ("<resource>/<name>"), if it sent one.
	Type string

	// Message is the message of the server, or the text of the cause when
	// there was no response. It never includes Info.
	Message string

	// Info is the link to the description of the error which the server sends
	// (e.g. https://cumulocity.com/api/core/), if any.
	Info string

	// MessageRaw is the body of the error response.
	MessageRaw string

	// Err is the original error this wraps (e.g. a transport context deadline),
	// preserved so errors.Is/As can reach it — the Message string alone loses the
	// sentinel identity needed to classify timeouts and cancellations.
	Err error `json:"-"`

	ReceivedAt time.Time
	Duration   time.Duration
}

// Unwrap exposes the original wrapped error to errors.Is/errors.As, so callers
// can detect e.g. context.DeadlineExceeded behind a transport failure.
func (err Error) Unwrap() error {
	return err.Err
}

// APIError is the error-set returned by Cumulocity API when presented with an invalid request
type APIError struct {
	ErrorType string `json:"error,omitempty"`   // Error type formatted as "<<resource type>>/<<error name>>"". For example, an object not found in the inventory is reported as "inventory/notFound".
	Message   string `json:"message,omitempty"` // error message
	Info      string `json:"info,omitempty"`    // URL to an error description on the Internet.

	// Messages is used instead of Message by some services, for example the
	// Digital Twin Manager ({"messages": ["..."]}).
	Messages []string `json:"messages,omitempty"`

	// BulkRequest is set when the error belongs to one item of a request that
	// carries several items. See BatchError.
	BulkRequest *BulkRequestInfo `json:"bulkRequest,omitempty"`
}

// MessageText is the message of the error (Message, or Messages joined), without the info link.
func (r APIError) MessageText() string {
	if r.Message != "" {
		return r.Message
	}
	return strings.Join(r.Messages, "; ")
}

// Error returns the message of the platform and its info text, so that the error
// reads well in a log.
func (r APIError) Error() string {
	parts := []string{}
	if text := r.MessageText(); text != "" {
		parts = append(parts, text)
	}
	if r.Info != "" {
		parts = append(parts, r.Info)
	}
	return strings.Join(parts, " ")
}

// NewError creates an [Error] from an error, a string or a fmt.Stringer (Code
// is 0; an error is kept as Err). An *Error is returned as it is, nil gives nil.
// A *resty.Response is still accepted, as an internal detail until the HTTP core
// stops calling NewError with one: Code is then its HTTP status.
func NewError(err any) *Error {
	if err == nil {
		return nil
	}

	switch e := err.(type) {
	case *Error:
		return e
	case *resty.Response:
		apiError, ok := e.ResultError().(*APIError)

		if !ok {
			// If Build error manually if the APIError wasn't serialised
			message := e.String()
			if strings.HasPrefix(strings.TrimSpace(message), "<") {
				// HTML error page (e.g. from a proxy): not useful as a message
				message = http.StatusText(e.StatusCode())
			}
			wrappedErr := &Error{
				Code:       e.StatusCode(),
				Message:    message,
				MessageRaw: e.String(),
				Response:   e.RawResponse,
				Duration:   e.Duration(),
				ReceivedAt: e.ReceivedAt(),
			}
			if e.CascadeError != nil {
				wrappedErr.Message = e.CascadeError.Error()
			}
			return wrappedErr
		}

		// e.String() may be empty when response middleware (e.g. AutoParse)
		// already consumed the body. Fall back to marshalling the parsed error.
		raw := e.String()
		if raw == "" {
			if b, err := json.Marshal(apiError); err == nil {
				raw = string(b)
			}
		}

		return &Error{
			Code: e.StatusCode(),

			Type:       apiError.ErrorType,
			Message:    apiError.MessageText(),
			Info:       apiError.Info,
			MessageRaw: raw,
			Response:   e.RawResponse,
			Duration:   e.Duration(),
			ReceivedAt: e.ReceivedAt(),
		}
	case error:
		e = WrapCircuitOpen(e)
		return &Error{Message: e.Error(), Err: e}
	case string:
		return &Error{Message: e}
	case fmt.Stringer:
		return &Error{Message: e.String()}
	default:
		return &Error{Message: fmt.Sprintf("Unsupported type to Cumulocity Server.NewError: %s", reflect.TypeOf(e))}
	}
}

// Error returns the text of the error, for people (do not match it):
//
//	// not Go
//	GET /inventory/managedObjects: [400] inventory/badRequest: Invalid query
//
// The request (method and path) is only part of it for the error response of a
// request, and fields which are empty are left out. For an error without an
// HTTP response it is the text of the cause.
func (err Error) Error() string {
	var b strings.Builder
	if err.Response != nil && err.Response.Request != nil {
		if method, path := err.Method(), err.Path(); method != "" || path != "" {
			b.WriteString(strings.TrimSpace(method + " " + path))
			b.WriteString(": ")
		}
	}
	if err.Code > 0 {
		fmt.Fprintf(&b, "[%03d]", err.Code)
		if err.Type != "" {
			b.WriteString(" " + err.Type)
		}
		if err.Message != "" {
			b.WriteString(": " + err.Message)
		}
		return b.String()
	}
	if err.Type != "" {
		b.WriteString(err.Type)
		if err.Message != "" {
			b.WriteString(": ")
		}
	}
	b.WriteString(err.Message)
	return b.String()
}

// StatusCode returns the HTTP status of the error response, or 0 when the error
// has none.
func (err Error) StatusCode() int {
	return err.Code
}

// Method returns the HTTP method of the request which failed, e.g. "GET", or
// "" when it is not known. For a failure to send a request it is read from the
// cause (a *url.Error).
func (err Error) Method() string {
	if err.Response != nil && err.Response.Request != nil {
		return err.Response.Request.Method
	}
	var urlErr *url.Error
	if errors.As(err.Err, &urlErr) {
		return strings.ToUpper(urlErr.Op)
	}
	return ""
}

// Path returns the URL path of the request which failed, e.g.
// "/inventory/managedObjects" (no host, no query: those can hold secrets), or
// "" when it is not known.
func (err Error) Path() string {
	if err.Response != nil && err.Response.Request != nil && err.Response.Request.URL != nil {
		return err.Response.Request.URL.Path
	}
	var urlErr *url.Error
	if errors.As(err.Err, &urlErr) {
		if u, parseErr := url.Parse(urlErr.URL); parseErr == nil {
			return u.Path
		}
	}
	return ""
}

// Header returns the first value of a header of the error response (e.g.
// "Retry-After"), or "" when there is no such header or no response.
func (err Error) Header(key string) string {
	if err.Response == nil {
		return ""
	}
	return err.Response.Header.Get(key)
}

// RetryAfter returns how long the server asks to wait before the request is
// sent again (the Retry-After header of a 429 or 503 response, in seconds or
// as an HTTP date). ok is false when there is no usable header.
func (err Error) RetryAfter() (wait time.Duration, ok bool) {
	v := strings.TrimSpace(err.Header("Retry-After"))
	if v == "" {
		return 0, false
	}
	if seconds, parseErr := strconv.Atoi(v); parseErr == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second, true
	}
	if at, parseErr := http.ParseTime(v); parseErr == nil {
		return max(time.Until(at), 0), true
	}
	return 0, false
}

// Is reports whether target is an error with the same HTTP status, so
// errors.Is(err, api.ErrNotFound) matches every 404. An error without a status
// (Code 0) matches nothing.
func (err Error) Is(target error) bool {
	if x, ok := target.(interface{ StatusCode() int }); ok || errors.As(target, &x) {
		return err.StatusCode() != 0 && err.StatusCode() == x.StatusCode()
	}

	return false
}

// As makes errors.As work with both forms of the error: a chain which holds an
// *Error is also matched by a target of type *Error (an Error value) and the
// other way around.
func (err Error) As(target any) bool {
	switch t := target.(type) {
	case *Error:
		*t = err
		return true
	case **Error:
		cp := err
		*t = &cp
		return true
	}
	return false
}

// ErrNotFound returns a 404 Not Found [Error] with the given message.
// It is the counterpart to [IsNotFound] and produces the same error type
// as a real 404 response from the Cumulocity API.
func ErrNotFound(format string, args ...any) *Error {
	return &Error{Code: http.StatusNotFound, Message: fmt.Sprintf(format, args...)}
}

// IsNotFound indicates if err indicates a 404 Not Found error from the Cumulocity API.
func IsNotFound(err error) bool {
	return ErrHasStatus(err, http.StatusNotFound)
}

// ErrHasStatus checks if err is an error from the Cumulocity API, and whether it contains the given HTTP status code.
// More than one status code may be given.
// If len(code) == 0, err is nil or is not a [Error], ErrHasStatus will return false.
func ErrHasStatus(err error, code ...int) bool {
	if err == nil {
		return false
	}

	// Short-circuit if the caller did not provide any status codes.
	if len(code) == 0 {
		return false
	}

	var e Error
	if !errors.As(err, &e) {
		return false
	}
	ec := e.StatusCode()
	for _, c := range code {
		if ec == c {
			return true
		}
	}

	return false
}

// ErrTokenRevoked reports whether err is the platform telling that the token of
// the request is no longer valid (it was terminated, or it does not exist for
// the user any more). Sign in again to get a new token.
func ErrTokenRevoked(err any) bool {
	// Token '{uuid}' not present for user
	// Token is terminated
	if apiError, ok := err.(*APIError); ok {
		notPresent := regexp.MustCompile("(?i)^Token '[0-9a-z-]+' not present for user")
		if notPresent.MatchString(apiError.Message) {
			return true
		}

		tokenTerminated := regexp.MustCompile("(?i)^Token is terminated")
		if tokenTerminated.MatchString(apiError.Message) {
			return true
		}
	}
	return false
}

// DryRunID is the id of the value that a create returns in a dry run. The
// request is not sent, so no id was assigned: the value is built from the
// request body with this placeholder id, and Result.DryRun is true. Do not use
// it in a later call: it names no object on the platform.
const DryRunID = "dry-run"
