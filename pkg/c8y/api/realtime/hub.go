package realtime

import (
	"strings"
	"sync"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/matcher"
)

// subscription is one Subscribe call: its channel pattern, the channel it
// delivers to and its own identity. Two subscriptions on one pattern are two
// subscriptions.
type subscription struct {
	id         uint64
	glob       *matcher.Glob
	out        chan<- *Message
	isWildcard bool
	// internal is set for the channels which the SDK made for its own streams:
	// the hub closes them when the client is closed. The channel a caller gives
	// to Subscribe is closed only when the client fails.
	internal bool

	// done is closed when the subscription is released (its stream is closed or
	// it was removed). The hub never waits for a released subscription.
	done     chan struct{}
	doneOnce sync.Once

	// rejection is the error of a subscribe which the platform rejected after a
	// reconnect. It is set before the channel of the subscription is closed.
	rejectionMu sync.Mutex
	rejection   error
}

// rejectedBy returns the error with which the platform rejected this
// subscription after a reconnect, or nil.
func (s *subscription) rejectedBy() error {
	s.rejectionMu.Lock()
	defer s.rejectionMu.Unlock()
	return s.rejection
}

// release tells the hub that nobody reads this subscription any more.
func (s *subscription) release() {
	s.doneOnce.Do(func() { close(s.done) })
}

func (s *subscription) matches(channel string) bool {
	return (s.isWildcard && s.glob.MatchString(channel)) || s.glob.String() == channel
}

// hub keeps the active subscriptions and delivers each message to the
// subscriptions which match it, in order.
//
// The default delivery policy is to wait for the consumer: no message is
// dropped, so a consumer which stops reading slows the connection. Releasing the
// subscription (closing the stream) or stopping the hub ends the wait at once.
// The set of subscriptions is guarded by a mutex, not by the goroutine of run,
// so adding and removing a subscription never waits for a delivery.
type hub struct {
	mu       sync.Mutex
	nextID   uint64
	subs     map[uint64]*subscription
	patterns map[string]int // subscriptions per pattern

	// broadcast carries the messages the connection received.
	broadcast chan *Message

	// closeAll asks run to close the channel of every subscription and remove
	// them. Used when the client fails permanently so that readers are released.
	closeAll chan struct{}

	// rejections asks run to end the subscriptions of a pattern which the
	// platform rejected when the client subscribed again after a reconnect.
	rejections chan patternRejection
}

// patternRejection is a request to end the subscriptions of one pattern.
type patternRejection struct {
	pattern string
	err     error
	done    chan struct{}
}

func newHub() *hub {
	return &hub{
		subs:      make(map[uint64]*subscription),
		patterns:  make(map[string]int),
		broadcast: make(chan *Message),
		closeAll:  make(chan struct{}),

		rejections: make(chan patternRejection),
	}
}

// add registers a subscription.
func (h *hub) add(glob *matcher.Glob, out chan<- *Message, internal bool) *subscription {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID++
	sub := &subscription{
		id:         h.nextID,
		glob:       glob,
		out:        out,
		isWildcard: strings.HasSuffix(glob.String(), "*"),
		internal:   internal,
		done:       make(chan struct{}),
	}
	h.subs[sub.id] = sub
	h.patterns[glob.String()]++
	return sub
}

// remove releases and removes one subscription. It reports whether it was the
// last one on its pattern, so the caller can tell the server.
func (h *hub) remove(sub *subscription) (last bool) {
	sub.release()
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[sub.id]; !ok {
		return false
	}
	delete(h.subs, sub.id)
	pattern := sub.glob.String()
	if h.patterns[pattern]--; h.patterns[pattern] <= 0 {
		delete(h.patterns, pattern)
		return true
	}
	return false
}

// removePattern releases and removes every subscription on the pattern.
func (h *hub) removePattern(pattern string) {
	h.mu.Lock()
	var removed []*subscription
	for _, sub := range h.subs {
		if sub.glob.String() == pattern {
			removed = append(removed, sub)
		}
	}
	h.mu.Unlock()
	for _, sub := range removed {
		h.remove(sub)
	}
}

// reject ends every subscription on the pattern with err: it records err on
// each of them, removes them and closes their channels, so that their streams
// end with err. It returns when run has done that, or when done is closed.
func (h *hub) reject(pattern string, err error, done <-chan struct{}) {
	r := patternRejection{pattern: pattern, err: err, done: make(chan struct{})}
	select {
	case h.rejections <- r:
		select {
		case <-r.done:
		case <-done:
		}
	case <-done:
	}
}

// rejectPattern runs in the goroutine of run, the only one which sends to the
// channels of the subscriptions.
func (h *hub) rejectPattern(r patternRejection) {
	defer close(r.done)
	h.mu.Lock()
	var rejected []*subscription
	for _, sub := range h.subs {
		if sub.glob.String() == r.pattern {
			sub.rejectionMu.Lock()
			sub.rejection = r.err
			sub.rejectionMu.Unlock()
			rejected = append(rejected, sub)
		}
	}
	h.mu.Unlock()

	closed := make(map[chan<- *Message]struct{}, len(rejected))
	for _, sub := range rejected {
		h.remove(sub)
		if !sub.internal {
			// a channel of the caller may be shared with other subscriptions
			continue
		}
		if _, ok := closed[sub.out]; !ok {
			closeSubscriber(sub.out)
			closed[sub.out] = struct{}{}
		}
	}
}

// activeChannels returns the patterns which are currently subscribed to.
func (h *hub) activeChannels() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	channels := make([]string, 0, len(h.patterns))
	for pattern := range h.patterns {
		channels = append(channels, pattern)
	}
	return channels
}

// match returns the subscriptions a message on channel is for.
func (h *hub) match(channel string) []*subscription {
	h.mu.Lock()
	defer h.mu.Unlock()
	var matched []*subscription
	for _, sub := range h.subs {
		if sub.matches(channel) {
			matched = append(matched, sub)
		}
	}
	return matched
}

// run delivers messages until done is closed, then closes the channels of the
// streams of the SDK so that their readers end.
func (h *hub) run(done <-chan struct{}) {
	defer h.releaseAll(false)
	for {
		select {
		case <-done:
			return
		case <-h.closeAll:
			h.releaseAll(true)
		case r := <-h.rejections:
			h.rejectPattern(r)
		case message := <-h.broadcast:
			for _, sub := range h.match(message.Channel) {
				select {
				case sub.out <- message:
				case <-sub.done:
				case <-done:
					return
				}
			}
		}
	}
}

// releaseAll removes every subscription and closes their channels: all of
// them when the client failed (all), otherwise only the internal ones. It runs
// in the goroutine of run, the only one which sends to the channels.
func (h *hub) releaseAll(all bool) {
	h.mu.Lock()
	subs := h.subs
	h.subs = make(map[uint64]*subscription)
	h.patterns = make(map[string]int)
	h.mu.Unlock()

	// A channel can be registered more than once: close it once.
	closed := make(map[chan<- *Message]struct{}, len(subs))
	for _, sub := range subs {
		sub.release()
		if !all && !sub.internal {
			continue
		}
		if _, ok := closed[sub.out]; !ok {
			closeSubscriber(sub.out)
			closed[sub.out] = struct{}{}
		}
	}
}

// closeSubscriber closes a subscriber's channel. It tolerates a channel which
// was closed already (a subscriber's channel can be closed by the caller or
// by an earlier shutdown).
func closeSubscriber(ch chan<- *Message) {
	defer func() { _ = recover() }()
	close(ch)
}
