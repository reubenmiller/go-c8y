package targetstates_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testclient"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deploymentmanager/targetstates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type request struct {
	method, path, query, body string
}

type fake struct {
	mu       sync.Mutex
	requests []request
	routes   map[string][2]any
}

func newFake(t *testing.T) (*fake, *targetstates.Service) {
	t.Helper()
	f := &fake{routes: map[string][2]any{}}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		// EscapedPath keeps a version with special characters as it was sent
		f.requests = append(f.requests, request{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, string(body)})
		route, ok := f.routes[r.Method+" "+r.URL.EscapedPath()]
		f.mu.Unlock()
		status, resp := http.StatusNotFound, `{"error":"targetState/notFound","message":"no route"}`
		if ok {
			status, resp = route[0].(int), route[1].(string)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(resp))
	}))
	t.Cleanup(ts.Close)
	c := testclient.Must(api.ClientOptions{
		BaseURL: ts.URL,
		Auth: authentication.AuthOptions{
			Tenant: "t100", Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	return f, c.DeploymentManager.TargetStates
}

func (f *fake) on(method, path string, status int, body string) {
	f.routes[method+" "+path] = [2]any{status, body}
}

func (f *fake) last() request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1]
}

const base = "/service/deployment-admin-api/deployments/linux-fleet/targetstates"

const v1 = `{"deploymentKey":"linux-fleet","version":"1.0.0","status":"PUBLISHED","description":"first","modules":[],"publishedAt":"2026-12-01T10:00:00Z","created":"2026-12-01T09:00:00Z"}`
const v2Draft = `{"deploymentKey":"linux-fleet","version":"2.0.0","status":"DRAFT","modules":[],"publishedAt":null}`

func TestList(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodGet, base, 200, `{"targetStates":[`+v1+`,`+v2Draft+`],"statistics":{"currentPage":1,"pageSize":200}}`)

	var versions []string
	for item, err := range svc.ListAll(context.Background(), "linux-fleet", targetstates.ListOptions{SortBy: "VERSION"}).Items() {
		require.NoError(t, err)
		versions = append(versions, item.Version())
	}
	assert.Equal(t, []string{"1.0.0", "2.0.0"}, versions)
	assert.Contains(t, f.last().query, "sortBy=VERSION")
}

func TestGet(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodGet, base+"/1.0.0", 200, v1)
	f.on(http.MethodGet, base+"/latest", 200, v2Draft)
	f.on(http.MethodGet, base+"/active", 200, v1)

	res := svc.Get(context.Background(), "linux-fleet", "1.0.0", targetstates.GetOptions{})
	require.NoError(t, res.Err)
	ts := res.Data
	assert.Equal(t, "linux-fleet", ts.DeploymentKey())
	assert.Equal(t, types.TargetStateStatusPublished, ts.Status())
	assert.Equal(t, "first", ts.Description())
	assert.False(t, ts.PublishedAt().IsZero())
	assert.False(t, ts.Created().IsZero())

	latest := svc.GetLatest(context.Background(), "linux-fleet", targetstates.GetLatestOptions{})
	require.NoError(t, latest.Err)
	assert.Equal(t, "2.0.0", latest.Data.Version())
	assert.True(t, latest.Data.PublishedAt().IsZero())

	active := svc.GetActive(context.Background(), "linux-fleet", targetstates.GetActiveOptions{})
	require.NoError(t, active.Err)
	assert.Equal(t, "1.0.0", active.Data.Version())
}

func TestGet_EscapesVersion(t *testing.T) {
	f, svc := newFake(t)
	res := svc.Get(context.Background(), "linux-fleet", "1.0 rc/1", targetstates.GetOptions{})
	assert.True(t, api.IsNotFound(res.Err))
	assert.Equal(t, base+"/1.0%20rc%2F1", f.last().path)
}

func TestCreateUpdateDelete(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodPost, base, 201, v2Draft)
	f.on(http.MethodPut, base+"/2.0.0", 200, v2Draft)
	f.on(http.MethodDelete, base+"/2.0.0", 204, ``)

	res := svc.Create(context.Background(), "linux-fleet", targetstates.CreateOptions{
		Body: map[string]any{"version": "2.0.0", "modules": []any{}, "draft": true},
	})
	require.NoError(t, res.Err)
	assert.Equal(t, types.TargetStateStatusDraft, res.Data.Status())
	assert.JSONEq(t, `{"version":"2.0.0","modules":[],"draft":true}`, f.last().body)

	res = svc.Update(context.Background(), "linux-fleet", "2.0.0", targetstates.UpdateOptions{
		Body: map[string]any{"description": "second"},
	})
	require.NoError(t, res.Err)
	assert.Equal(t, http.MethodPut, f.last().method)

	del := svc.Delete(context.Background(), "linux-fleet", "2.0.0", targetstates.DeleteOptions{})
	require.NoError(t, del.Err)
	del = svc.Delete(context.Background(), "linux-fleet", "9.9.9", targetstates.DeleteOptions{})
	require.Error(t, del.Err)
	assert.True(t, core.IsNotFound(del.Err))
	del = del.IgnoreNotFound()
	require.NoError(t, del.Err)
	assert.Equal(t, op.StatusSkipped, del.Status)
}

func TestPublishActivate(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodPost, base+"/2.0.0/publish", 200, `{"version":"2.0.0","status":"PUBLISHED"}`)
	f.on(http.MethodPost, base+"/1.0.0/activate", 200, v1)

	res := svc.Publish(context.Background(), "linux-fleet", "2.0.0", targetstates.PublishOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, types.TargetStateStatusPublished, res.Data.Status())

	res = svc.Activate(context.Background(), "linux-fleet", "1.0.0", targetstates.ActivateOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, base+"/1.0.0/activate", f.last().path)
}

func TestGetThreshold(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodGet, base+"/1.0.0/threshold", 200, `{"deploymentKey":"linux-fleet","version":"1.0.0","threshold":2500}`)
	f.on(http.MethodGet, base+"/2.0.0/threshold", 200, `{"deploymentKey":"linux-fleet","version":"2.0.0","threshold":null}`)

	res := svc.GetThreshold(context.Background(), "linux-fleet", "1.0.0", targetstates.GetThresholdOptions{})
	require.NoError(t, res.Err)
	value, ok := res.Data.Threshold()
	assert.True(t, ok)
	assert.Equal(t, int64(2500), value)
	assert.Equal(t, "linux-fleet", res.Data.DeploymentKey())
	assert.Equal(t, "1.0.0", res.Data.Version())

	res = svc.GetThreshold(context.Background(), "linux-fleet", "2.0.0", targetstates.GetThresholdOptions{})
	require.NoError(t, res.Err)
	_, ok = res.Data.Threshold()
	assert.False(t, ok)
}
