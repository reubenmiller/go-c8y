package realtime

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/goroutines"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const subscribeDelay = 150 * time.Millisecond

// The call returns after the answer: a message published right after the
// return is delivered.
func TestPatternStream_ReturnsWhenActive(t *testing.T) {
	baseline := goroutines.Count()
	c, srv, _, _ := newStateClient(t, time.Second)
	srv.Realtime.SetSubscribeDelay(subscribeDelay)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	start := time.Now()
	s := newJSONStream(t, ctx, c, Alarms("*"), Events("*"))
	assert.GreaterOrEqual(t, time.Since(start), subscribeDelay)

	// both channels are active at the return
	conns := srv.Realtime.Connections()
	require.Len(t, conns, 1)
	assert.ElementsMatch(t, []string{"/alarms/*", "/events/*"}, conns[0].Subscriptions())

	require.NoError(t, conns[0].PushData("/alarms/1", "CREATE", map[string]any{"id": "1"}))
	require.NoError(t, conns[0].PushData("/events/1", "CREATE", map[string]any{"id": "1"}))
	for range 2 {
		require.NoError(t, nextItem(t, s))
	}
	require.NoError(t, s.Close())
	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// Without a delay the call returns at once: there is no poll.
func TestPatternStream_NoDelayNoPoll(t *testing.T) {
	c, _, _, _ := newStateClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	start := time.Now()
	s := newJSONStream(t, ctx, c, Alarms("*"))
	assert.Less(t, time.Since(start), 100*time.Millisecond)
	require.NoError(t, s.Close())
}

// The context ends while the platform holds the answer.
func TestPatternStream_ContextEndsWhileWaiting(t *testing.T) {
	baseline := goroutines.Count()
	c, srv, _, _ := newStateClient(t, time.Second)
	srv.Realtime.SetSubscribeDelay(time.Hour)
	ctx := context.Background()
	require.NoError(t, c.ConnectContext(ctx))

	wait, cancel := context.WithCancel(ctx)
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	s, err := NewPatternStream(wait, c, jsonStreamData, SubscribeStreamOptions{}, Alarms("*"))
	assert.Nil(t, s)
	assert.ErrorIs(t, err, context.Canceled)
	assert.False(t, SubscribeRetryable(err))
	assert.Empty(t, c.hub.activeChannels(), "the subscription is released")

	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 10*time.Second)
}

// The platform gives no answer: the error names the channel and a resend is safe.
func TestPatternStream_NoAnswerIsRetryable(t *testing.T) {
	baseline := goroutines.Count()
	c, srv, _, _ := newStateClient(t, time.Second)
	c.replyTimeout = 300 * time.Millisecond
	srv.Realtime.SetSubscribeDelay(time.Hour)
	ctx := context.Background()
	require.NoError(t, c.ConnectContext(ctx))

	s, err := NewPatternStream(ctx, c, jsonStreamData, SubscribeStreamOptions{}, Alarms("*"), Events("*"))
	assert.Nil(t, s)
	require.Error(t, err)
	assert.True(t, SubscribeRetryable(err))
	assert.Contains(t, err.Error(), "/alarms/*")
	assert.Contains(t, err.Error(), "no answer")
	assert.NotErrorIs(t, err, ErrSubscriptionRejected)
	assert.Empty(t, c.hub.activeChannels())

	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 10*time.Second)
}

// One rejected pattern fails the call and the other pattern is released.
func TestPatternStream_OneRejectedPatternFailsTheCall(t *testing.T) {
	baseline := goroutines.Count()
	c, _, _, _ := newStateClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))

	s, err := NewPatternStream(ctx, c, jsonStreamData, SubscribeStreamOptions{}, Alarms("*"), Operations("999999999999"))
	assert.Nil(t, s)
	require.ErrorIs(t, err, ErrSubscriptionRejected)
	assert.False(t, SubscribeRetryable(err))
	assert.Empty(t, c.hub.activeChannels())

	require.NoError(t, c.Close())
	goroutines.WaitForBaseline(t, baseline, 3*time.Second)
}

// A channel which is rejected after a reconnect ends the stream with the error.
func TestPatternStream_RejectedAfterReconnect(t *testing.T) {
	for name, patterns := range map[string]func(id string) []string{
		"one pattern":  func(id string) []string { return []string{Operations(id)} },
		"two patterns": func(id string) []string { return []string{Alarms("*"), Operations(id)} },
	} {
		t.Run(name, func(t *testing.T) {
			baseline := goroutines.Count()
			c, srv, states, _ := newStateClient(t, 20*time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			require.NoError(t, c.ConnectContext(ctx))

			srv.ManagedObjects.CreateWithID("4711", json.RawMessage(`{"id":"4711","name":"x"}`))
			s := newJSONStream(t, ctx, c, patterns("4711")...)
			states.waitFor(t, StateConnected)

			srv.ManagedObjects.Delete("4711")
			srv.Realtime.DropConnections()

			err := nextItem(t, s)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrSubscriptionRejected)
			var subErr *SubscribeError
			require.ErrorAs(t, err, &subErr)
			assert.Equal(t, "/operations/4711", subErr.Channel)
			assert.ErrorIs(t, s.Err(), ErrSubscriptionRejected)

			// the stream ended: no second item
			n := 0
			for range s.Items() {
				n++
			}
			assert.Zero(t, n)

			// the second connected state follows the resubscribe
			states.waitFor(t, StateConnected, StateReconnecting, StateConnected)
			require.NoError(t, s.Close())
			require.NoError(t, c.Close())
			goroutines.WaitForBaseline(t, baseline, 3*time.Second)
		})
	}
}

// The platform answers none of the subscribes after a reconnect: the reconnect
// waits one reply timeout in all, not one per channel.
func TestReconnect_UnansweredResubscribesWaitOneTimeout(t *testing.T) {
	const replyTimeout = 500 * time.Millisecond
	c, srv, states, _ := newStateClient(t, 20*time.Millisecond)
	c.replyTimeout = replyTimeout
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	s := newJSONStream(t, ctx, c, Alarms("*"), Events("*"), Measurements("*"), Operations("*"))
	states.waitFor(t, StateConnected)

	srv.Realtime.SetSubscribeDelay(time.Hour)
	start := time.Now()
	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting, StateConnected)
	elapsed := time.Since(start)
	assert.GreaterOrEqual(t, elapsed, replyTimeout)
	assert.Less(t, elapsed, 3*replyTimeout, "four unanswered channels must not wait four timeouts")

	require.NoError(t, s.Close())
	require.NoError(t, c.Close())
}
