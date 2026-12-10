package httpcore

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/retryrule"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"resty.dev/v3"
)

// deferred builds the request in dry-run mode, so all parameters (including
// resolved IDs) can be inspected, and returns a result that runs exec later.
func deferred[T any](ctx context.Context, req *TryRequest, doNotParse bool, meta map[string]any, exec func(context.Context) op.Result[T]) op.Result[T] {
	// An empty id fails now: the preview below would report the request to
	// a dry-run handler (core.ErrEmptyID).
	if err := req.validate(); err != nil {
		result := FailedBefore[T](err)
		mergeMeta(&result, meta)
		return result
	}
	dryRunCtx := ctxhelpers.WithDryRun(ctx, true)
	req.ApplyContextRequestOptions(dryRunCtx)
	r := req.Request.SetContext(dryRunCtx)
	if doNotParse {
		r = r.SetResponseDoNotParse(true)
	}
	resp, _ := r.Send()

	var httpReq *http.Request
	if resp != nil {
		httpReq = resp.Request.RawRequest
	}
	result := op.Result[T]{Request: httpReq}
	mergeMeta(&result, meta)
	return op.WithExecutor(result, exec)
}

// dryRunRequest returns the sent request in dry-run mode, for inspection.
func dryRunRequest(ctx context.Context, resp *resty.Response) *http.Request {
	if resp != nil && ctxhelpers.IsDryRun(ctx) {
		return resp.Request.RawRequest
	}
	return nil
}

// DryRunReason is the "reason" metadata of a result for a request which was
// not sent because of dry run.
const DryRunReason = "dry run: request not sent"

// isPureDryRun reports whether the request was built but neither sent nor
// answered with mock data: the transport then returns a synthetic empty
// response which must not be reported as the outcome of the operation.
func isPureDryRun(ctx context.Context) bool {
	return ctxhelpers.IsDryRun(ctx) && !ctxhelpers.IsMockResponses(ctx)
}

// dryRunResult builds the result of a request which was not sent: Status
// Skipped, no error, the zero value as Data, DryRun true, the request in
// Request and the reason in Meta.
func dryRunResult[T any](ctx context.Context, data T, resp *resty.Response, meta map[string]any) op.Result[T] {
	result := op.Skipped(data, DryRunReason)
	result.DryRun = true
	result.Request = dryRunRequest(ctx, resp)
	if resp != nil {
		result.Duration = resp.Duration()
	}
	mergeMeta(&result, meta)
	return result
}

// firstMeta returns the optional extra metadata argument.
func firstMeta(extraMeta []map[string]any) map[string]any {
	if len(extraMeta) > 0 {
		return extraMeta[0]
	}
	return nil
}

// mergeMeta copies meta into the result's metadata.
func mergeMeta[T any](result *op.Result[T], meta map[string]any) {
	if meta == nil {
		return
	}
	if result.Meta == nil {
		result.Meta = make(map[string]any)
	}
	maps.Copy(result.Meta, meta)
}

// failedWithStatus builds a failed result with the HTTP status and duration
// taken from the response, or from the error when there is no response.
func failedWithStatus[T any](err error, resp *resty.Response) op.Result[T] {
	result := failed[T](err, true)
	if resp != nil {
		return op.WithHTTPStatus(op.WithDuration(result, resp.Duration()), resp.StatusCode())
	}
	var apiErr *core.Error
	if errors.As(err, &apiErr) && apiErr.Code >= 100 && apiErr.Code < 600 {
		result = op.WithHTTPStatus(result, apiErr.Code)
		if apiErr.Duration > 0 {
			result = op.WithDuration(result, apiErr.Duration)
		}
	}
	return result
}

// addCacheMeta records cache-related response headers in the metadata.
func addCacheMeta[T any](result *op.Result[T], resp *resty.Response) {
	for header, key := range map[string]string{"X-Cache": "x-cache", "X-From-Cache": "x-from-cache", "Age": "age"} {
		if v := resp.Header().Get(header); v != "" {
			if result.Meta == nil {
				result.Meta = make(map[string]any)
			}
			result.Meta[key] = v
		}
	}
}

