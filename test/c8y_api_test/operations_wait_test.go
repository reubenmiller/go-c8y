package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Operations_Wait(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	device := testcore.CreateDeviceAgent(t, client).Data

	newOperation := func() string {
		created := client.Operations.Create(ctx, operations.CreateOptions{Body: map[string]any{
			"deviceId":    device.ID(),
			"c8y_Restart": map[string]any{},
			"description": "wait test",
		}})
		require.NoError(t, created.Err)
		return created.Data.ID()
	}
	fast := operations.WaitOptions{Interval: 10 * time.Millisecond, MaxInterval: 50 * time.Millisecond}

	// The device sets EXECUTING, then SUCCESSFUL, while the caller waits.
	id := newOperation()
	go func() {
		time.Sleep(100 * time.Millisecond)
		client.Operations.Update(ctx, id, operations.UpdateOptions{Status: types.OperationStatusExecuting})
		time.Sleep(100 * time.Millisecond)
		client.Operations.Update(ctx, id, operations.UpdateOptions{Status: types.OperationStatusSuccessful})
	}()
	waitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	done := client.Operations.Wait(waitCtx, id, fast)
	require.NoError(t, done.Err)
	assert.Equal(t, types.OperationStatusSuccessful, done.Data.Status())

	// A failed operation gives ErrFailed and the reason.
	id = newOperation()
	client.Operations.Update(ctx, id, operations.UpdateOptions{Status: types.OperationStatusFailed, FailureReason: "disk full"})
	failed := client.Operations.Wait(waitCtx, id, fast)
	require.ErrorIs(t, failed.Err, operations.ErrFailed)
	assert.Equal(t, "disk full", failed.Data.FailureReason())

	// Counting what the device has.
	count := client.Operations.Count(ctx, operations.CountOptions{DeviceID: device.ID()})
	require.NoError(t, count.Err)
	assert.Equal(t, int64(2), count.Data)
}

func Test_Count_EventsAndMeasurements(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	device := testcore.CreateDevice(t, client).Data

	require.NoError(t, client.Events.Create(ctx, events.CreateOptions{Source: device.ID(), Type: "c8y_CountTest", Text: "a", Time: time.Now()}).Err)
	require.NoError(t, client.Events.Create(ctx, events.CreateOptions{Source: device.ID(), Type: "c8y_CountTest", Text: "b", Time: time.Now()}).Err)
	testcore.SleepIfLive(time.Second)

	eventCount := client.Events.Count(ctx, events.CountOptions{Source: device.ID(), Type: "c8y_CountTest"})
	require.NoError(t, eventCount.Err)
	assert.Equal(t, int64(2), eventCount.Data)

	measurementCount := client.Measurements.Count(ctx, measurements.CountOptions{Source: device.ID()})
	require.NoError(t, measurementCount.Err)
	assert.Equal(t, int64(0), measurementCount.Data)
}
