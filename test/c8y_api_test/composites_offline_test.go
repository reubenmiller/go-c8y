package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingProxy returns a client whose requests go through a proxy to the fake
// server. A GET whose path and query contain failOn gets a 500.
func failingProxy(t *testing.T, srv *fakeserver.FakeServer, failOn string) *api.Client {
	t.Helper()
	target, err := url.Parse(srv.URL())
	require.NoError(t, err)
	rp := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.Contains(r.URL.RequestURI(), failOn) {
			http.Error(w, `{"error":"general/internalError","message":"boom"}`, http.StatusInternalServerError)
			return
		}
		rp.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: proxy.URL,
		Auth:    authentication.Basic("t12345", "admin", "admin-pass"),
		Retry:   &api.RetryOptions{Count: api.RetryNone},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// dataRequests drops the token requests of the client.
func dataRequests(srv *fakeserver.FakeServer) []fakeserver.CapturedRequest {
	var out []fakeserver.CapturedRequest
	for _, r := range srv.Requests() {
		if !strings.HasPrefix(r.Path, "/tenant/oauth/token") {
			out = append(out, r)
		}
	}
	return out
}

func countMethod(reqs []fakeserver.CapturedRequest, method string) int {
	n := 0
	for _, r := range reqs {
		if r.Method == method {
			n++
		}
	}
	return n
}

// dryBodyContext returns a dry-run context which collects the requests.
func dryBodyContext(ctx context.Context, got *[]*http.Request) context.Context {
	ctx = api.WithDryRun(ctx, true)
	return api.WithDryRunHandler(ctx, func(r *http.Request) { *got = append(*got, r) })
}

func requestBody(t *testing.T, r *http.Request) string {
	t.Helper()
	require.NotNil(t, r)
	if r.GetBody != nil {
		rc, err := r.GetBody()
		require.NoError(t, err)
		defer rc.Close()
		b, err := io.ReadAll(rc)
		require.NoError(t, err)
		return strings.TrimSuffix(string(b), "\n")
	}
	if r.Body == nil {
		return ""
	}
	b, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	return strings.TrimSuffix(string(b), "\n")
}

func TestGetOrCreate_DryRunReadsExistingDevice(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	ctx := t.Context()

	created := client.Devices.GetOrCreate(ctx, "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "d1"})
	require.NoError(t, created.Err)
	srv.ResetRequests()

	r := client.Devices.GetOrCreate(api.WithDryRun(ctx, true), "ext:c8y_Serial:SN-1", devices.CreateOptions{Name: "d1"})
	require.NoError(t, r.Err)
	assert.Equal(t, created.Data.ID(), r.Data.ID())
	assert.Equal(t, true, r.Meta["found"])

	reqs := dataRequests(srv)
	assert.Zero(t, countMethod(reqs, http.MethodPost), "%v", reqs)
	require.Len(t, reqs, 2, "%v", reqs)
	assert.Contains(t, reqs[0].Path, "/identity/")
	assert.Equal(t, "/inventory/managedObjects/"+created.Data.ID(), reqs[1].Path)
}

func TestGetOrCreate_DryRunMissingDeviceReportsTheCreate(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	srv.ResetRequests()

	var got []*http.Request
	r := client.Devices.GetOrCreate(dryBodyContext(t.Context(), &got), "ext:c8y_Serial:SN-2", devices.CreateOptions{Name: "d2"})
	require.NoError(t, r.Err)
	assert.Equal(t, op.StatusSkipped, r.Status)
	assert.True(t, r.DryRun)

	reqs := dataRequests(srv)
	require.Len(t, reqs, 1, "%v", reqs)
	assert.Equal(t, http.MethodGet, reqs[0].Method)
	assert.Contains(t, reqs[0].Path, "/identity/")

	require.NotNil(t, r.Request)
	assert.Equal(t, http.MethodPost, r.Request.Method)
	assert.Equal(t, "/inventory/managedObjects", r.Request.URL.Path)
	assert.Contains(t, requestBody(t, r.Request), "c8y_IsDevice")
}

func TestGetOrCreate_DryRunReadsExistingGroup(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	ctx := t.Context()

	created := client.DeviceGroups.GetOrCreate(ctx, devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})
	require.NoError(t, created.Err)
	srv.ResetRequests()

	r := client.DeviceGroups.GetOrCreate(api.WithDryRun(ctx, true), devicegroups.ByName("Plant A"), devicegroups.CreateOptions{Name: "Plant A"})
	require.NoError(t, r.Err)
	assert.Equal(t, created.Data.ID(), r.Data.ID())
	assert.Equal(t, true, r.Meta["found"])
	assert.Zero(t, countMethod(dataRequests(srv), http.MethodPost))
	assert.NotZero(t, countMethod(dataRequests(srv), http.MethodGet))
}

func TestGetOrCreate_DryRunReadsExistingSoftware(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	ctx := t.Context()
	opt := softwareitems.CreateOptions{Body: map[string]any{"type": "c8y_Software", "name": "tedge", "softwareType": "apt"}}

	created := client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByName("tedge", "apt"), opt)
	require.NoError(t, created.Err)
	srv.ResetRequests()

	r := client.Repository.Software.Items.GetOrCreate(api.WithDryRun(ctx, true), softwareitems.ByName("tedge", "apt"), opt)
	require.NoError(t, r.Err)
	assert.Equal(t, created.Data.ID(), r.Data.ID())
	assert.Equal(t, true, r.Meta["found"])
	reqs := dataRequests(srv)
	assert.Zero(t, countMethod(reqs, http.MethodPost), "%v", reqs)
	assert.Equal(t, "/inventory/managedObjects/"+created.Data.ID(), reqs[len(reqs)-1].Path, "the found item is read")
}

