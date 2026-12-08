package api

import (
	"context"

	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
)

// RequestTemplate is the method and the path template of an SDK request, for
// example GET /inventory/managedObjects/{id}. The path holds the placeholders
// of the platform path, not the values of one call, so it names a kind of
// request and is safe to use as a metric label.
type RequestTemplate struct {
	Method string
	Path   string
}

// RequestTemplateFromContext returns the template of the SDK request whose
// context ctx is. A Middleware reads it from req.Context(). It returns the zero
// value and false for a context that no SDK request carries.
//
// A request of Client.Request has the path of RequestOptions.Path, without
// the query (and without the host of a full URL).
func RequestTemplateFromContext(ctx context.Context) (RequestTemplate, bool) {
	method, path, ok := ctxhelpers.RequestTemplate(ctx)
	if !ok {
		return RequestTemplate{}, false
	}
	return RequestTemplate{Method: method, Path: path}, true
}
