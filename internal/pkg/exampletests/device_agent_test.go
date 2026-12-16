package exampletests

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An operation which is created while the realtime connection is down is
// handled once and reported SUCCESSFUL: after the reconnect the example lists
// the pending operations again, as docs/OBSERVABILITY.md says. The fake server
// answers a subscribe after 150 ms, like the platform, and the test drops the
// websocket with the control endpoint. Ctrl-C ends the example cleanly.
func TestDeviceAgentHandlesAnOperationCreatedDuringADrop(t *testing.T) {
	skipShort(t)
	fs, client := newServer(t)
	fs.Realtime.SetSubscribeDelay(150 * time.Millisecond)
	bin := goBuild(t, "examples/device-agent")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	device := client.Devices.Create(ctx, devices.CreateOptions{Name: "agent-under-test"})
	require.NoError(t, device.Err)
	id := device.Data.ID()

	agent := start(t, bin, clientEnv(fs.URL()), "-device", id)
	agent.waitFor(t, "waiting for operations", 30*time.Second)

	restart := func(description string) string {
		created := client.Operations.Create(ctx, operations.CreateOptions{
			DeviceID:    id,
			Description: description,
			Fragments:   []model.Fragment{model.Frag("c8y_Restart", map[string]any{})},
		})
		require.NoError(t, created.Err)
		return created.Data.ID()
	}
	wait := func(opID string) {
		res := client.Operations.Wait(ctx, opID, operations.WaitOptions{
			Status:   []types.OperationStatus{types.OperationStatusSuccessful, types.OperationStatusFailed},
			Interval: 100 * time.Millisecond, MaxInterval: 500 * time.Millisecond,
		})
		require.NoError(t, res.Err)
		require.Equal(t, types.OperationStatusSuccessful, res.Data.Status(), agent.out.String())
	}

	// the stream path works before the drop
	wait(restart("before the drop"))

	// drop the websocket and create an operation while the client reconnects
	resp, err := http.Post(fs.URL()+"/_fake/realtime/drop", "", nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	during := restart("during the drop")
	wait(during)

	assert.Equal(t, 1, strings.Count(agent.out.String(), "operation received id="+during),
		"the operation is handled once:\n%s", agent.out.String())
	agent.waitFor(t, "the realtime connection is back", 30*time.Second)

	if runtime.GOOS != "windows" {
		require.NoError(t, agent.cmd.Process.Signal(os.Interrupt))
		select {
		case err := <-agent.done:
			assert.NoError(t, err, "Ctrl-C is a clean stop:\n%s", agent.out.String())
		case <-time.After(15 * time.Second):
			t.Fatalf("the agent did not stop on Ctrl-C:\n%s", agent.out.String())
		}
	}
}
