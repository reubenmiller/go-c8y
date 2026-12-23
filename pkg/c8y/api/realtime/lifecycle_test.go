package realtime

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/goroutines"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newFakeClient returns a client connected to the fake server, with a short
// reconnect interval.
func newFakeClient(t *testing.T, retry time.Duration) (*Client, *fakeserver.FakeServer) {
	t.Helper()
	srv := fakeserver.New(t)
	c, err := NewClient(nil, ClientOptions{Host: srv.URL(), Tenant: "t12345", Username: "admin", Password: "pw"})
	require.NoError(t, err)
	c.retryInterval = retry
	t.Cleanup(func() { _ = c.Close() })
	return c, srv
}

func waitConn(t *testing.T, srv *fakeserver.FakeServer, pattern string) *fakeserver.RealtimeConnection {
	t.Helper()
	var conn *fakeserver.RealtimeConnection
	require.Eventually(t, func() bool {
		for _, c := range srv.Realtime.Connections() {
			if slices.Contains(c.Subscriptions(), pattern) {
				conn = c
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond, "subscription %s", pattern)
	return conn
}

func publish(t *testing.T, conn *fakeserver.RealtimeConnection, channel string) {
	t.Helper()
	require.NoError(t, conn.PushData(channel, "CREATE", map[string]any{"id": "1"}))
}

func nextItem(t *testing.T, s *stream.Stream[StreamData[jsondoc.JSONDoc]]) error {
	t.Helper()
	out := make(chan error, 1)
	go func() {
		for _, err := range s.Items() {
			out <- err
			return
		}
		out <- errors.New("the stream ended")
	}()
	select {
	case err := <-out:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("no message within 5 seconds")
		return nil
	}
}

// The client starts no goroutine before the first connect.
func TestClient_StartsNothingBeforeConnect(t *testing.T) {
	// goroutines of an earlier test may still be winding down: wait until the
	// count is stable, so the baseline is not one of them
	baseline := goroutines.Count()
	for range 50 {
		time.Sleep(20 * time.Millisecond)
		if now := goroutines.Count(); now == baseline {
			break
		} else {
			baseline = now
		}
	}
	c, _ := newFakeClient(t, time.Second)
	assert.Equal(t, baseline, goroutines.Count())
	require.NoError(t, c.Close()) // nothing to stop
	require.NoError(t, c.Close())
	assert.Equal(t, baseline, goroutines.Count())
}

// After the connection was lost and the handshake of the new one is rejected,
// the stream ends with that error.
func TestStream_EndsWithTheErrorOfTheClient(t *testing.T) {
	baseline := goroutines.Count()
	c, srv := newFakeClient(t, 20*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	s := newJSONStream(t, ctx, c, Alarms("*"))
	waitConn(t, srv, "/alarms/*")

	srv.Realtime.RejectHandshakes(true)
	srv.Realtime.DropConnections()

	var errs []error
	for _, err := range s.Items() {
		errs = append(errs, err)
	}
	require.Len(t, errs, 1)
	assert.True(t, errors.Is(errs[0], ErrHandshakeFailed), "got %v", errs[0])
	assert.Equal(t, errs[0], s.Err())
	assert.True(t, errors.Is(c.Err(), ErrHandshakeFailed))

	require.NoError(t, s.Close())
	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// Dropping the connection reconnects once, and the subscription is restored.
func TestReconnect_RestoresTheSubscriptionOnce(t *testing.T) {
	baseline := goroutines.Count()
	c, srv := newFakeClient(t, 100*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	s := newJSONStream(t, ctx, c, Alarms("*"))
	waitConn(t, srv, "/alarms/*")
	require.Equal(t, 1, srv.Realtime.Handshakes())

	srv.Realtime.DropConnections()
	// every trigger of a reconnect while one runs is ignored
	life := c.currentLife()
	for i := 0; i < 5; i++ {
		go c.startReconnect(life, errors.New("test"))
	}

	// the dropped connection is gone and the new one has the subscription
	require.Eventually(t, func() bool {
		for _, conn := range srv.Realtime.Connections() {
			if slices.Contains(conn.Subscriptions(), "/alarms/*") &&
				conn.PushData("/alarms/1", "CREATE", map[string]any{"id": "1"}) == nil {
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, nextItem(t, s))

	// no second loop: one more handshake, not more
	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, 2, srv.Realtime.Handshakes())

	require.NoError(t, s.Close())
	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// Close returns at once while a reconnect waits for its next try.
func TestClose_DuringTheBackoff(t *testing.T) {
	baseline := goroutines.Count()
	c, srv := newFakeClient(t, time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	s := newJSONStream(t, ctx, c, Alarms("*"))
	waitConn(t, srv, "/alarms/*")

	srv.Realtime.DropConnections()
	require.Eventually(t, c.reconnecting.Load, 5*time.Second, 5*time.Millisecond)

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_ = c.Close()
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not return while a reconnect waited")
	}
	assert.False(t, c.reconnecting.Load())
	// the stream of a closed client ends
	for _, err := range s.Items() {
		assert.NoError(t, err)
	}
	_ = s.Close()
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// The client can be used again after Close.
func TestClose_ThenConnectAgain(t *testing.T) {
	baseline := goroutines.Count()
	c, srv := newFakeClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		require.NoError(t, c.ConnectContext(ctx))
		s := newJSONStream(t, ctx, c, Alarms("*"))
		conn := waitConn(t, srv, "/alarms/*")
		publish(t, conn, "/alarms/1")
		require.NoError(t, nextItem(t, s))
		require.NoError(t, c.Close())
		require.False(t, c.IsConnected())
		// The server notices the close later. The next round must not find the
		// old connection, which has the same subscription.
		require.Eventually(t, func() bool { return len(srv.Realtime.Connections()) == 0 }, 5*time.Second, 5*time.Millisecond)
	}
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// Many subscribe and close cycles, then Close of the client, leave no goroutine.
func TestSubscribeCloseCycles_LeaveNoGoroutine(t *testing.T) {
	baseline := goroutines.Count()
	c, _ := newFakeClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	connected := goroutines.Count()

	for i := 0; i < 50; i++ {
		patterns := []string{Alarms("*")}
		if i%2 == 0 {
			// a stream of two patterns has forwarders, which stop with the stream
			patterns = append(patterns, Events("*"))
		}
		s := newJSONStream(t, ctx, c, patterns...)
		require.NoError(t, s.Close())
	}
	// the context of every stream is still running
	goroutines.WaitForBaseline(t, connected, 3*time.Second)

	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// 200 runs of canceling the context of a multi-pattern stream (whose forwarders
// close the merged channel because of the cancellation) always yield
// context.Canceled once.
func TestStream_ContextCancelled_YieldsCanceledOnce(t *testing.T) {
	c, _ := newFakeClient(t, time.Second)
	defer c.Close()
	require.NoError(t, c.ConnectContext(context.Background()))

	for i := 0; i < 200; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		s := newJSONStream(t, ctx, c, Alarms("*"), Events("*"))
		got := make(chan []error, 1)
		go func() {
			var errs []error
			for _, err := range s.Items() {
				errs = append(errs, err)
			}
			got <- errs
		}()
		cancel()
		select {
		case errs := <-got:
			require.Len(t, errs, 1, "run %d", i)
			require.ErrorIs(t, errs[0], context.Canceled, "run %d", i)
		case <-time.After(5 * time.Second):
			t.Fatalf("run %d: Items did not end", i)
		}
		_ = s.Close()
	}
}

// Close from another goroutine ends a running Items without an error.
func TestStream_CloseFromAnotherGoroutine(t *testing.T) {
	c, _ := newFakeClient(t, time.Second)
	defer c.Close()
	require.NoError(t, c.ConnectContext(context.Background()))

	for i := 0; i < 200; i++ {
		s := newJSONStream(t, context.Background(), c, Alarms("*"))
		got := make(chan []error, 1)
		go func() {
			var errs []error
			for _, err := range s.Items() {
				errs = append(errs, err)
			}
			got <- errs
		}()
		var wg sync.WaitGroup
		for j := 0; j < 2; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				assert.NoError(t, s.Close())
			}()
		}
		wg.Wait()
		select {
		case errs := <-got:
			require.Empty(t, errs, "run %d", i)
		case <-time.After(5 * time.Second):
			t.Fatalf("run %d: Items did not end", i)
		}
		require.NoError(t, s.Err())
	}
}

// Two streams on one pattern: closing one keeps the other, and the server is
// told only when the last one is closed.
func TestStreams_SamePattern_AreIndependent(t *testing.T) {
	c, srv := newFakeClient(t, time.Second)
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	first := newJSONStream(t, ctx, c, Alarms("*"))
	second := newJSONStream(t, ctx, c, Alarms("*"))
	conn := waitConn(t, srv, "/alarms/*")

	require.NoError(t, first.Close())
	publish(t, conn, "/alarms/9")
	require.NoError(t, nextItem(t, second))
	assert.Empty(t, srv.Realtime.Unsubscribes())

	require.NoError(t, second.Close())
	require.Eventually(t, func() bool {
		return slices.Equal(srv.Realtime.Unsubscribes(), []string{"/alarms/*"})
	}, 3*time.Second, 10*time.Millisecond)
}

// Close of the client leaves the channel which a caller gave to Subscribe open
// (the caller closes it), and ends the streams of the SDK.
func TestClose_LeavesTheChannelOfTheCallerOpen(t *testing.T) {
	c, srv := newFakeClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	// The fake rejects a subscribe to an id that is not a stored object.
	srv.ManagedObjects.CreateWithID("1", []byte(`{"id":"1"}`))
	ch := make(chan *Message, 1)
	require.NoError(t, <-c.Subscribe(ctx, Operations("1"), ch))
	waitConn(t, srv, "/operations/1")
	require.NoError(t, c.Close())

	select {
	case _, ok := <-ch:
		t.Fatalf("the channel of the caller was closed or received a message (open=%v)", ok)
	case <-time.After(200 * time.Millisecond):
	}
	assert.NotPanics(t, func() { close(ch) }, "the caller closes its own channel")
}

// newJSONStream subscribes to the patterns and fails the test on an error.
func newJSONStream(t testing.TB, ctx context.Context, c *Client, patterns ...string) *stream.Stream[StreamData[jsondoc.JSONDoc]] {
	t.Helper()
	s, err := NewPatternStream(ctx, c, jsonStreamData, SubscribeStreamOptions{}, patterns...)
	require.NoError(t, err)
	return s
}
