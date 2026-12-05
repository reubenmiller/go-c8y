package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"regexp"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	resty "resty.dev/v3"
)

var (
	// The network errors which are never retried because they will not go away
	// (the same ones the go-retryablehttp default policy excludes).
	regexErrTooManyRedirects = regexp.MustCompile(`stopped after \d+ redirects\z`)
	regexErrScheme           = regexp.MustCompile(`unsupported protocol scheme`)
	regexErrInvalidHeader    = regexp.MustCompile(`invalid header`)
)

// idempotentMethods are the methods which RetryOptions.RetryNonIdempotent does
// not need to be set for.
var idempotentMethods = map[string]struct{}{
	http.MethodGet:     {},
	http.MethodHead:    {},
	http.MethodOptions: {},
	http.MethodPut:     {},
	http.MethodDelete:  {},
}

// shouldRetry is the retry rule of the client, see RetryOptions. It decides
// whether a failed attempt (a transport error, or a response with a failure
// status) is sent again; the number of retries is limited by RetryOptions.Count
// and the 401 token renewal is handled by tokenRenewalRetry.
//
//   - GET, HEAD, OPTIONS, PUT and DELETE are retried on a network error (except
//     certificate errors, too many redirects, an invalid scheme or header), on
//     429 and on 5xx except 501.
//   - POST and PATCH are retried only on 429 and on 503 with a Retry-After
//     header, unless nonIdempotent is true: they then follow the rule above.
//   - A request whose error response carries a "bulkRequest" object (a batch
//     request, see core.BatchError) is never retried.
func shouldRetry(res *resty.Response, err error, nonIdempotent bool) bool {
	if res == nil || res.Request == nil {
		return false
	}
	if isBatchErrorResponse(res) {
		return false
	}
	_, idempotent := idempotentMethods[res.Request.Method]
	idempotent = idempotent || nonIdempotent

	// No response: the request failed on the network.
	if res.RawResponse == nil {
		if err == nil || !idempotent {
			return false
		}
		return isRetryableNetworkError(res.Request.Context(), err)
	}

	status := res.StatusCode()
	switch {
	case status == http.StatusTooManyRequests:
		return true
	case status == http.StatusNotImplemented || status < 500 || status > 599:
		return false
	case idempotent:
		return true
	default:
		return status == http.StatusServiceUnavailable && res.Header().Get("Retry-After") != ""
	}
}

// isBatchErrorResponse reports whether the error body of the response names a
// batch item ("bulkRequest"): part of the request may have been written, so it
// must not be sent again (requirement "Batch requests are never retried
// automatically").
func isBatchErrorResponse(res *resty.Response) bool {
	apiErr, ok := res.ResultError().(*core.APIError)
	return ok && apiErr != nil && apiErr.BulkRequest != nil
}

// isRetryableNetworkError reports whether a failed attempt without a response
// may succeed when sent again. A canceled or expired context of the request,
// certificate errors, too many redirects and an invalid URL scheme or header
// never will.
func isRetryableNetworkError(ctx context.Context, err error) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var certVerify *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &certVerify) || errors.As(err, &unknownAuthority) ||
		errors.As(err, &hostname) || errors.As(err, &invalid) {
		return false
	}
	msg := err.Error()
	return !regexErrTooManyRedirects.MatchString(msg) &&
		!regexErrScheme.MatchString(msg) &&
		!regexErrInvalidHeader.MatchString(msg)
}
