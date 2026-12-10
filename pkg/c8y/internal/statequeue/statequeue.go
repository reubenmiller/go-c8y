// Package statequeue delivers the state changes of a websocket client to its
// callback: one at a time and in the order they were reported.
package statequeue

import (
	"sync"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

type event struct {
	fn    func(stream.State, error)
	state stream.State
	err   error
}

// Queue serializes the calls of a state callback. The zero value is ready to use.
type Queue struct {
	mu       sync.Mutex
	pending  []event
	emitting bool
}

// Emit queues the call fn(state, err) and delivers the queue unless another
// goroutine does so already, which then delivers this call too, after the ones
// before it. The callback never runs concurrently with itself.
//
// With async false the calling goroutine delivers the queue and Emit returns
// when it is empty. With async true a new goroutine delivers it and Emit returns
// at once: use it where the caller is a goroutine which the callback may wait for
// (for example by closing the client). A nil fn is ignored.
func (q *Queue) Emit(fn func(stream.State, error), state stream.State, err error, async bool) {
	if fn == nil {
		return
	}
	q.mu.Lock()
	q.pending = append(q.pending, event{fn, state, err})
	if q.emitting {
		q.mu.Unlock()
		return
	}
	q.emitting = true
	q.mu.Unlock()
	if async {
		go q.drain()
		return
	}
	q.drain()
}

// drain delivers the queued calls until the queue is empty.
func (q *Queue) drain() {
	q.mu.Lock()
	for len(q.pending) > 0 {
		ev := q.pending[0]
		q.pending = q.pending[1:]
		q.mu.Unlock()
		ev.fn(ev.state, ev.err)
		q.mu.Lock()
	}
	q.emitting = false
	q.mu.Unlock()
}
