// Package retryrule holds the one rule which says whether a failed request may
// be sent again by the caller (op.Result.Retryable).
package retryrule

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// BulkUpdate reports whether a request is the bulk update of managed objects
// (a PUT of a managed object collection, ManagedObjects.UpdateBulk). Its method
// is idempotent, but like every request with several items it follows the
// retry rule of a POST.
func BulkUpdate(method, contentType string) bool {
	return method == http.MethodPut &&
		strings.HasPrefix(strings.ToLower(contentType), types.MimeTypeManagedObjectCollection)
}

// Resendable reports whether sending the same request again is safe and may
// succeed: err is temporary (see core.IsTemporary) and either the request is
// idempotent, or the server did not process it (a 429, a 503 with Retry-After,
// an open circuit, a refused connection, an unknown host).
//
// A POST or PATCH which failed with a 5xx or a timeout is not resendable,
// because Cumulocity may have processed it. The error of a batch request
// (core.BatchError) never is. A failure before the request was sent passes
// idempotent = true, because nothing was sent.
func Resendable(err error, idempotent bool) bool {
	if err == nil || !core.IsTemporary(err) {
		return false
	}
	var batchErr *core.BatchError
	if errors.As(err, &batchErr) {
		return false
	}
	return idempotent || notProcessed(err)
}

// notProcessed reports whether the server did not process the request which
// failed with err.
func notProcessed(err error) bool {
	if errors.Is(err, core.ErrCircuitOpen) || core.IsRateLimited(err) {
		return true
	}
	var apiErr core.Error
	if errors.As(err, &apiErr) && apiErr.Code != 0 {
		if apiErr.Code == http.StatusServiceUnavailable {
			_, ok := apiErr.RetryAfter()
			return ok
		}
		// any other response: the server looked at the request
		return false
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr)
}
