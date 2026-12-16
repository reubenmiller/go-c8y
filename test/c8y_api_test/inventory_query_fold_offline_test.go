package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartgroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The platform ignores type, fragmentType, owner, childDeviceId, childAdditionId,
// childAssetId and ids when a query is sent (the live matrix
// TestLive_InventoryQueryMatrix records it), so the lists fold the first three
// into the query and refuse the other four.

func TestAgentsList_FoldsTypeAndFragmentTypeIntoQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	res := client.Agents.List(ctx, agents.ListOptions{Query: "$filter=(name eq 'a*')", Type: "myType", FragmentType: "c8y_X"})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "$filter=((name eq 'a*')) and (type eq 'myType') and has(c8y_X)", q.Get("query"))
	assert.False(t, q.Has("type"))
	assert.False(t, q.Has("fragmentType"))
	assert.False(t, q.Has("q"))

	// without a query the filter is folded into the scope of agents
	res = client.Agents.List(ctx, agents.ListOptions{Type: "myType"})
	require.NoError(t, res.Err)
	q = res.Request.URL.Query()
	assert.Equal(t, "$filter=(has(com_cumulocity_model_Agent)) and (type eq 'myType')", q.Get("query"))
	assert.False(t, q.Has("type"))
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
	res = client.ManagedObjects.List(ctx, managedobjects.ListOptions{Type: "t1", Owner: "me", IDs: []string{"1", "2"}, ChildDeviceID: "5", ChildAdditionID: "6", ChildAssetID: "7"})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "t1", q.Get("type"))
	assert.Equal(t, "me", q.Get("owner"))
	assert.Equal(t, "1,2", q.Get("ids"))
	assert.Equal(t, "5", q.Get("childDeviceId"))
	assert.Equal(t, "6", q.Get("childAdditionId"))
	assert.Equal(t, "7", q.Get("childAssetId"))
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
		{"childAdditionId with Query", managedobjects.ListOptions{Query: "$filter=(has(a))", ChildAdditionID: "7"}, []string{"ChildAdditionID", "Query"}},
		{"childAssetId with DeviceQuery", managedobjects.ListOptions{DeviceQuery: "$filter=(has(a))", ChildAssetID: "8"}, []string{"ChildAssetID", "DeviceQuery"}},
		{"both", managedobjects.ListOptions{Query: "x", DeviceQuery: "y", IDs: []string{"1"}, ChildDeviceID: "9", ChildAdditionID: "7", ChildAssetID: "8"}, []string{"IDs and ChildDeviceID and ChildAdditionID and ChildAssetID", "Query and DeviceQuery"}},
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

func TestDevicesFind_FoldsFiltersIntoQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	res := client.Devices.Find(ctx, devices.FindOptions{Query: "$filter=(name eq 'a*')", Type: "myType", FragmentType: "c8y_X"})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "$filter=((name eq 'a*')) and (type eq 'myType') and has(c8y_X)", q.Get("query"))
	assert.False(t, q.Has("type"))
	assert.False(t, q.Has("fragmentType"))

	// without a query nothing is folded and the parameters are sent as they are
	res = client.Devices.Find(ctx, devices.FindOptions{Type: "myType", IDs: []string{"1"}})
	require.NoError(t, res.Err)
	q = res.Request.URL.Query()
	assert.Equal(t, "myType", q.Get("type"))
	assert.Equal(t, "1", q.Get("ids"))
	assert.False(t, q.Has("query"))
}

func TestDevicesFind_RejectsIDsWithQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	res := client.Devices.Find(ctx, devices.FindOptions{Query: "$filter=(name eq 'a*')", IDs: []string{"1", "2"}})
	require.Error(t, res.Err)
	assert.Equal(t, op.StatusFailed, res.Status)
	assert.Nil(t, res.Request, "no request is made")
	assert.Contains(t, res.Err.Error(), "IDs")
	assert.Contains(t, res.Err.Error(), "Query")
}

func TestGroupLists_FoldTypeAndFragmentTypeIntoQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	const query = "$filter=(name eq 'g*')"
	const folded = "$filter=((name eq 'g*')) and (type eq 'myType') and has(c8y_X)"
	for name, list := range map[string]func(query string) op.Result[jsonmodels.ManagedObject]{
		"devicegroups": func(q string) op.Result[jsonmodels.ManagedObject] {
			return client.DeviceGroups.List(ctx, devicegroups.ListOptions{Query: q, Type: "myType", FragmentType: "c8y_X"})
		},
		"deviceprofiles": func(q string) op.Result[jsonmodels.ManagedObject] {
			return client.DeviceProfiles.List(ctx, deviceprofiles.ListOptions{Query: q, Type: "myType", FragmentType: "c8y_X"})
		},
		"smartgroups": func(q string) op.Result[jsonmodels.ManagedObject] {
			return client.SmartGroups.List(ctx, smartgroups.ListOptions{Query: q, Type: "myType", FragmentType: "c8y_X"})
		},
	} {
		res := list(query)
		require.NoError(t, res.Err, name)
		q := res.Request.URL.Query()
		assert.Equal(t, folded, q.Get("query"), name)
		assert.False(t, q.Has("type"), name)
		assert.False(t, q.Has("fragmentType"), name)

		// without a query the filters are folded into the scope of the service
		res = list("")
		require.NoError(t, res.Err, name)
		q = res.Request.URL.Query()
		assert.Contains(t, q.Get("query"), "(type eq 'myType') and has(c8y_X)", name)
		assert.False(t, q.Has("type"), name)
		assert.False(t, q.Has("fragmentType"), name)
	}
}
