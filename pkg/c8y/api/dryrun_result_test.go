package api_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Under dry run nothing is sent: the result is Skipped (not Created/NoContent),
// has no error, and carries the request that would have been sent.
func Test_DryRun_ResultIsSkippedWithRequest(t *testing.T) {
	client, stop := examplesetup.New()
	defer stop()

	ctx := api.WithDryRun(context.Background(), true)

	created := client.Alarms.Create(ctx, alarms.CreateOptions{})
	require.NoError(t, created.Err)
	assert.Equal(t, op.StatusSkipped, created.Status)
	assert.True(t, created.DryRun)
	assert.True(t, op.IsSuccess(created))
	require.NotNil(t, created.Request)
	assert.Equal(t, "POST", created.Request.Method)
	assert.Contains(t, created.Meta["reason"], "dry run")

	deleted := client.ManagedObjects.Delete(ctx, "123", managedobjects.DeleteOptions{})
	require.NoError(t, deleted.Err)
	assert.Equal(t, op.StatusSkipped, deleted.Status)
	assert.True(t, deleted.DryRun)
	require.NotNil(t, deleted.Request)
	assert.Equal(t, "DELETE", deleted.Request.Method)
}

// A create in a dry run returns a value with the placeholder id and the fields
// of the request body, so the dry run is obvious. No request is sent.
func Test_DryRun_CreateReturnsPlaceholderID(t *testing.T) {
	client, stop := examplesetup.New()
	defer stop()
	ctx := api.WithDryRun(context.Background(), true)
	var sent atomic.Int64
	ctx = api.WithDryRunHandler(ctx, func(*http.Request) { sent.Add(1) })

	mo := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "dev-1", "c8y_IsDevice": map[string]any{}}})
	require.NoError(t, mo.Err)
	assert.True(t, mo.DryRun)
	assert.Equal(t, core.DryRunID, mo.Data.ID())
	assert.Equal(t, "dev-1", mo.Data.Name())
	assert.True(t, mo.Data.Exists("c8y_IsDevice"))

	alarm := client.Alarms.Create(ctx, alarms.CreateOptions{Body: map[string]any{"type": "t", "text": "x", "severity": "MAJOR"}})
	require.NoError(t, alarm.Err)
	assert.True(t, alarm.DryRun)
	assert.Equal(t, core.DryRunID, alarm.Data.ID())
	assert.Equal(t, "t", alarm.Data.Type())

	m := client.Measurements.Create(ctx, measurements.CreateOptions{
		Source: "12",
		Type:   "t",
		Time:   time.Now(),
		Values: []model.MeasurementFragment{model.MeasurementValue("c8y_Temperature", "T", 1, "C")},
	})
	require.NoError(t, m.Err)
	assert.True(t, m.DryRun)
	assert.Equal(t, core.DryRunID, m.Data.ID())
	assert.Equal(t, 1.0, m.Data.Get("c8y_Temperature.T.value").Float())

	// the handler saw the three requests, and nothing else was sent
	assert.Equal(t, int64(3), sent.Load())

	// a call which is not a create keeps the zero value
	deleted := client.ManagedObjects.Delete(ctx, "123", managedobjects.DeleteOptions{})
	assert.True(t, deleted.DryRun)
}
