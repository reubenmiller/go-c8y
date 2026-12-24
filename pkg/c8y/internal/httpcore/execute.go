package httpcore

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/tidwall/gjson"
	"resty.dev/v3"
)

// Execute a request and return the typed response
func ExecuteResponseOnly(ctx context.Context, req *TryRequest) (*resty.Response, error) {
	// An empty id fails here, before anything is sent or reported to a
	// dry-run handler (core.ErrEmptyID).
	if err := req.validate(); err != nil {
		return nil, err
	}
	if req.authType != authentication.AuthTypeUnset {
		// The request chose its own type: the client-level AuthType must not apply.
		ctx = ctxhelpers.WithExplicitAuthType(ctx)
	}
	switch req.authType {
	case authentication.AuthTypeBasic:
		// Skip the token-source middleware and clear any bearer token that resty
		// copied from the client (c.authToken → r.AuthToken) so that addCredentials
		// only applies basic auth.
		ctx = ctxhelpers.WithSkipTokenSource(ctx)
		req.Request.SetAuthToken("")
	case authentication.AuthTypeNone:
		// Skip token source, clear bearer, and signal the transport to strip the
		// Authorization header entirely (prevents resty's own credentials from leaking).
		ctx = ctxhelpers.WithSkipTokenSource(ctx)
		req.Request.SetAuthToken("")
		ctx = ctxhelpers.WithNoAuth(ctx, true)
	}
	// Apply context-driven request options (e.g. processing mode) that live on
	// the TryRequest wrapper — resty's own SetContext below does not know them.
	req.ApplyContextRequestOptions(ctx)
	// Name the request for middleware (api.RequestTemplateFromContext): the
	// path still holds its placeholders here.
	ctx = ctxhelpers.WithRequestTemplate(ctx, req.Request.Method, req.templatePath())

	ctx, lastAttempt := ctxhelpers.WithLastAttempt(ctx)
	req.prepareUpload()
	sent, sendErr := req.Request.
		SetContext(ctx).
		Send()
	req.closeUpload()
	sendErr = lastAttempt.Wrap(ctx, sendErr)
	req.recordSent(ctx, sent)
	resp, err := coupleAPIErrors(sent, sendErr)

	if err != nil {
		return nil, err
	}

	return resp, nil
}

// Execute sends the request and returns the typed result, with the metadata of
// the request (see withRequestMetadata).
func Execute[T any](ctx context.Context, req *TryRequest, fromBytes func([]byte) T, extraMeta ...map[string]any) op.Result[T] {
	return withRequestMetadata(ctx, execute(ctx, req, fromBytes, extraMeta...), req)
}

func execute[T any](ctx context.Context, req *TryRequest, fromBytes func([]byte) T, extraMeta ...map[string]any) op.Result[T] {
	meta := firstMeta(extraMeta)
	if ctxhelpers.IsDeferredExecution(ctx) {
		return deferred(ctx, req, false, meta, func(execCtx context.Context) op.Result[T] {
			return Execute(execCtx, req, fromBytes, extraMeta...)
		})
	}

	resp, err := ExecuteResponseOnly(ctx, req)
	httpReq := dryRunRequest(ctx, resp)

	if err != nil {
		result := failedWithStatus[T](err, resp)
		mergeMeta(&result, meta)
		return op.WithRequest(result, httpReq)
	}

	if isPureDryRun(ctx) {
		return dryRunResult(ctx, fromBytes(dryRunCreateBody(req)), resp, meta)
	}

	var result op.Result[T]
	switch {
	case resp.StatusCode() == http.StatusCreated:
		result = op.Created(fromBytes(resp.Bytes()))
	case resp.StatusCode() == http.StatusOK && (req.Request.Method == http.MethodPut || req.Request.Method == http.MethodPatch):
		result = op.Updated(fromBytes(resp.Bytes()))
	default:
		result = op.OK(fromBytes(resp.Bytes()))
	}
	if req.KeepResponse {
		result.Response = resp.Bytes()
	}
	result = op.WithRequest(op.WithHTTPStatus(op.WithDuration(result, resp.Duration()), resp.StatusCode()), httpReq)
	addCacheMeta(&result, resp)
	mergeMeta(&result, meta)
	return result
}

// ExecuteCollection extracts an array from a collection response and puts metadata in Result.Meta
// arrayPath is the JSON path to the array (e.g., "managedObjects")
// metaPath is the JSON path to pagination metadata (e.g., "statistics")
func ExecuteCollection[T any](ctx context.Context, req *TryRequest, arrayPath, metaPath string, fromBytes func([]byte) T, extraMeta ...map[string]any) op.Result[T] {
	return withRequestMetadata(ctx, executeCollection(ctx, req, arrayPath, metaPath, fromBytes, extraMeta...), req)
}

