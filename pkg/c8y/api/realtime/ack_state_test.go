package realtime

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/goroutines"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordLog collects the log records of a client.
type recordLog struct {
	mu      sync.Mutex
	records []slog.Record
}

func (l *recordLog) Enabled(context.Context, slog.Level) bool { return true }
func (l *recordLog) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	l.records = append(l.records, r)
	l.mu.Unlock()
	return nil
}
func (l *recordLog) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *recordLog) WithGroup(string) slog.Handler      { return l }

func (l *recordLog) count(level slog.Level) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, r := range l.records {
		if r.Level == level {
			n++
		}
	}
	return n
}

// stateChange is one call of the state callback.
type stateChange struct {
	state State
	err   error
	// subscribed is set when the fake server had an active subscription of
	// /alarms/* on one of its connections at the time of the call.
	subscribed bool
}

// stateLog collects the calls of a state callback.
type stateLog struct {
	mu      sync.Mutex
	changes []stateChange
	srv     *fakeserver.FakeServer
}

func (l *stateLog) record(state State, err error) {
	subscribed := false
	if l.srv != nil {
		for _, c := range l.srv.Realtime.Connections() {
			if slices.Contains(c.Subscriptions(), "/alarms/*") {
				subscribed = true
			}
		}
	}
	l.mu.Lock()
	l.changes = append(l.changes, stateChange{state, err, subscribed})
	l.mu.Unlock()
}

func (l *stateLog) states() []State {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]State, len(l.changes))
	for i, c := range l.changes {
		out[i] = c.state
	}
	return out
}

func (l *stateLog) get(i int) stateChange {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.changes[i]
}

func (l *stateLog) waitFor(t *testing.T, want ...State) {
	t.Helper()
	if !assert.Eventually(t, func() bool { return slices.Equal(l.states(), want) }, 10*time.Second, 10*time.Millisecond) {
		t.Fatalf("states %v, want %v", l.states(), want)
	}
}

// newStateClient is a client of a fake server which reports its states to the
// returned log.
func newStateClient(t *testing.T, retry time.Duration) (*Client, *fakeserver.FakeServer, *stateLog, *recordLog) {
	t.Helper()
	srv := fakeserver.New(t)
	baseline := goroutines.Count()
	states := &stateLog{srv: srv}
	logs := &recordLog{}
	c, err := NewClient(nil, ClientOptions{
		Host: srv.URL(), Tenant: "t12345", Username: "admin", Password: "pw",
		Logger:        slog.New(logs),
		OnStateChange: states.record,
	})
	require.NoError(t, err)
	c.retryInterval = retry
	// The goroutine which delivers the last state may still run after Close:
	// wait for it, so the next test starts from a clean baseline.
	t.Cleanup(func() { goroutines.WaitForBaseline(t, baseline, 5*time.Second) })
	t.Cleanup(func() { _ = c.Close() })
	return c, srv, states, logs
}

func TestSubscribeError_Text(t *testing.T) {
	err := error(&SubscribeError{Channel: "/operations/1"})
	assert.Equal(t, "realtime: subscription to /operations/1 rejected", err.Error())
	assert.ErrorIs(t, err, ErrSubscriptionRejected)

	err = &SubscribeError{Channel: "/operations/1", Message: "403::Unauthorized"}
	assert.Equal(t, "realtime: subscription to /operations/1 rejected: 403::Unauthorized", err.Error())
	assert.ErrorIs(t, err, ErrSubscriptionRejected)
	assert.NotErrorIs(t, errors.New("other"), ErrSubscriptionRejected)
}

// A rejected subscription is delivered by the low-level Subscribe and is not
// logged as a warning.
func TestClient_Subscribe_RejectedChannelIsAnError(t *testing.T) {
	baseline := goroutines.Count()
	c, _, _, logs := newStateClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	out := make(chan *Message, 1)
	select {
	case err := <-c.Subscribe(ctx, "/operations/not-an-id", out):
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrSubscriptionRejected)
		var subErr *SubscribeError
		require.ErrorAs(t, err, &subErr)
		assert.Equal(t, "/operations/not-an-id", subErr.Channel)
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
	}
	assert.Empty(t, c.hub.activeChannels(), "a rejected channel is not subscribed again after a reconnect")
	assert.Zero(t, logs.count(slog.LevelWarn))

	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// A stream on a rejected channel fails with the error of the platform.
