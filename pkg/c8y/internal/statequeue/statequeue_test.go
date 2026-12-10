package statequeue

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
)

func TestQueue_SyncDeliversInOrder(t *testing.T) {
	var q Queue
	var got []stream.State
	fn := func(s stream.State, _ error) { got = append(got, s) }
	q.Emit(fn, stream.StateConnected, nil, false)
	q.Emit(fn, stream.StateReconnecting, errors.New("lost"), false)
	q.Emit(nil, stream.StateClosed, nil, false) // ignored
	assert.Equal(t, []stream.State{stream.StateConnected, stream.StateReconnecting}, got)
}

// A callback which reports a state itself does not run concurrently with itself,
// and the nested call is delivered after the callback returned.
func TestQueue_NestedEmitRunsAfterTheCallback(t *testing.T) {
	var q Queue
	var got []string
	var fn func(stream.State, error)
	fn = func(s stream.State, _ error) {
		got = append(got, "start "+s.String())
		if s == stream.StateConnected {
			q.Emit(fn, stream.StateClosed, nil, false)
		}
		got = append(got, "end "+s.String())
	}
	q.Emit(fn, stream.StateConnected, nil, false)
	assert.Equal(t, []string{"start connected", "end connected", "start closed", "end closed"}, got)
}

func TestQueue_AsyncDoesNotBlockTheCaller(t *testing.T) {
	var q Queue
	release := make(chan struct{})
	var mu sync.Mutex
	var got []stream.State
	done := make(chan struct{})
	fn := func(s stream.State, _ error) {
		<-release
		mu.Lock()
		got = append(got, s)
		n := len(got)
		mu.Unlock()
		if n == 2 {
			close(done)
		}
	}
	q.Emit(fn, stream.StateConnected, nil, true) // returns while the callback waits
	q.Emit(fn, stream.StateRejected, nil, true)
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the calls were not delivered")
	}
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []stream.State{stream.StateConnected, stream.StateRejected}, got)
}
