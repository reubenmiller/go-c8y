package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The platform ignores type, fragmentType, owner, childDeviceId and ids when a
// query is sent (the live matrix TestLive_InventoryQueryMatrix records it), so
// the lists fold the first three into the query and refuse the other two.

func TestAgentsList_FoldsTypeAndFragmentTypeIntoQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	res := client.Agents.List(ctx, agents.ListOptions{Query: "$filter=(name eq 'a*')", Type: "myType", FragmentType: "c8y_X"})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "$filter=((name eq 'a*')) and (type eq 'myType') and has(c8y_X)", q.Get("q"))
	assert.False(t, q.Has("type"))
	assert.False(t, q.Has("fragmentType"))

	// without a query nothing is folded and the parameters are sent as they are
	res = client.Agents.List(ctx, agents.ListOptions{Type: "myType"})
	require.NoError(t, res.Err)
	q = res.Request.URL.Query()
	assert.Equal(t, "myType", q.Get("type"))
	assert.False(t, q.Has("q"))
}

func TestManagedObjectsListAndCount_FoldFiltersIntoQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	opt := managedobjects.ListOptions{
		DeviceQuery:  "$filter=(has(c8y_IsDevice))",
		Type:         "t1",
		FragmentType: "c8y_X",
		Owner:        "me",
		Text:         "abc",
		OnlyRoots:    true,
	}
	for name, req := range map[string]func() (map[string][]string, error){
		"List": func() (map[string][]string, error) {
			res := client.ManagedObjects.List(ctx, opt)
			if res.Err != nil {
				return nil, res.Err
			}
			return res.Request.URL.Query(), nil
		},
		"Count": func() (map[string][]string, error) {
			res := client.ManagedObjects.Count(ctx, opt)
			if res.Err != nil {
				return nil, res.Err
			}
			return res.Request.URL.Query(), nil
		},
	} {
		q, err := req()
		require.NoError(t, err, name)
		assert.Equal(t, []string{"$filter=((has(c8y_IsDevice))) and (type eq 't1') and has(c8y_X) and (owner eq 'me')"}, q["q"], name)
		for _, k := range []string{"type", "fragmentType", "owner"} {
			assert.NotContains(t, q, k, "%s sends no %s parameter", name, k)
		}
		// applied together with a query: sent as they are
		assert.Equal(t, []string{"abc"}, q["text"], name)
		assert.Equal(t, []string{"true"}, q["onlyRoots"], name)
	}

	// the query parameter is folded the same way
	res := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: "$filter=(name eq 'a')", Type: "t1"})
	require.NoError(t, res.Err)
	assert.Equal(t, "$filter=((name eq 'a')) and (type eq 't1')", res.Request.URL.Query().Get("query"))
	assert.False(t, res.Request.URL.Query().Has("type"))

	// without a query the parameters are sent as they are
	res = client.ManagedObjects.List(ctx, managedobjects.ListOptions{Type: "t1", Owner: "me", IDs: []string{"1", "2"}, ChildDeviceID: "5"})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "t1", q.Get("type"))
	assert.Equal(t, "me", q.Get("owner"))
	assert.Equal(t, "1,2", q.Get("ids"))
	assert.Equal(t, "5", q.Get("childDeviceId"))
	assert.False(t, q.Has("q"))
	assert.False(t, q.Has("query"))
}

func TestManagedObjectsList_RejectsFiltersThePlatformIgnoresWithQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	cases := []struct {
		name string
		opt  managedobjects.ListOptions
		want []string
	}{
		{"ids with DeviceQuery", managedobjects.ListOptions{DeviceQuery: "$filter=(has(a))", IDs: []string{"1"}}, []string{"IDs", "DeviceQuery"}},
		{"ids with Query", managedobjects.ListOptions{Query: "$filter=(has(a))", IDs: []string{"1"}}, []string{"IDs", "Query"}},
		{"childDeviceId with DeviceQuery", managedobjects.ListOptions{DeviceQuery: "$filter=(has(a))", ChildDeviceID: "9"}, []string{"ChildDeviceID", "DeviceQuery"}},
		{"both", managedobjects.ListOptions{Query: "x", DeviceQuery: "y", IDs: []string{"1"}, ChildDeviceID: "9"}, []string{"IDs and ChildDeviceID", "Query and DeviceQuery"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := client.ManagedObjects.List(ctx, tc.opt)
			require.Error(t, res.Err)
			assert.Equal(t, op.StatusFailed, res.Status)
			assert.Nil(t, res.Request, "no request is made")
			assert.False(t, res.Retryable)
			for _, w := range tc.want {
				assert.Contains(t, res.Err.Error(), w)
			}
			cnt := client.ManagedObjects.Count(ctx, tc.opt)
			require.Error(t, cnt.Err)
			assert.Equal(t, res.Err.Error(), cnt.Err.Error())
			_, err := client.ManagedObjects.ListAll(context.Background(), tc.opt).Collect()
			assert.EqualError(t, err, res.Err.Error(), "ListAll")
		})
	}
}

func TestDevicesList_RejectsIDs(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	res := client.Devices.List(ctx, devices.ListOptions{IDs: []string{"1", "2"}})
	require.Error(t, res.Err)
	assert.Equal(t, op.StatusFailed, res.Status)
	assert.Nil(t, res.Request)
	assert.Contains(t, res.Err.Error(), "IDs")
	assert.Contains(t, res.Err.Error(), "Query")
}
