package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The platform ignores type and fragmentType when q is set (see the live test
// TestLive_DevicesList_QueryCombinedWithFilters), so Devices.List folds them
// into q and does not send them as parameters.
func TestDevicesList_FoldsTypeAndFragmentTypeIntoQuery(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := api.WithDryRun(context.Background(), true)

	res := client.Devices.List(ctx, devices.ListOptions{Type: "t1", FragmentType: "c8y_X", Text: "abc"})
	require.NoError(t, res.Err)
	q := res.Request.URL.Query()
	assert.Equal(t, "$filter=(type eq 't1') and has(c8y_X)", q.Get("q"))
	assert.Empty(t, q["type"])
	assert.Empty(t, q["fragmentType"])
	assert.Equal(t, "abc", q.Get("text"))

	res = client.Devices.List(ctx, devices.ListOptions{Type: "t1", Query: "$filter=(name eq 'a') $orderby=name"})
	require.NoError(t, res.Err)
	assert.Equal(t, "$filter=((name eq 'a')) and (type eq 't1') $orderby=name", res.Request.URL.Query().Get("q"))

	res = client.Devices.List(ctx, devices.ListOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, "$filter=(has(c8y_IsDevice))", res.Request.URL.Query().Get("q"))
}
