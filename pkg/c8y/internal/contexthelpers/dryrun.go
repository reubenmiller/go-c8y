package contexthelpers

import (
	"context"
	"net/http"
)

// Use a unique unexported key type to avoid collisions with other packages
type dryRunKey struct{}
type mockResponsesKey struct{}
type dryRunHandlerKey struct{}

// WithDryRunHandler registers a callback that receives the prepared request in
// dry-run mode, letting a caller (e.g. a CLI) render it in its own format
// instead of the default slog line. The request is not sent.
func WithDryRunHandler(ctx context.Context, fn func(*http.Request)) context.Context {
	return context.WithValue(ctx, dryRunHandlerKey{}, fn)
}

// DryRunHandler returns the registered dry-run handler, or nil.
func DryRunHandler(ctx context.Context) func(*http.Request) {
	if fn, ok := ctx.Value(dryRunHandlerKey{}).(func(*http.Request)); ok {
		return fn
	}
	return nil
}

// WithDryRun returns a context with dry run enabled.
//
// A dry run is pure: the request is prepared and reported (to the handler of
// WithDryRunHandler, or as a log line) but not sent, and the result holds no
// data. Mock responses are a separate switch, WithMockResponses; with both set
// the result holds the mock data and is still marked as a dry run.
func WithDryRun(ctx context.Context, enabled bool) context.Context {
	return context.WithValue(ctx, dryRunKey{}, enabled)
}

// IsDryRun checks if dry run is enabled in the context
func IsDryRun(ctx context.Context) bool {
	if v, ok := ctx.Value(dryRunKey{}).(bool); ok {
		return v
	}
	return false
}

// WithMockResponses returns a context with mock responses enabled
// When enabled, HTTP requests will return mock data from embedded JSON files
// instead of making real API calls. Useful for unit testing without network dependencies.
func WithMockResponses(ctx context.Context, enabled bool) context.Context {
	return context.WithValue(ctx, mockResponsesKey{}, enabled)
}

// IsMockResponses checks if mock responses are enabled in the context
func IsMockResponses(ctx context.Context) bool {
	if v, ok := ctx.Value(mockResponsesKey{}).(bool); ok {
		return v
	}
	return false
}

// DryRunBinaryURL is the url which an upload-then-write method writes into the
// body of the item in a dry run, where the upload is reported and not sent, so
// there is no binary and no id.
const DryRunBinaryURL = "{host}/inventory/binaries/{id}"
