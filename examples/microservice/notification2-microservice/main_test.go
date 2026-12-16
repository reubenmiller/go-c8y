package main

import (
	"context"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/microservice"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The service writes a summary event for every c8y_MyEvent it gets. Its
// subscription has a TypeFilter for c8y_MyEvent, so it does not get the
// summary events back: one event gives exactly one summary, and the service
// does not write a summary of a summary.
func TestOwnWritesAreFilteredOut(t *testing.T) {
	fs, err := fakeserver.NewServer("")
	require.NoError(t, err)
	t.Cleanup(fs.Server.Close)
	t.Setenv("C8Y_BASEURL", fs.URL())
	t.Setenv("C8Y_BOOTSTRAP_TENANT", "t12345")
	t.Setenv("C8Y_BOOTSTRAP_USER", "servicebootstrap_local")
	t.Setenv("C8Y_BOOTSTRAP_PASSWORD", "bootstrap-pass")
	t.Setenv("SERVER_PORT", "")

	ms, err := microservice.New(microservice.Options{})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, ms.Bootstrap(ctx))
	assert.Equal(t, ":80", listenAddress(ms), "the default port is 80")

	connected := make(chan struct{}, 1)
	served := make(chan error, 1)
	go func() {
		served <- serve(ctx, ms, "127.0.0.1:0", func(_ string, state notification2.State, _ error) {
			if state == notification2.StateConnected {
				select {
				case connected <- struct{}{}:
				default:
				}
			}
		})
	}()
	select {
	case <-connected:
	case <-time.After(15 * time.Second):
		t.Fatal("the consumer did not connect")
	}

	tenantCtx := ms.WithServiceUser(ctx, "t12345")
	device := ms.Client.Devices.Create(tenantCtx, devices.CreateOptions{Name: "n2-example-device"})
	require.NoError(t, device.Err)
	created := ms.Client.Events.Create(tenantCtx, events.CreateOptions{
		Source: device.Data.ID(), Type: readEventType, Text: "hello", Time: time.Now(),
	})
	require.NoError(t, created.Err)

	summaries := func() int {
		n := 0
		for _, err := range ms.Client.Events.ListAll(tenantCtx, events.ListOptions{Type: summaryEventType}).Items() {
			require.NoError(t, err)
			n++
		}
		return n
	}
	require.Eventually(t, func() bool { return summaries() >= 1 }, 10*time.Second, 50*time.Millisecond, "the summary event")
	time.Sleep(time.Second)
	assert.Equal(t, 1, summaries(), "no summary of the summary")

	cancel()
	select {
	case err := <-served:
		assert.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}
}
