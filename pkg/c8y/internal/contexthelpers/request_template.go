package contexthelpers

import "context"

type requestTemplateKey struct{}

type requestTemplate struct{ method, path string }

// WithRequestTemplate returns a context that carries the method and the path
// template of an SDK request (for example GET /alarm/alarms/{id}).
func WithRequestTemplate(ctx context.Context, method, path string) context.Context {
	return context.WithValue(ctx, requestTemplateKey{}, requestTemplate{method: method, path: path})
}

// RequestTemplate returns the method and the path template set with
// WithRequestTemplate. ok is false when the context carries none.
func RequestTemplate(ctx context.Context) (method, path string, ok bool) {
	t, ok := ctx.Value(requestTemplateKey{}).(requestTemplate)
	return t.method, t.path, ok
}
