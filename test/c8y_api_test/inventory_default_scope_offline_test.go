package api_test

import (
	"context"
	"iter"
	"net/url"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartgroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The typed inventory lists send the scope of their service when the query is
// empty (spec: "Typed inventory lists are scoped by default").

func names(t *testing.T, seq iter.Seq2[jsonmodels.ManagedObject, error]) []string {
	t.Helper()
	var out []string
	for item, err := range seq {
		require.NoError(t, err)
		out = append(out, item.Name())
	}
	return out
}

// inventoryRequests returns the inventory reads the fake server has seen (the
// first call of a client also fetches a token).
func inventoryRequests(srv *fakeserver.FakeServer) []fakeserver.CapturedRequest {
	var out []fakeserver.CapturedRequest
	for _, r := range srv.Requests() {
		if r.Method == "GET" && r.Path == "/inventory/managedObjects" {
			out = append(out, r)
		}
	}
	return out
}

// lastQuery decodes a raw query string.
func lastQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	v, err := url.ParseQuery(raw)
	require.NoError(t, err)
	return v
}

func seedKinds(t *testing.T, client *api.Client) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, client.DeviceGroups.Create(ctx, managedobjects.CreateOptions{Name: "group-1"}).Err)
	require.NoError(t, client.SmartGroups.Create(ctx, managedobjects.CreateOptions{Name: "smart-1"}).Err)
	require.NoError(t, client.DeviceProfiles.Create(ctx, managedobjects.CreateOptions{Name: "profile-1"}).Err)
	// an agent which is not a device
	require.NoError(t, client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{
		Body: map[string]any{"name": "svc-agent", "com_cumulocity_model_Agent": map[string]any{}},
	}).Err)
}

func TestDeviceGroups_EmptyOptionsListGroupsOnly(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	seedKinds(t, client)
	ctx := context.Background()

	srv.ResetRequests()
	res := client.DeviceGroups.List(ctx, devicegroups.ListOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, []string{"group-1"}, names(t, res.Items()))
	reqs := inventoryRequests(srv)
	require.Len(t, reqs, 1)
	q := lastQuery(t, reqs[0].RawQuery)
	assert.Equal(t, "$filter=has(c8y_IsDeviceGroup)", q.Get("query"))
	assert.Equal(t, "false", q.Get("withChildren"))

	srv.ResetRequests()
	assert.Equal(t, []string{"group-1"}, names(t, client.DeviceGroups.ListAll(ctx, devicegroups.ListOptions{}).Items()))
	reqs = inventoryRequests(srv)
	require.NotEmpty(t, reqs)
	q = lastQuery(t, reqs[0].RawQuery)
	assert.Equal(t, "2000", q.Get("pageSize"))
	assert.Equal(t, "$filter=(_id gt '0' and (has(c8y_IsDeviceGroup))) $orderby=_id asc", q.Get("query"))
	assert.Equal(t, "false", q.Get("withChildren"))
	assert.False(t, q.Has("q"))
}

func TestTypedLists_EmptyOptionsAreScoped(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	seedKinds(t, client)
	ctx := context.Background()

	tests := []struct {
		name  string
		list  func() ([]string, error)
		query string
		want  string
	}{
		{"agents", func() ([]string, error) {
			r := client.Agents.List(ctx, agents.ListOptions{})
			return names(t, r.Items()), r.Err
		}, "$filter=has(com_cumulocity_model_Agent)", "svc-agent"},
		{"smart groups", func() ([]string, error) {
			r := client.SmartGroups.List(ctx, smartgroups.ListOptions{})
			return names(t, r.Items()), r.Err
		}, "$filter=type eq 'c8y_DynamicGroup'", "smart-1"},
		{"device profiles", func() ([]string, error) {
			r := client.DeviceProfiles.List(ctx, deviceprofiles.ListOptions{})
			return names(t, r.Items()), r.Err
		}, "$filter=type eq 'c8y_Profile'", "profile-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv.ResetRequests()
			got, err := tt.list()
			require.NoError(t, err)
			assert.Equal(t, []string{tt.want}, got)
			reqs := inventoryRequests(srv)
			require.Len(t, reqs, 1)
			q := lastQuery(t, reqs[0].RawQuery)
			assert.Equal(t, tt.query, q.Get("query"))
			assert.False(t, q.Has("q"))
		})
	}
}

func TestDeviceGroups_TypeWithoutQueryIsFoldedIntoScope(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	res := client.DeviceGroups.List(ctx, devicegroups.ListOptions{Type: devicegroups.TypeDeviceSubGroup})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "$filter=(has(c8y_IsDeviceGroup)) and (type eq 'c8y_DeviceSubgroup')", q.Get("query"))
	assert.False(t, q.Has("type"))
}

func TestDeviceGroups_CallersQueryIsNotScoped(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()

	srv.ResetRequests()
	query := "$filter=(has(c8y_IsDeviceGroup)) $orderby=name"
	for _, err := range client.DeviceGroups.ListAll(ctx, devicegroups.ListOptions{Query: query}).Items() {
		require.NoError(t, err)
	}
	reqs := inventoryRequests(srv)
	require.NotEmpty(t, reqs)
	// the keyset wraps the query of the caller; the query itself is not widened
	assert.Contains(t, lastQuery(t, reqs[0].RawQuery).Get("query"), "has(c8y_IsDeviceGroup)", reqs[0].RawQuery)

	res := client.DeviceGroups.List(api.WithDryRun(ctx, true), devicegroups.ListOptions{Query: "$filter=name eq 'x'"})
	require.NoError(t, res.Err)
	assert.Equal(t, "$filter=name eq 'x'", res.Request.URL.Query().Get("query"))
}

func TestAgents_NotADeviceIsListedAndFound(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	seedKinds(t, client)
	ctx := context.Background()

	srv.ResetRequests()
	assert.Equal(t, []string{"svc-agent"}, names(t, client.Agents.ListAll(ctx, agents.ListOptions{}).Items()))
	for _, r := range inventoryRequests(srv) {
		q := lastQuery(t, r.RawQuery)
		assert.True(t, q.Has("query"), r.RawQuery)
		assert.False(t, q.Has("q"), r.RawQuery)
	}

	srv.ResetRequests()
	got := client.Agents.Get(ctx, agents.ByName("svc-agent"), agents.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, "svc-agent", got.Data.Name())
	for _, r := range inventoryRequests(srv) {
		q := lastQuery(t, r.RawQuery)
		assert.False(t, q.Has("q"), r.RawQuery)
	}
}