// A lookup which fails creates nothing and names the reference.
func TestGetOrCreate_LookupErrorDoesNotCreate(t *testing.T) {
	_, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)

	tests := []struct {
		name   string
		failOn string
		ref    string
		run    func(c *api.Client, ref string) op.Result[jsonmodels.ManagedObject]
	}{
		{"devices ext", "/identity/", "ext:c8y_Serial:SN-1", func(c *api.Client, ref string) op.Result[jsonmodels.ManagedObject] {
			return c.Devices.GetOrCreate(t.Context(), ref, devices.CreateOptions{Name: "d1"})
		}},
		{"managedobjects name", "/inventory/managedObjects", "name:x1", func(c *api.Client, ref string) op.Result[jsonmodels.ManagedObject] {
			return c.ManagedObjects.GetOrCreate(t.Context(), ref, managedobjects.CreateOptions{Name: "x1"})
		}},
		{"managedobjects id", "/inventory/managedObjects/4242", "4242", func(c *api.Client, ref string) op.Result[jsonmodels.ManagedObject] {
			return c.ManagedObjects.GetOrCreate(t.Context(), ref, managedobjects.CreateOptions{Name: "x2"})
		}},
		{"device groups name", "/inventory/managedObjects", devicegroups.ByName("G1"), func(c *api.Client, ref string) op.Result[jsonmodels.ManagedObject] {
			return c.DeviceGroups.GetOrCreate(t.Context(), ref, devicegroups.CreateOptions{Name: "G1"})
		}},
		{"software items name", "/inventory/managedObjects", softwareitems.ByName("tedge", "apt"), func(c *api.Client, ref string) op.Result[jsonmodels.ManagedObject] {
			r := c.Repository.Software.Items.GetOrCreate(t.Context(), ref, softwareitems.CreateOptions{Body: map[string]any{"name": "tedge"}})
			return op.Result[jsonmodels.ManagedObject]{Err: r.Err, Meta: r.Meta}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := failingProxy(t, srv, tt.failOn)
			srv.ResetRequests()
			r := tt.run(client, tt.ref)
			require.Error(t, r.Err)
			assert.Contains(t, r.Err.Error(), "getOrCreate \""+tt.ref+"\": ")
			assert.True(t, core500(r.Err), "the cause is kept: %v", r.Err)
			assert.NotContains(t, r.Meta, "found")
			assert.Zero(t, countMethod(dataRequests(srv), http.MethodPost))
		})
	}
}

func core500(err error) bool {
	code, ok := api.StatusCode(err)
	return ok && code == http.StatusInternalServerError
}

func TestDevicesCreate_MarksTheDevice(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)

	body := func(opt devices.CreateOptions) string {
		var got []*http.Request
		r := client.Devices.Create(dryBodyContext(t.Context(), &got), opt)
		require.NoError(t, r.Err)
		require.Len(t, got, 1)
		return requestBody(t, got[0])
	}

	t.Run("typed fields", func(t *testing.T) {
		assert.JSONEq(t, `{"c8y_IsDevice":{},"name":"d1"}`, body(devices.CreateOptions{Name: "d1"}))
	})
	t.Run("fragments", func(t *testing.T) {
		got := body(devices.CreateOptions{Fragments: []model.Fragment{model.Frag("c8y_Hardware", map[string]any{"model": "m"})}})
		assert.JSONEq(t, `{"c8y_IsDevice":{},"c8y_Hardware":{"model":"m"}}`, got)
	})
	t.Run("no body", func(t *testing.T) {
		assert.JSONEq(t, `{"c8y_IsDevice":{}}`, body(devices.CreateOptions{}))
	})
	t.Run("map body is not modified", func(t *testing.T) {
		m := map[string]any{"name": "d1"}
		assert.JSONEq(t, `{"c8y_IsDevice":{},"name":"d1"}`, body(devices.CreateOptions{Body: m}))
		assert.Equal(t, map[string]any{"name": "d1"}, m)
	})
	t.Run("map body with the marker", func(t *testing.T) {
		assert.JSONEq(t, `{"c8y_IsDevice":{"a":1}}`, body(devices.CreateOptions{Body: map[string]any{"c8y_IsDevice": map[string]any{"a": 1}}}))
	})
	t.Run("raw body is sent unchanged", func(t *testing.T) {
		raw := `{"name":"d1"}`
		assert.Equal(t, raw, body(devices.CreateOptions{Body: json.RawMessage(raw)}))
		assert.Equal(t, raw, body(devices.CreateOptions{Body: []byte(raw)}))
		assert.Equal(t, raw, body(devices.CreateOptions{Body: raw}))
	})
}

