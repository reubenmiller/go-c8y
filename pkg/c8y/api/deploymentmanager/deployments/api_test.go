package deployments_test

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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deploymentmanager/deployments"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type request struct {
	method, path, query, body, ifMatch string
}

// fake answers every request with the response of its route and records the requests.
type fake struct {
	mu       sync.Mutex
	requests []request
	routes   map[string]func() (int, string)
}

func newFake(t *testing.T) (*fake, *deployments.Service) {
	t.Helper()
	f := &fake{routes: map[string]func() (int, string){}}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.requests = append(f.requests, request{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Get("If-Match")})
		route, ok := f.routes[r.Method+" "+r.URL.Path]
		f.mu.Unlock()
		status, resp := http.StatusNotFound, `{"error":"deployment/notFound","message":"no route"}`
		if ok {
			status, resp = route()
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
	return f, c.DeploymentManager.Deployments
}

func (f *fake) on(method, path string, status int, body string) {
	f.routes[method+" "+path] = func() (int, string) { return status, body }
}

func (f *fake) last() request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1]
}

const base = "/service/deployment-admin-api/deployments"

const linuxFleet = `{"key":"linux-fleet","name":"Linux fleet","status":"ACTIVE","gateController":"stepped","priorityResolution":10000,"gateConfigurationRevision":3,"activeTargetStateVersion":"1.0.0","created":"2026-12-01T10:00:00Z"}`

func TestList(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodGet, base, 200, `{"deployments":[`+linuxFleet+`],"statistics":{"currentPage":1,"pageSize":5}}`)

	res := svc.List(context.Background(), deployments.ListOptions{
		Status: []types.DeploymentStatus{types.DeploymentStatusActive, types.DeploymentStatusPaused},
		Search: "linux",
	})
	require.NoError(t, res.Err)
	var keys []string
	for item := range op.Seq(res) {
		keys = append(keys, item.Key())
	}
	assert.Equal(t, []string{"linux-fleet"}, keys)
	assert.Equal(t, "search=linux&status=ACTIVE&status=PAUSED", f.last().query)
}

func TestListAll(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodGet, base, 200, `{"deployments":[`+linuxFleet+`],"statistics":{"currentPage":1,"pageSize":5}}`)

	var names []string
	for item, err := range svc.ListAll(context.Background(), deployments.ListOptions{}).Items() {
		require.NoError(t, err)
		names = append(names, item.Name())
	}
	assert.Equal(t, []string{"Linux fleet"}, names)
}

func TestGet(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodGet, base+"/linux-fleet", 200, linuxFleet)

	res := svc.Get(context.Background(), "linux-fleet", deployments.GetOptions{})
	require.NoError(t, res.Err)
	d := res.Data
	assert.Equal(t, "linux-fleet", d.Key())
	assert.Equal(t, types.DeploymentStatusActive, d.Status())
	assert.Equal(t, "stepped", d.GateController())
	assert.Equal(t, int64(10000), d.PriorityResolution())
	assert.Equal(t, int64(3), d.GateConfigurationRevision())
	assert.Equal(t, "1.0.0", d.ActiveTargetStateVersion())
	assert.False(t, d.Created().IsZero())
}

func TestGet_NotFound(t *testing.T) {
	_, svc := newFake(t)
	res := svc.Get(context.Background(), "missing", deployments.GetOptions{})
	require.Error(t, res.Err)
	assert.True(t, api.IsNotFound(res.Err))
}

func TestCreate(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodPost, base, 201, linuxFleet)

	res := svc.Create(context.Background(), deployments.CreateOptions{
		Body: map[string]any{"key": "linux-fleet", "name": "Linux fleet", "gateController": "stepped"},
	})
	require.NoError(t, res.Err)
	assert.Equal(t, "linux-fleet", res.Data.Key())
	assert.JSONEq(t, `{"key":"linux-fleet","name":"Linux fleet","gateController":"stepped"}`, f.last().body)
}

func TestCreate_Conflict(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodPost, base, 409, `{"error":"deployment/conflict","message":"exists"}`)

	res := svc.Create(context.Background(), deployments.CreateOptions{Body: map[string]any{"key": "linux-fleet"}})
	require.Error(t, res.Err)
	assert.Equal(t, 409, res.HTTPStatus)
}

func TestUpdate(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodPut, base+"/linux-fleet", 200, linuxFleet)

	res := svc.Update(context.Background(), "linux-fleet", deployments.UpdateOptions{
		Body:    map[string]any{"gateConfiguration": map[string]any{"steps": []any{}}},
		IfMatch: "3",
	})
	require.NoError(t, res.Err)
	req := f.last()
	assert.Equal(t, `"3"`, req.ifMatch)
	assert.Equal(t, "", req.query)

	res = svc.Update(context.Background(), "linux-fleet", deployments.UpdateOptions{
		Body:    map[string]any{"name": "x"},
		Replace: true,
		IfMatch: `"4"`,
	})
	require.NoError(t, res.Err)
	req = f.last()
	assert.Equal(t, "replace=true", req.query)
	assert.Equal(t, `"4"`, req.ifMatch)
}

func TestDelete(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodDelete, base+"/linux-fleet", 204, ``)

	res := svc.Delete(context.Background(), "linux-fleet", deployments.DeleteOptions{})
	require.NoError(t, res.Err)

	res = svc.Delete(context.Background(), "missing", deployments.DeleteOptions{})
	require.Error(t, res.Err)
	assert.True(t, core.IsNotFound(res.Err))
	res = res.IgnoreNotFound()
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusSkipped, res.Status)
}

func TestGateConfiguration(t *testing.T) {
	f, svc := newFake(t)
	envelope := `{"deploymentKey":"linux-fleet","gateConfiguration":{"steps":[]},"revision":7}`
	f.on(http.MethodGet, base+"/linux-fleet/gate-configuration", 200, envelope)
	f.on(http.MethodPut, base+"/linux-fleet/gate-configuration", 200, envelope)

	res := svc.GetGateConfiguration(context.Background(), "linux-fleet", deployments.GetGateConfigurationOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, int64(7), res.Data.Revision())
	assert.Equal(t, "linux-fleet", res.Data.DeploymentKey())

	res = svc.UpdateGateConfiguration(context.Background(), "linux-fleet", deployments.UpdateGateConfigurationOptions{
		Body:    map[string]any{"gateConfiguration": nil},
		IfMatch: "7",
	})
	require.NoError(t, res.Err)
	assert.Equal(t, `"7"`, f.last().ifMatch)
	assert.JSONEq(t, `{"gateConfiguration":null}`, f.last().body)
}

func TestGetStatistics(t *testing.T) {
	f, svc := newFake(t)
	f.on(http.MethodGet, base+"/linux-fleet/statistics", 200, `{"deploymentKey":"linux-fleet","snapshotAt":"2026-12-01T10:00:00Z","counts":{"total":3,"stateCounts":[]}}`)

	res := svc.GetStatistics(context.Background(), "linux-fleet", deployments.GetStatisticsOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, "linux-fleet", res.Data.DeploymentKey())
	assert.False(t, res.Data.SnapshotAt().IsZero())
	assert.Equal(t, int64(3), res.Data.Get("counts.total").Int())
}

func TestDryRun(t *testing.T) {
	f, svc := newFake(t)
	ctx := api.WithDryRun(context.Background(), true)
	res := svc.Delete(ctx, "linux-fleet", deployments.DeleteOptions{})
	require.NoError(t, res.Err)
	assert.Empty(t, f.requests)
}