// recordSent remembers what the request reports about itself once it was
// sent: how many attempts it took and the X-Request-ID of the response. Nothing
// is recorded for a dry run: the request is not sent (a mock response is not
// the answer of a server).
func (r *TryRequest) recordSent(ctx context.Context, sent *resty.Response) {
	if ctxhelpers.IsDryRun(ctx) {
		return
	}
	r.attempts = r.Request.Attempt
	if sent != nil && sent.RawResponse != nil {
		r.requestID = sent.RawResponse.Header.Get("X-Request-ID")
	}
}

// idempotentMethod reports whether sending a request with this method twice has
// the effect of sending it once (RFC 9110 section 9.2.2).
func idempotentMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace, http.MethodPut, http.MethodDelete:
		return true
	}
	return false
}

// withRequestMetadata fills the metadata of a result which comes from a
// request:
//
//   - Attempts: the number of times the request was sent, the first attempt
//     included (so 3 after two retries); 0 when it was not sent (dry run)
//   - Idempotent: the HTTP method is idempotent (GET, PUT, DELETE, ...), or the
//     operation made it so (IgnoreNotFound, get-or-create); not for the bulk
//     update of managed objects, which follows the rule of a POST
//     (retryrule.BulkUpdate)
//   - RequestID: the X-Request-ID header of the response, when the server sent one
//   - Retryable: for a failed result, sending the request again is safe and
//     may succeed (see retryrule.Resendable): a temporary error of an
//     idempotent request, or of a request the server did not process (429,
//     503 with Retry-After, open circuit, refused connection); never for an
//     error response with a "bulkRequest" object (core.BatchError)
func withRequestMetadata[T any](ctx context.Context, result op.Result[T], req *TryRequest) op.Result[T] {
	if req == nil || req.Request == nil {
		return result
	}
	if ctxhelpers.IsDryRun(ctx) {
		// also a dry run with mock responses: Data is the mock, but the
		// request was not sent
		result.DryRun = true
	}
	if result.Attempts == 0 {
		result.Attempts = req.attempts
	}
	if idempotentMethod(req.Request.Method) && !retryrule.BulkUpdate(req.Request.Method, req.Request.Header.Get("Content-Type")) {
		result.Idempotent = true
	}
	if result.RequestID == "" {
		result.RequestID = req.requestID
	}
	if result.RequestID == "" {
		var apiErr core.Error
		if errors.As(result.Err, &apiErr) {
			result.RequestID = apiErr.Header("X-Request-ID")
		}
	}
	if result.Err != nil && result.Status == op.StatusFailed {
		// A request whose upload reader cannot be read again is not resendable
		result.Retryable = !req.upload.IsOneShot() && retryrule.Resendable(result.Err, result.Idempotent || req.attempts == 0)
	}
	return result
}

// dryRunCreateBody returns the document of the value that a create returns in
// a dry run: the request body, when it is a JSON object, with the id
// core.DryRunID. It is nil for a request that is not a create (not a POST), so
// the value of such a request stays the zero value.
func dryRunCreateBody(req *TryRequest) []byte {
	if req == nil || req.Request == nil || req.Request.Method != http.MethodPost {
		return nil
	}
	var raw []byte
	switch b := req.Request.Body.(type) {
	case nil:
	case []byte:
		raw = b
	case json.RawMessage:
		raw = b
	case string:
		raw = []byte(b)
	case io.Reader:
		// a stream is not read: the value holds the id only
	default:
		if marshaled, err := json.Marshal(b); err == nil {
			raw = marshaled
		}
	}
	if !gjson.ValidBytes(raw) || !gjson.ParseBytes(raw).IsObject() {
		raw = []byte("{}")
	}
	doc, err := sjson.SetBytes(raw, "id", core.DryRunID)
	if err != nil {
		return nil
	}
	return doc
}