// The family Create (agents, groups, smart groups, device profiles) adds its
// defaults to a copy of the map of the caller.
func TestFamilyCreate_DoesNotModifyTheMap(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	var got []*http.Request
	m := map[string]any{"name": "a1"}
	r := client.Agents.Create(dryBodyContext(t.Context(), &got), agents.CreateOptions{Body: m})
	require.NoError(t, r.Err)
	require.Len(t, got, 1)
	assert.JSONEq(t, `{"c8y_IsDevice":{},"com_cumulocity_model_Agent":{},"name":"a1"}`, requestBody(t, got[0]))
	assert.Equal(t, map[string]any{"name": "a1"}, m)
}

func TestIgnoreHelpers_MatchTheError(t *testing.T) {
	r := op.Failed[jsonmodels.ManagedObject](api.ErrConflict, false).IgnoreConflict()
	assert.NoError(t, r.Err)
	assert.Equal(t, op.StatusDuplicate, r.Status)

	a := op.IgnoreStatusCodes(op.Failed[jsonmodels.Alarm](&api.Error{Code: 422}, false), 422)
	assert.NoError(t, a.Err)
	assert.Equal(t, op.StatusSkipped, a.Status)

	r409 := op.IgnoreStatusCodes(op.Failed[jsonmodels.Alarm](api.ErrConflict, false), 404, 409)
	assert.NoError(t, r409.Err)
	assert.Equal(t, op.StatusDuplicate, r409.Status)

	other := op.Failed[jsonmodels.ManagedObject](&api.Error{Code: 500}, false).IgnoreConflict()
	assert.Error(t, other.Err, "only 409 is ignored")
}

func TestAlarmsCount_EncodesFiltersAsList(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	var got []*http.Request
	ctx := dryBodyContext(t.Context(), &got)

	statuses := []types.AlarmStatus{"ACTIVE", "CLEARED"}
	severities := []types.AlarmSeverity{"MAJOR", "MINOR"}
	client.Alarms.Count(ctx, alarms.CountOptions{Status: statuses, Severity: severities, Type: []string{"a", "b"}})
	client.Alarms.List(ctx, alarms.ListOptions{Status: statuses, Severity: severities, Type: []string{"a", "b"}})
	require.Len(t, got, 2)
	count, list := got[0].URL.Query(), got[1].URL.Query()
	assert.Equal(t, []string{"ACTIVE,CLEARED"}, count["status"])
	assert.Equal(t, []string{"MAJOR,MINOR"}, count["severity"])
	assert.Equal(t, []string{"a,b"}, count["type"])
	for _, k := range []string{"status", "severity", "type"} {
		assert.Equal(t, list[k], count[k], k)
	}

	got = nil
	client.Alarms.Count(ctx, alarms.CountOptions{Source: "1", WithSourceChildren: true, WithSourceAdditions: true})
	require.Len(t, got, 1)
	q := got[0].URL.Query()
	assert.Equal(t, "true", q.Get("withSourceChildren"))
	assert.Equal(t, "true", q.Get("withSourceAdditions"))
}

// TestCountOptionsTagsMatchListOptions keeps the filters of a count and of a
// list encoded alike: a field which both options have has the same url tag.
func TestCountOptionsTagsMatchListOptions(t *testing.T) {
	pairs := []struct {
		name        string
		count, list reflect.Type
	}{
		{"alarms", reflect.TypeFor[alarms.CountOptions](), reflect.TypeFor[alarms.ListOptions]()},
		{"events", reflect.TypeFor[events.CountOptions](), reflect.TypeFor[events.ListOptions]()},
		{"measurements", reflect.TypeFor[measurements.CountOptions](), reflect.TypeFor[measurements.ListOptions]()},
		{"operations", reflect.TypeFor[operations.CountOptions](), reflect.TypeFor[operations.ListOptions]()},
	}
	for _, p := range pairs {
		t.Run(p.name, func(t *testing.T) {
			listTags := map[string]string{}
			for f := range p.list.Fields() {
				listTags[f.Name] = f.Tag.Get("url")
			}
			shared := 0
			for f := range p.count.Fields() {
				want, ok := listTags[f.Name]
				if !ok || f.Tag.Get("url") == "" {
					continue
				}
				shared++
				assert.Equal(t, want, f.Tag.Get("url"), "field %s", f.Name)
			}
			assert.NotZero(t, shared)
		})
	}
}
