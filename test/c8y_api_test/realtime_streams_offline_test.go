package api_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// waitSubscribed waits until the fake server holds a subscription on pattern.
func waitSubscribed(t *testing.T, srv *fakeserver.FakeServer, pattern string) *fakeserver.RealtimeConnection {
	t.Helper()
	conn := waitForRealtimeConn(t, srv, 3*time.Second)
	require.Eventually(t, func() bool {
		return slices.Contains(conn.Subscriptions(), pattern)
	}, 3*time.Second, 20*time.Millisecond, "subscription %s", pattern)
	return conn
}

// firstItem reads the first item of an Items sequence in a goroutine.
func firstItem[T any](items func(yield func(T, error) bool)) <-chan error {
	out := make(chan error, 1)
	go func() {
		for _, err := range items {
			out <- err
			return
		}
		out <- nil
	}()
	return out
}

// Close of a stream whose consumer stopped reading returns at once and
// releases the connection for the other streams.
func TestRealtimeStreams_CloseDoesNotWaitForConsumer(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	defer client.Realtime().Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	stalled := client.Alarms.SubscribeStream(ctx, "*")
	require.NoError(t, stalled.Err)
	other := client.Events.SubscribeStream(ctx, "*")
	require.NoError(t, other.Err)
	defer other.Data.Close()

	waitSubscribed(t, srv, "/alarms/*")
	conn := waitSubscribed(t, srv, "/events/*")

	// nobody reads the alarm stream
	for i := 0; i < 50; i++ {
		require.NoError(t, conn.PushData("/alarms/1", "CREATE", map[string]any{"id": "1", "type": "t"}))
	}

	// The connection is stalled: the event, sent after the alarms, does not
	// reach the second stream while the first one is full. Without this wait
	// Close could win the race with the delivery of the alarms and pass on a
	// hub which blocks.
	next := firstItem(other.Data.Items())
	require.NoError(t, conn.PushData("/events/1", "CREATE", map[string]any{"id": "1", "type": "t"}))
	select {
	case err := <-next:
		t.Fatalf("the connection is not stalled by the consumer which stopped reading (err=%v)", err)
	case <-time.After(500 * time.Millisecond):
	}

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_ = stalled.Data.Close()
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not return within a second although the consumer stopped reading")
	}

	// the event which waited is delivered once the stalled stream is closed
	select {
	case err := <-next:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("the second stream received nothing after the first one was closed")
	}
}

// Closing one of two streams on the same pattern ends only that stream, and
// the pattern is unsubscribed when the last stream is closed.
func TestRealtimeStreams_TwoStreamsOnOnePattern(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	defer client.Realtime().Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	first := client.Alarms.SubscribeStream(ctx, "*")
	require.NoError(t, first.Err)
	second := client.Alarms.SubscribeStream(ctx, "*")
	require.NoError(t, second.Err)
	defer second.Data.Close()
	conn := waitSubscribed(t, srv, "/alarms/*")

	require.NoError(t, first.Data.Close())

	next := firstItem(second.Data.Items())
	require.NoError(t, conn.PushData("/alarms/7", "CREATE", map[string]any{"id": "7", "type": "t"}))
	select {
	case err := <-next:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("closing the first stream ended the second stream on the same pattern")
	}
	assert.Empty(t, srv.Realtime.Unsubscribes(), "the pattern is still in use")

	require.NoError(t, second.Data.Close())
	require.Eventually(t, func() bool {
		return slices.Equal(srv.Realtime.Unsubscribes(), []string{"/alarms/*"})
	}, 3*time.Second, 20*time.Millisecond, "unsubscribes: %v", srv.Realtime.Unsubscribes())
}
