package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"regexp"
	"syscall"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/retryrule"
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
//     request, see core.BatchError) is never retried: some items may be
//     written. Other batch requests follow the rule of a POST, also the bulk
//     update of managed objects, which is a PUT (retryrule.BulkUpdate).
//   - A refused connection and an unknown host are retried only with an
//     explicit count (see isDialRefused).
//   - A 429 or 503 whose Retry-After is longer than retryAfterMax (when it is
//     not negative) is not retried: the response is the result.
//
// A refused connection and a host name that does not resolve are retried only
// when retryDial is true (an explicit RetryOptions.Count above 0).
func shouldRetry(res *resty.Response, err error, nonIdempotent, retryDial bool, retryAfterMax time.Duration) bool {
	retry := retryRule(res, err, nonIdempotent, retryDial, retryAfterMax)
	if retry {
		recordLastAttempt(res, err)
	}
	return retry
}

func retryRule(res *resty.Response, err error, nonIdempotent, retryDial bool, retryAfterMax time.Duration) bool {
	if res == nil || res.Request == nil {
		return false
	}
	if isBatchErrorResponse(res) {
		return false
	}
	if wait, ok := retryAfterWait(res); ok && retryAfterMax >= 0 && wait > retryAfterMax {
		return false
	}
	_, idempotent := idempotentMethods[res.Request.Method]
	idempotent = idempotent && !retryrule.BulkUpdate(res.Request.Method, res.Request.Header.Get("Content-Type"))
	idempotent = idempotent || nonIdempotent

	// No response: the request failed on the network.
	if res.RawResponse == nil {
		if err == nil || !idempotent {
			return false
		}
		if !retryDial && isDialRefused(err) {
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
// must not be sent again (requirement "Batch requests are retried only when
// nothing was processed").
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

// wsaeconnrefused is WSAECONNREFUSED, the Windows value of a refused connection;
// syscall.ECONNREFUSED is a different number there.
const wsaeconnrefused = syscall.Errno(10061)

// isDialRefused reports whether the connection was refused or the host name
// does not resolve. Nothing was sent, but the error stays until the platform or
// the name is there, so the default retry count does not wait for it.
func isDialRefused(err error) bool {
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaeconnrefused) {
		return true
	}
	var dns *net.DNSError
	return errors.As(err, &dns) && dns.IsNotFound
}

const (
	defaultRetryWaitMin = 2 * time.Second
	defaultRetryWaitMax = 30 * time.Second
)

// defaultRetryCount is the number of retries of a RetryOptions.Count of 0.
const defaultRetryCount = 3

// retryCount returns the retry count of resty for RetryOptions.Count: 0 is
// the default, a negative value (RetryNone) turns retries off.
func retryCount(n int) int {
	switch {
	case n < 0:
		return 0
	case n == 0:
		return defaultRetryCount
	default:
		return n
	}
}

// retryAfterMax returns RetryOptions.RetryAfterMax with its default applied;
// a negative value means no cap.
func retryAfterMax(r *RetryOptions) time.Duration {
	if r == nil || r.RetryAfterMax == 0 {
		return defaultRetryAfterMax
	}
	return r.RetryAfterMax
}

// retryAfterWait returns the wait which a 429 or 503 response asks for with its
// Retry-After header. resty ignores the header of other statuses, so do we.
func retryAfterWait(res *resty.Response) (time.Duration, bool) {
	if res == nil || res.RawResponse == nil {
		return 0, false
	}
	if status := res.StatusCode(); status != http.StatusTooManyRequests && status != http.StatusServiceUnavailable {
		return 0, false
	}
	return core.Error{Response: res.RawResponse}.RetryAfter()
}

// retryDelay is the wait schedule between two attempts, see
// RetryOptions.WaitMin, WaitMax and Exponential.
type retryDelay struct {
	min, max    time.Duration
	exponential bool
}

func newRetryDelay(r *RetryOptions) retryDelay {
	var o RetryOptions
	if r != nil {
		o = *r
	}
	return retryDelay{
		min:         retryWaitOrDefault(o.WaitMin, defaultRetryWaitMin),
		max:         retryWaitOrDefault(o.WaitMax, defaultRetryWaitMax),
		exponential: o.Exponential,
	}
}

// wait returns the wait after the given failed attempt (1 for the first).
// Exponential doubles WaitMin for each retry; the default schedule is the
// capped exponential backoff with jitter of resty (twice WaitMin before the
// first retry, at least WaitMin and at most WaitMax).
func (d retryDelay) wait(attempt int) time.Duration {
	attempt = max(attempt, 1)
	if d.exponential {
		delay := d.min
		for i := 1; i < attempt && delay < d.max; i++ {
			delay *= 2
		}
		return min(delay, d.max)
	}
	half := time.Duration(min(float64(d.max), float64(d.min)*math.Exp2(float64(attempt))) / 2)
	if half <= 0 {
		half = time.Nanosecond
	}
	delay := half + time.Duration(rand.Int64N(int64(half)))
	switch {
	case delay <= 0 || delay > d.max:
		return d.max
	case delay < d.min:
		return d.min
	}
	return delay
}

// registerRetryDelay sets the wait schedule of the client and logs each retry
// at debug level (record "retry"). A 429 or 503 with a Retry-After header is
// waited for by resty without asking the schedule, so its wait is logged by the
// retry hook.
func (c *Client) registerRetryDelay() {
	c.httpClient.SetRetryDelayStrategy(func(res *resty.Response, _ error) (time.Duration, error) {
		attempt := 1
		if res != nil && res.Request != nil {
			attempt = res.Request.Attempt
		}
		wait := c.retryDelay.wait(attempt)
		c.logRetry(res, wait)
		return wait, nil
	})
	c.httpClient.AddRetryHooks(func(res *resty.Response, _ error) {
		if wait, ok := retryAfterWait(res); ok {
			c.logRetry(res, wait)
		}
	})
}

// recordLastAttempt keeps the failure of an attempt which is about to be sent
// again (a network error, or the error response; the retry hooks of resty do
// not get the network error, the retry conditions do), so the error of a request
// whose context ends during the wait names it, see
// contexthelpers.LastAttempt.
func recordLastAttempt(res *resty.Response, err error) {
	if res == nil || res.Request == nil {
		return
	}
	if err == nil && res.RawResponse != nil {
		err = core.NewError(res)
	}
	ctxhelpers.RecordLastAttempt(res.Request.Context(), err)
}
