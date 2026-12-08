package httpcore

import (
	"context"
	"fmt"
	"net/url"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/tidwall/gjson"
	"resty.dev/v3"
)

// NewCountRequest builds the GET request which counts the items of a
// collection: the query of opt (a list options value), without the parameters
// in drop. The caller sets the page size and WithTotalPages in opt.
func NewCountRequest(client *resty.Client, path string, opt any, drop ...string) *TryRequest {
	params := QueryParameters(opt)
	for _, key := range drop {
		params.Del(key)
	}
	req := client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", "application/json").
		SetQueryParamsFromValues(params).
		SetURL(path)
	return NewTryRequest(client, req)
}

// ExecuteTotal sends a count request (see NewCountRequest) and returns
// statistics.totalPages of the response, which is the number of items for a
// page size of 1. A response without it fails with an error which wraps
// [core.ErrNoTotal]. It is not generic, so the services which count share one
// compiled copy.
func ExecuteTotal(ctx context.Context, req *TryRequest) op.Result[int64] {
	return withRequestMetadata(ctx, executeTotal(ctx, req), req)
}

func executeTotal(ctx context.Context, req *TryRequest) op.Result[int64] {
	if ctxhelpers.IsDeferredExecution(ctx) {
		return deferred(ctx, req, false, nil, func(execCtx context.Context) op.Result[int64] {
			return ExecuteTotal(execCtx, req)
		})
	}

	resp, err := ExecuteResponseOnly(ctx, req)
	httpReq := dryRunRequest(ctx, resp)
	if err != nil {
		return op.WithRequest(failedWithStatus[int64](err, resp), httpReq)
	}
	if isPureDryRun(ctx) {
		return dryRunResult(ctx, int64(0), resp, nil)
	}

	total := gjson.GetBytes(resp.Bytes(), "statistics.totalPages")
	if !total.Exists() {
		failed := op.WithHTTPStatus(op.Failed[int64](fmt.Errorf("%w: %s", core.ErrNoTotal, redactedURL(resp)), false), resp.StatusCode())
		failed.Request = httpReq
		return failed
	}
	result := op.OK(total.Int())
	result = op.WithRequest(op.WithHTTPStatus(op.WithDuration(result, resp.Duration()), resp.StatusCode()), httpReq)
	result.Response = resp.Bytes()
	addCacheMeta(&result, resp)
	return result
}

// redactedURL is the URL of the request of resp without the query string.
func redactedURL(resp *resty.Response) string {
	if resp == nil || resp.Request == nil {
		return ""
	}
	u, err := url.Parse(resp.Request.URL)
	if err != nil {
		return resp.Request.URL
	}
	u.RawQuery = ""
	return u.String()
}
