package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A stream is active when SubscribeStream returns: the operation which is
// created right after the return reaches the stream. The fake server answers the
// subscribe after 150 ms, as the platform does after about 130 ms.
func TestRealtimeOffline_SubscribeStreamIsActiveOnReturn(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test, the live variant is TestLive_RealtimeSubscribeReady")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	defer client.Realtime().Close()
	srv.Realtime.SetSubscribeDelay(150 * time.Millisecond)
	device := testcore.CreateDeviceAgent(t, client)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	start := time.Now()
	stream := client.Operations.SubscribeStream(ctx, device.Data.ID(), operations.SubscribeStreamOptions{})
	require.NoError(t, stream.Err)
	defer stream.Data.Close()
	assert.GreaterOrEqual(t, time.Since(start), 150*time.Millisecond)

	OperationSenderFactory(client, device.Data.ID(), t)()
	select {
	case err := <-firstItem(stream.Data.Items()):
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the operation created right after SubscribeStream did not reach the stream")
	}
}

// An unknown id is a rejected channel, not a retryable error.
func TestRealtimeOffline_SubscribeStreamRejectedChannel(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test, the live variant is TestLive_RealtimeSubscribeReady")
	}
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	defer client.Realtime().Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	res := client.Operations.SubscribeStream(ctx, "999999999999", operations.SubscribeStreamOptions{})
	require.Error(t, res.Err)
	assert.ErrorIs(t, res.Err, realtime.ErrSubscriptionRejected)
	assert.False(t, res.Retryable)
}

// Live: the platform acknowledges the subscription of an agent channel before
// SubscribeStream returns, so the first operation reaches the stream, and it
// rejects the channel of an unknown id.
func TestLive_RealtimeSubscribeReady(t *testing.T) {
	testcore.SkipOffline(t, "requires the platform")
	client := testcore.CreateTestClient(t)
	defer client.Realtime().Close()
	device := testcore.CreateDeviceAgent(t, client)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	stream := client.Operations.SubscribeStream(ctx, device.Data.ID(), operations.SubscribeStreamOptions{})
	require.NoError(t, stream.Err)
	defer stream.Data.Close()

	// no sleep: the subscription is active
	OperationSenderFactory(client, device.Data.ID(), t)()
	select {
	case err := <-firstItem(stream.Data.Items()):
		assert.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the operation created right after SubscribeStream did not reach the stream")
	}

	for _, id := range []string{"999999999999"} {
		res := client.Operations.SubscribeStream(ctx, id, operations.SubscribeStreamOptions{})
		require.Error(t, res.Err, id)
		assert.ErrorIs(t, res.Err, realtime.ErrSubscriptionRejected, id)
		assert.False(t, res.Retryable, id)
	}
}