func executeCollection[T any](ctx context.Context, req *TryRequest, arrayPath, metaPath string, fromBytes func([]byte) T, extraMeta ...map[string]any) op.Result[T] {
	if ctxhelpers.IsDeferredExecution(ctx) {
		return deferred(ctx, req, false, firstMeta(extraMeta), func(execCtx context.Context) op.Result[T] {
			return ExecuteCollection(execCtx, req, arrayPath, metaPath, fromBytes, extraMeta...)
		})
	}

	resp, err := ExecuteResponseOnly(ctx, req)
	httpReq := dryRunRequest(ctx, resp)

	if err != nil {
		return op.WithRequest(failedWithStatus[T](err, resp), httpReq)
	}

	if isPureDryRun(ctx) {
		return dryRunResult(ctx, fromBytes(nil), resp, firstMeta(extraMeta))
	}

	// Without a length a body which was cut off reads as a whole one, and the
	// items before the cut would pass as the complete page.
	if isJSONExpected(resp.Header().Get("Content-Type")) && !isEmptyAnswer(resp) && !gjson.ValidBytes(resp.Bytes()) {
		err := fmt.Errorf("%w: %s %s: %d bytes", core.ErrInvalidResponse, req.Request.Method, req.URL().Path, len(resp.Bytes()))
		return op.WithRequest(failedWithStatus[T](err, resp), httpReq)
	}

	// The envelope is scanned once for the array and the metadata; the array
	// is then handed on as its own document, so each item is parsed lazily by
	// the typed model. Avoiding the copy of the array would need the models to
	// accept a slice of the response, which is not worth the added aliasing risk.
	doc := jsondoc.New(resp.Bytes())

	// Extract the array as the main data
	arrayResult := doc.Get(arrayPath)

	// Extract metadata
	result := op.OK(fromBytes([]byte(arrayResult.Raw)))
	if metaPath != "" {
		stats := doc.Get(metaPath)
		if stats.Exists() {
			result.Meta["currentPage"] = stats.Get("currentPage").Int()
			result.Meta["pageSize"] = stats.Get("pageSize").Int()
			if totalPages := stats.Get("totalPages"); totalPages.Exists() {
				result.Meta["totalPages"] = totalPages.Int()
			}
		}
	}
	// Pagination info
	result.Meta["next"] = doc.Get("next").String()
	result.Meta["self"] = doc.Get("self").String()
	result.Meta["prev"] = doc.Get("prev").String()

	result.Meta["currentPage"] = doc.Get("statistics.currentPage").Int()
	result.Meta["pageSize"] = doc.Get("statistics.pageSize").Int()
	// Totals are only present when requested (withTotalPages/withTotalElements).
	// Leave them unset otherwise: a zero totalPages would read as "last page".
	if totalPages := doc.Get("statistics.totalPages"); totalPages.Exists() {
		result.Meta["totalPages"] = totalPages.Int()
	}
	if totalElements := doc.Get("statistics.totalElements"); totalElements.Exists() {
		result.Meta["totalElements"] = totalElements.Int()
	}

	mergeMeta(&result, firstMeta(extraMeta))

	result.HTTPStatus = resp.StatusCode()
	result.Duration = resp.Duration()
	result.Request = httpReq
	// Retain the full envelope (un-plucked) for callers that want raw output.
	// doc.Raw() shares the buffer already parsed above, so this is zero-copy.
	result.Response = doc.Raw()

	addCacheMeta(&result, resp)
	return result
}

// isJSONExpected reports whether a collection response with this content type is
// JSON. It is not when the caller asked for a file format instead.
func isJSONExpected(contentType string) bool {
	v := strings.ToLower(contentType)
	for _, format := range []string{"csv", "excel", "spreadsheet"} {
		if strings.Contains(v, format) {
			return false
		}
	}
	return true
}

// isEmptyAnswer reports whether the server answered without a body on purpose:
// it said so (204 or a Content-Length of 0), or the request was a write, which
// is answered without a body when it has no Accept header.
func isEmptyAnswer(resp *resty.Response) bool {
	if len(resp.Bytes()) > 0 {
		return false
	}
	return resp.Request.Method != http.MethodGet || (resp.RawResponse != nil && resp.RawResponse.ContentLength == 0)
}

