package operations_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCountRequest(t *testing.T) {
	client, seen := scriptedClient(t, step{200, `{"operations":[{"id":"1"}],"statistics":{"currentPage":1,"pageSize":1,"totalPages":7}}`})
	res := client.Operations.Count(context.Background(), operations.CountOptions{DeviceID: "12", Status: types.OperationStatusPending})
	require.NoError(t, res.Err)
	assert.Equal(t, int64(7), res.Data)
	assert.Equal(t, []string{"GET /devicecontrol/operations?deviceId=12&pageSize=1&status=PENDING&withTotalPages=true"}, seen())
}

func TestCountWithoutTotal(t *testing.T) {
	client, _ := scriptedClient(t, step{200, `{"operations":[]}`})
	res := client.Operations.Count(context.Background(), operations.CountOptions{})
	require.ErrorIs(t, res.Err, core.ErrNoTotal)
	assert.Zero(t, res.Data)
}

func TestCountResolvesTheDevice(t *testing.T) {
	// The scripted answer has no managed object, so the name does not resolve.
	client, seen := scriptedClient(t, step{200, `{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":1}}`})
	res := client.Operations.Count(context.Background(), operations.CountOptions{DeviceID: managedobjects.ByName("dev01")})
	require.Error(t, res.Err)
	assert.True(t, core.IsNotFound(res.Err))
	assert.Len(t, seen(), 1, "only the lookup was sent")
}

func TestCountFailedRequest(t *testing.T) {
	client, _ := scriptedClient(t, step{500, `{"error":"general/internal","message":"boom"}`})
	res := client.Operations.Count(context.Background(), operations.CountOptions{})
	require.Error(t, res.Err)
	assert.Zero(t, res.Data)
}

func TestListGetCreateUpdate(t *testing.T) {
	ctx := context.Background()
	client, seen := scriptedClient(t, step{200, `{"operations":[{"id":"1","status":"PENDING"}],"statistics":{"currentPage":1,"pageSize":5}}`})
	list := client.Operations.List(ctx, operations.ListOptions{DeviceID: "12", AgentID: "13"})
	require.NoError(t, list.Err)
	assert.Contains(t, seen()[0], "agentId=13")

	client, seen = scriptedClient(t, step{201, `{"id":"2","status":"PENDING","deviceId":"12"}`})
	created := client.Operations.Create(ctx, operations.CreateOptions{
		DeviceID:  "12",
		Fragments: []model.Fragment{model.Frag("c8y_Restart", map[string]any{})},
	})
	require.NoError(t, created.Err)
	assert.Equal(t, "2", created.Data.ID())
	assert.Equal(t, []string{"POST /devicecontrol/operations"}, seen())

	client, seen = scriptedClient(t, step{200, `{"id":"2","status":"EXECUTING"}`})
	updated := client.Operations.Update(ctx, "2", operations.UpdateOptions{Status: types.OperationStatusExecuting})
	require.NoError(t, updated.Err)
	got := client.Operations.Get(ctx, "2", operations.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, types.OperationStatusExecuting, got.Data.Status())
	assert.Equal(t, []string{"PUT /devicecontrol/operations/2", "GET /devicecontrol/operations/2"}, seen())
}

func TestDeleteManyDryRun(t *testing.T) {
	client, seen := scriptedClient(t, step{204, ``})
	res := client.Operations.DeleteMany(api.WithDryRun(context.Background(), true), operations.DeleteManyOptions{DeviceID: "12", Status: types.OperationStatusFailed})
	require.NoError(t, res.Err)
	require.NotNil(t, res.Request)
	assert.Equal(t, "DELETE", res.Request.Method)
	assert.Empty(t, seen())
}
