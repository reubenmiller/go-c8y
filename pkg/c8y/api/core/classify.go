package core

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
)

// IsTimeout reports whether err is a timeout: a context deadline, a network
// timeout, or an HTTP 408 Request Timeout or 504 Gateway Timeout response. A
// canceled context is not a timeout.
func IsTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return ErrHasStatus(err, http.StatusRequestTimeout, http.StatusGatewayTimeout)
}

// IsRateLimited reports whether err is an HTTP 429 Too Many Requests error.
// Error.RetryAfter tells how long the server asks to wait.
func IsRateLimited(err error) bool {
	return ErrHasStatus(err, http.StatusTooManyRequests)
}

// IsServerError reports whether err is an HTTP 5xx error response.
func IsServerError(err error) bool {
	var e Error
	return errors.As(err, &e) && e.Code >= 500 && e.Code < 600
}

// IsTemporary reports whether err is likely to go away when the request is sent
// again later: a timeout, a 429, a 5xx response, or a failure to connect
// (connection refused or reset, unknown host, an unexpected end of the
// connection). A canceled context, a certificate which can not be verified and
// the 4xx responses which say the request is wrong are not temporary.
func IsTemporary(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if IsTimeout(err) || IsRateLimited(err) || IsServerError(err) {
		return true
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrCircuitOpen) {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr)
}