// Execute a request which expects a binary response which allows the user to read the body
func ExecuteBinary(ctx context.Context, req *TryRequest) op.Result[core.BinaryResponse] {
	return withRequestMetadata(ctx, executeBinary(ctx, req), req)
}

func executeBinary(ctx context.Context, req *TryRequest) op.Result[core.BinaryResponse] {
	if ctxhelpers.IsDeferredExecution(ctx) {
		return deferred(ctx, req, true, nil, func(execCtx context.Context) op.Result[core.BinaryResponse] {
			return ExecuteBinary(execCtx, req)
		})
	}

	// A download sends the request itself (not through ExecuteResponseOnly),
	// so it checks for an empty id here (core.ErrEmptyID).
	if err := req.validate(); err != nil {
		return FailedBefore[core.BinaryResponse](err)
	}
	req.ApplyContextRequestOptions(ctx)
	ctx = ctxhelpers.WithRequestTemplate(ctx, req.Request.Method, req.templatePath())
	sent, sendErr := req.Request.
		SetContext(ctx).
		SetResponseDoNotParse(true).
		Send()
	req.recordSent(ctx, sent)
	resp, err := coupleAPIErrors(sent, sendErr)

	if err != nil {
		return op.WithHTTPStatus(op.Failed[core.BinaryResponse](err, false), getStatusCodeFromError(err))
	}

	bin := NewBinaryResponse(resp)

	httpReq := dryRunRequest(ctx, resp)

	if isPureDryRun(ctx) {
		return dryRunResult(ctx, *bin, resp, nil)
	}

	if resp.StatusCode() == http.StatusCreated {
		return op.WithRequest(op.WithHTTPStatus(op.WithDuration(op.Created(*bin), resp.Duration()), resp.StatusCode()), httpReq)
	}

	if resp.StatusCode() == http.StatusOK {
		if req.Request.Method == http.MethodPut {
			return op.WithRequest(op.WithHTTPStatus(op.WithDuration(op.Updated(*bin), resp.Duration()), resp.StatusCode()), httpReq)
		}
	}
	return op.WithRequest(op.WithHTTPStatus(op.WithDuration(op.OK(*bin), resp.Duration()), resp.StatusCode()), httpReq)
}

// Execute a request that doesn't any result only if there was an error or not
func ExecuteNoContent(ctx context.Context, req *TryRequest, extraMeta ...map[string]any) op.Result[core.NoContent] {
	return withRequestMetadata(ctx, executeNoContent(ctx, req, extraMeta...), req)
}

func executeNoContent(ctx context.Context, req *TryRequest, extraMeta ...map[string]any) op.Result[core.NoContent] {
	if ctxhelpers.IsDeferredExecution(ctx) {
		return deferred(ctx, req, false, firstMeta(extraMeta), func(execCtx context.Context) op.Result[core.NoContent] {
			return ExecuteNoContent(execCtx, req, extraMeta...)
		})
	}

	resp, err := ExecuteResponseOnly(ctx, req)

	meta := map[string]any{
		"url":  req.URL().String(),
		"path": req.URL().Path,
	}
	maps.Copy(meta, firstMeta(extraMeta))
	httpReq := dryRunRequest(ctx, resp)

	if err != nil {
		// The response is nil on an HTTP error, so take the status from the
		// error. Without it, IgnoreNotFound() on a Delete
		// result would never see the request's own 404.
		result := op.WithHTTPStatus(failed[core.NoContent](err, true), getStatusCodeFromError(err))
		if resp != nil {
			result = op.WithDuration(result, resp.Duration())
			if code := resp.StatusCode(); code != 0 {
				result = op.WithHTTPStatus(result, code)
			}
		}
		return op.WithRequest(result, httpReq)
	}
	var empty core.NoContent
	if isPureDryRun(ctx) {
		return dryRunResult(ctx, empty, resp, meta)
	}
	if resp.StatusCode() == http.StatusNoContent {
		return op.WithRequest(op.WithHTTPStatus(op.WithDuration(op.NoContent(empty, meta), resp.Duration()), resp.StatusCode()), httpReq)
	}
	if resp.StatusCode() == http.StatusOK && (req.Request.Method == http.MethodPut || req.Request.Method == http.MethodPatch) {
		return op.WithRequest(op.WithHTTPStatus(op.WithDuration(op.Updated(empty, meta), resp.Duration()), resp.StatusCode()), httpReq)
	}
	return op.WithRequest(op.WithHTTPStatus(op.WithDuration(op.OK(empty, meta), resp.Duration()), resp.StatusCode()), httpReq)
}
