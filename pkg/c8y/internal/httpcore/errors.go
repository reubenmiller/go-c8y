package httpcore

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

func coupleAPIErrors(r *resty.Response, err error) (*resty.Response, error) {
	if err != nil {
		// an error was raised in go code, no need to check the resty Response
		return nil, core.NewError(err)
	}

	if r.IsStatusSuccess() {
		return r, nil
	}

	// Check that response is of the correct content-type before unmarshalling
	// expectedContentType := r.Request.Header.Get("Accept")
	responseContentType := r.Header().Get("Content-Type")

	// If the upstream Cumulocity API server being fronted fails to respond to the request,
	// the http server will respond with a default "Bad Gateway" page with Content-Type
	// "text/html".
	if r.StatusCode() == http.StatusBadGateway && responseContentType == "text/html" {
		return nil, &core.Error{Code: http.StatusBadGateway, Message: http.StatusText(http.StatusBadGateway)}
	}

	if !r.IsRead {
		// Manually parse the response to analyse the error message
		defer r.Body.Close()
		buf, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, core.NewError(err)
		}

		// The body is not always JSON (HTML pages from proxies, plain text,
		// empty bodies). The status code is always kept so that errors.Is
		// against the api.Err* sentinels keeps working.
		var apiError core.APIError
		if err := json.Unmarshal(buf, &apiError); err != nil {
			apiError = core.APIError{}
			raw := strings.TrimSpace(string(buf))
			msg := http.StatusText(r.StatusCode())
			if raw != "" && !strings.HasPrefix(raw, "<") {
				msg = raw
			}
			apiError.Message = msg
		}

		httpErr := &core.Error{
			Code: r.StatusCode(),

			Type:       apiError.ErrorType,
			Message:    apiError.MessageText(),
			Info:       apiError.Info,
			MessageRaw: string(buf),
			Response:   r.RawResponse,
			Duration:   r.Duration(),
			ReceivedAt: r.ReceivedAt(),
		}
		if be := core.NewBatchError(httpErr, apiError.BulkRequest); be != nil {
			return nil, be
		}
		return nil, httpErr
	}

	httpErr := core.NewError(r)
	if apiError, ok := r.ResultError().(*core.APIError); ok && apiError != nil {
		if be := core.NewBatchError(httpErr, apiError.BulkRequest); be != nil {
			return nil, be
		}
	}
	return nil, httpErr
}

// getStatusCodeFromError extracts the HTTP status code from an error if it's an *Error type
func getStatusCodeFromError(err error) int {
	if err == nil {
		return 0
	}
	var e *core.Error
	if errors.As(err, &e) {
		return e.StatusCode()
	}
	return 0
}

// failed builds a failed result. Batch errors (see core.BatchError) are never
// retryable, because the platform says to never resend a failed bulk request,
// and get op.StatusPartial when part of the request was written.
func failed[T any](err error, retryable bool) op.Result[T] {
	var be *core.BatchError
	if errors.As(err, &be) {
		result := op.Failed[T](err, false)
		if be.Applied == core.BatchAppliedPartial {
			result.Status = op.StatusPartial
		}
		return result
	}
	return op.Failed[T](err, retryable)
}

// FailedBefore returns the failed result of a step which ran before the
// request was sent (resolving a device or an external id, uploading a binary
// first). The result is retryable when the step failed in a way which goes
// away on its own (core.IsTemporary), for example a timeout or a 5xx response
// of a lookup, and not retryable for a marshal, validation or not-found error.
//
// Use op.Failed(err, false) for an error which a retry can not fix, for example
// a body which does not marshal. A literal true is rejected by
// TestAPISurfaceRules.
func FailedBefore[T any](err error) op.Result[T] {
	return op.Failed[T](err, core.IsTemporary(err))
}
