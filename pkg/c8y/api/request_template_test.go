package api_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// templateRecorder is a middleware that records the request template of every request.
type templateRecorder struct {
	mu        sync.Mutex
	templates []api.RequestTemplate
	missing   int
}

func (r *templateRecorder) middleware(next http.RoundTripper) http.RoundTripper {
	return api.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		tpl, ok := api.RequestTemplateFromContext(req.Context())
		r.mu.Lock()
		if ok {
			r.templates = append(r.templates, tpl)
		} else {
			r.missing++
		}
		r.mu.Unlock()
		return next.RoundTrip(req)
	})
}

func newTemplateClient(t *testing.T) (*api.Client, *templateRecorder) {
	t.Helper()
	srv := fakeserver.New(t)
	rec := &templateRecorder{}
	client, err := api.NewClient(api.ClientOptions{
		BaseURL:    srv.URL(),
		Auth:       authentication.Basic("t12345", "admin", "admin-pass"),
		Middleware: []api.Middleware{rec.middleware},
		Retry:      &api.RetryOptions{Count: api.RetryNone},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client, rec
}

func TestRequestTemplateInMiddleware(t *testing.T) {
	client, rec := newTemplateClient(t)
	ctx := t.Context()

	// The result is not checked: the template is on the request either way.
	_ = client.Alarms.Get(ctx, "12", alarms.GetOptions{})
	_ = client.Alarms.List(ctx, alarms.ListOptions{})
	_ = client.Binaries.Download(ctx, "7", binaries.DownloadOptions{})
	_ = client.Request(ctx, api.RequestOptions{Method: http.MethodGet, Path: "/inventory/managedObjects?pageSize=1"})
	// A full URL is sent to the base URL with its path, so the template is the path.
	_ = client.Request(ctx, api.RequestOptions{Method: http.MethodGet, Path: "https://other.example.test/tenant/currentTenant?withParent=true"})

	assert.Equal(t, []api.RequestTemplate{
		{Method: "GET", Path: "/alarm/alarms/{id}"},
		{Method: "GET", Path: "/alarm/alarms"},
		{Method: "GET", Path: "/inventory/binaries/{id}"},
		{Method: "GET", Path: "/inventory/managedObjects"},
		{Method: "GET", Path: "/tenant/currentTenant"},
	}, rec.templates)
	assert.Zero(t, rec.missing)
}

func TestRequestTemplateOutsideARequest(t *testing.T) {
	tpl, ok := api.RequestTemplateFromContext(context.Background())
	assert.False(t, ok)
	assert.Equal(t, api.RequestTemplate{}, tpl)
}