func TestPatternStream_RejectedChannelFailsTheCall(t *testing.T) {
	c, _, _, logs := newStateClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	s, err := NewPatternStream(ctx, c, jsonStreamData, SubscribeStreamOptions{}, Operations("999999999999"))
	require.Error(t, err)
	assert.Nil(t, s)
	assert.False(t, SubscribeRetryable(err))
	var subErr *SubscribeError
	require.ErrorAs(t, err, &subErr)
	assert.Equal(t, "/operations/999999999999", subErr.Channel)
	assert.ErrorIs(t, err, ErrSubscriptionRejected)
	assert.Zero(t, logs.count(slog.LevelWarn))
}

// The answer completes the wait as soon as it is read. The poll of 200 ms is gone.
func TestClient_Subscribe_AcknowledgementWithoutPoll(t *testing.T) {
	c, _, _, _ := newStateClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	for range 5 {
		start := time.Now()
		out := make(chan *Message, 1)
		require.NoError(t, <-c.Subscribe(ctx, Alarms("*"), out))
		assert.Less(t, time.Since(start), 100*time.Millisecond)
	}
}

// With an answer which the platform delays, the wait ends with the answer.
func TestClient_Subscribe_WaitsForTheDelayedAnswer(t *testing.T) {
	c, srv, _, _ := newStateClient(t, time.Second)
	srv.Realtime.SetSubscribeDelay(150 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	start := time.Now()
	out := make(chan *Message, 1)
	require.NoError(t, <-c.Subscribe(ctx, Alarms("*"), out))
	took := time.Since(start)
	assert.GreaterOrEqual(t, took, 140*time.Millisecond)
	assert.Less(t, took, 190*time.Millisecond, "no poll interval is added to the answer")
}

func TestState_ConnectedAndClosed(t *testing.T) {
	baseline := goroutines.Count()
	c, _, states, _ := newStateClient(t, time.Second)
	require.NoError(t, c.ConnectContext(context.Background()))
	states.waitFor(t, StateConnected)

	require.NoError(t, c.Close())
	states.waitFor(t, StateConnected, StateClosed)
	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
	assert.Equal(t, []State{StateConnected, StateClosed}, states.states(), "Close reports once")
}

// A drop reports connected, reconnecting and connected again; the second
// connected comes after the platform answered the new subscribe.
func TestState_DropAndReconnect(t *testing.T) {
	c, srv, states, _ := newStateClient(t, 50*time.Millisecond)
	srv.Realtime.SetSubscribeDelay(150 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	s := newJSONStream(t, ctx, c, Alarms("*"))
	defer s.Close()
	waitConn(t, srv, "/alarms/*")
	states.waitFor(t, StateConnected)

	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting, StateConnected)
	assert.Error(t, states.get(1).err, "the cause of the drop")
	assert.True(t, states.get(2).subscribed, "the second connected came after the answer to the subscribe")
}

// A drop requested by another process through the /_fake/ control endpoint of
// the fake server reports reconnecting and connected, and an operation sent
// after the reconnect reaches the stream.
func TestState_DropFromTheControlEndpoint(t *testing.T) {
	c, srv, states, _ := newStateClient(t, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	s := newJSONStream(t, ctx, c, Operations("*"))
	defer s.Close()
	first := waitConn(t, srv, "/operations/*")
	states.waitFor(t, StateConnected)

	resp, err := http.Post(srv.URL()+"/_fake/realtime/drop", "", nil)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	states.waitFor(t, StateConnected, StateReconnecting, StateConnected)

	require.Eventually(t, func() bool {
		for _, conn := range srv.Realtime.Connections() {
			if conn != first && slices.Contains(conn.Subscriptions(), "/operations/*") {
				return conn.PushData("/operations/1", "CREATE", map[string]any{"id": "1"}) == nil
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, nextItem(t, s))
}

// A rejected handshake after a drop reports reconnecting and rejected.
func TestState_HandshakeRejectedAfterReconnect(t *testing.T) {
	c, srv, states, _ := newStateClient(t, 20*time.Millisecond)
	require.NoError(t, c.ConnectContext(context.Background()))
	states.waitFor(t, StateConnected)

	// a callback may call the client
	var closeOnce sync.Once
	closed := make(chan struct{})
	c.SetOnStateChange(func(state State, err error) {
		states.record(state, err)
		if state == StateRejected {
			closeOnce.Do(func() {
				_ = c.Close()
				close(closed)
			})
		}
	})

	srv.Realtime.RejectHandshakes(true)
	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting, StateRejected) // no closed after a rejection
	assert.ErrorIs(t, states.get(2).err, ErrHandshakeFailed)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the callback did not return")
	}
}

// Close while the client waits for its next try reports closed, without a race.
func TestState_CloseDuringReconnect(t *testing.T) {
	baseline := goroutines.Count()
	c, srv, states, _ := newStateClient(t, time.Hour)
	require.NoError(t, c.ConnectContext(context.Background()))
	states.waitFor(t, StateConnected)

	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting)
	require.NoError(t, c.Close())
	states.waitFor(t, StateConnected, StateReconnecting, StateClosed)
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// The platform refuses the upgrade of the reconnect: the error names the status
// and the message, the client stops and reports rejected.
func TestReconnect_RejectedUpgradeNamesThePlatformReason(t *testing.T) {
	baseline := goroutines.Count()
	c, srv, states, _ := newStateClient(t, 20*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	s := newJSONStream(t, ctx, c, Alarms("*"))
	waitConn(t, srv, "/alarms/*")

	srv.Realtime.FailUpgrades(403, -1)
	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting, StateRejected)

	err := states.get(2).err
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrHandshakeFailed)
	assert.Contains(t, err.Error(), "403")
	assert.Contains(t, err.Error(), "injected upgrade failure")
	assert.Contains(t, err.Error(), "bad handshake", "the dial error stays")
	var connErr *ConnectError
	require.ErrorAs(t, err, &connErr)
	assert.Equal(t, 403, connErr.StatusCode)
	assert.Equal(t, "injected upgrade failure", connErr.Message)
	assert.Equal(t, err, c.Err())

	// the stream ends with the same error
	var errs []error
	for _, e := range s.Items() {
		errs = append(errs, e)
	}
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], ErrHandshakeFailed)
	require.NoError(t, s.Close())
	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// A platform which restarts (503) is retried.
func TestReconnect_ServiceUnavailableKeepsRetrying(t *testing.T) {
	c, srv, states, _ := newStateClient(t, 20*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	states.waitFor(t, StateConnected)

	srv.Realtime.FailUpgrades(503, 2)
	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting, StateConnected)
	assert.NoError(t, c.Err())
}

// One handler serves the realtime client and a Notification 2.0 client: the
// state type is one type.
func TestState_OneTypeForBothClients(t *testing.T) {
	handler := func(stream.State, error) {}
	_, err := NewClient(nil, ClientOptions{Host: "http://localhost:1", OnStateChange: handler})
	require.NoError(t, err)
	_ = notification2.ConnectionOptions{OnStateChange: handler}

	assert.True(t, StateConnected == notification2.StateConnected)
	assert.True(t, StateRejected == notification2.StateRejected)
	assert.Equal(t, stream.StateReconnecting, StateReconnecting)
	assert.Equal(t, "closed", StateClosed.String())
}

// Close while a reconnect completes: no state follows StateClosed, and Close
// reports it once.
func TestState_NothingAfterClosed(t *testing.T) {
	for i := range 20 {
		c, srv, states, _ := newStateClient(t, time.Millisecond)
		require.NoError(t, c.ConnectContext(context.Background()))
		states.waitFor(t, StateConnected)

		srv.Realtime.DropConnections()
		time.Sleep(time.Duration(i%5) * time.Millisecond)
		require.NoError(t, c.Close())

		// the last state is delivered in a goroutine of its own
		assert.Eventually(t, func() bool {
			got := states.states()
			return len(got) > 0 && got[len(got)-1] == StateClosed
		}, 5*time.Second, 5*time.Millisecond, "iteration %d: states %v", i, states.states())
		time.Sleep(20 * time.Millisecond)
		got := states.states()
		assert.Equal(t, StateClosed, got[len(got)-1], "iteration %d: states %v", i, got)
		closed := 0
		for _, s := range got {
			if s == StateClosed {
				closed++
			}
		}
		assert.Equal(t, 1, closed, "iteration %d: states %v", i, got)
	}
}
