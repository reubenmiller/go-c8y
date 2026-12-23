package stream

import (
	"context"
	"errors"
	"iter"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// The realtime actions of a message. They are untyped constants, so they work
// with Options.Actions and compare with the Action field of a realtime or a
// Notification 2.0 message:
//
//	stream.Options{Actions: []string{stream.ActionCreate}}
const (
	// ActionCreate is the action of a message for a new object.
	ActionCreate = "CREATE"
	// ActionUpdate is the action of a message for a changed object.
	ActionUpdate = "UPDATE"
	// ActionDelete is the action of a message for a removed object.
	ActionDelete = "DELETE"
)

// Options filter and limit a stream. They are given when subscribing (the
// SubscribeStreamOptions of the services are this type), and Items and
// Documents both apply them.
type Options struct {
	// Actions keeps only messages with one of these realtime actions
	// (case-insensitive: ActionCreate, ActionUpdate, ActionDelete). Empty keeps all.
	Actions []string
	// MaxMessages ends the stream, normally and without an error, after this
	// many messages were delivered (it also closes the stream). 0 is unlimited.
	MaxMessages int64
}

// Source waits for the next message of a subscription or for one of the three
// wake channels. It returns woke=true when a wake channel fired, and open=false
// when the subscription ended (the channel of the messages is closed). Make one
// with [Chan].
type Source func(a, b, c <-chan struct{}) (msg any, open bool, woke bool)

// Chan returns the [Source] of a channel of raw messages. transform converts a
// raw message to the value T of the stream.
func Chan[M, T any](ch <-chan M, transform func(M) T) Source {
	return func(a, b, c <-chan struct{}) (any, bool, bool) {
		select {
		case msg, open := <-ch:
			if !open {
				return nil, false, false
			}
			return transform(msg), true, false
		case <-a:
		case <-b:
		case <-c:
		}
		return nil, true, true
	}
}

// Config creates a Stream.
type Config[T any] struct {
	// Ctx is the caller's context. When it ends, Items yields its error once.
	Ctx context.Context
	// Source delivers the messages, see [Chan]. It reports a closed channel
	// when the subscription ends.
	Source Source
	// Ack, when set, delivers the result of the subscription once; Items waits
	// for it before the first message and yields its error.
	Ack <-chan error
	// Cleanup runs once, when Close is called. It must not wait for the consumer.
	Cleanup func()
	// Cause, when set, tells why the client ended the subscription (the channel
	// of the messages closed without a Close of the stream): a non-nil error is
	// yielded by Items and returned by Err.
	Cause func() error
	// Err, when set, is why the subscription failed before it started. Err
	// returns it at once, and Items and Documents yield it once and end.
	// Source and Ack are not used then. Close still runs Cleanup.
	Err error
	// Options filter and limit the stream.
	Options Options
}

// core is the part of a stream which does not depend on the type of its
// values. Go compiles every method of a generic type once per instantiation
// in every package that uses it (see pkg/c8y/internal/compilecost), so the
// logic lives here and the generic Stream keeps only what needs its type.
type core struct {
	source Source
	ack    <-chan error
	// parent is the caller's context; ctx is its child, which Close cancels. A
	// sender which stops because parent ended can close the messages before ctx
	// knows, so the caller's context is asked too.
	parent  context.Context
	ctx     context.Context
	cancel  context.CancelFunc
	cleanup func()
	cause   func() error

	actions     map[string]bool
	maxMessages int64
	delivered   atomic.Int64

	// closed is closed by Close, before the cleanup runs, so that a consumer
	// which wakes up sees a Close and not a canceled context.
	closed    chan struct{}
	closeOnce sync.Once

	// failed is Config.Err, until it was yielded.
	failed error

	mu      sync.Mutex
	err     error
	ackDone bool
	ended   bool
}

// Stream delivers the messages of a subscription as typed values.
//
// Close ends the stream without an error, a canceled context ends it with the
// error of the context, and a client which stopped for good ends it with the
// error of the client. Items yields that error once, then ends, and Err returns
// it. Close is idempotent and safe to call from any goroutine. Items and
// Documents are for one consumer at a time.
type Stream[T any] struct {
	c *core
}

// New creates a stream.
func New[T any](cfg Config[T]) *Stream[T] {
	parent := cfg.Ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	c := &core{
		source:      cfg.Source,
		ack:         cfg.Ack,
		parent:      parent,
		ctx:         ctx,
		cancel:      cancel,
		cleanup:     cfg.Cleanup,
		cause:       cfg.Cause,
		failed:      cfg.Err,
		err:         cfg.Err,
		maxMessages: cfg.Options.MaxMessages,
		closed:      make(chan struct{}),
	}
	for _, a := range cfg.Options.Actions {
		if a = strings.TrimSpace(a); a != "" {
			if c.actions == nil {
				c.actions = map[string]bool{}
			}
			c.actions[strings.ToUpper(a)] = true
		}
	}
	return &Stream[T]{c: c}
}

// ctxErr is the error of the caller's context, or of the context of the stream
// (canceled by Close).
func (s *core) ctxErr() error {
	if err := s.parent.Err(); err != nil {
		return err
	}
	return s.ctx.Err()
}

func (s *core) isClosed() bool {
	select {
	case <-s.closed:
		return true
	default:
		return false
	}
}

// finish records the end of the stream. A nil err is a normal end.
func (s *core) finish(err error) {
	s.mu.Lock()
	s.ended = true
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
}

func (s *core) isEnded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

// consumeAck waits, once, for the result of the subscription.
func (s *core) consumeAck() error {
	s.mu.Lock()
	wait := s.ack != nil && !s.ackDone
	s.ackDone = true
	s.mu.Unlock()
	if !wait {
		return nil
	}
	select {
	case err, ok := <-s.ack:
		if ok && err != nil {
			return err
		}
	case <-s.closed:
	case <-s.ctx.Done():
	case <-s.parent.Done():
	}
	return nil
}

// step returns the next step of the stream: a raw message, or an error which
// ends the stream (ok is true for both), or ok=false at a normal end.
func (s *core) step() (raw any, err error, ok bool) {
	if s.isEnded() || s.isClosed() {
		return nil, nil, false
	}
	if s.failed != nil {
		s.finish(s.failed)
		return nil, s.failed, true
	}
	if err := s.consumeAck(); err != nil {
		s.finish(err)
		return nil, err, true
	}
	for {
		// Order matters: a Close wins over a canceled context (Close cancels it
		// too), and the context wins over a channel which the cancellation
		// closed.
		if s.isClosed() {
			return nil, nil, false
		}
		if err := s.ctxErr(); err != nil {
			// A Close which landed after the check above canceled the context:
			// Close closes s.closed first, so it is visible here.
			if s.isClosed() {
				return nil, nil, false
			}
			s.finish(err)
			return nil, err, true
		}
		msg, open, woke := s.source(s.closed, s.ctx.Done(), s.parent.Done())
		if woke {
			continue
		}
		if open {
			return msg, nil, true
		}
		if s.isClosed() {
			return nil, nil, false
		}
		if err := s.ctxErr(); err != nil {
			// A Close which landed after the check above canceled the context:
			// Close closes s.closed first, so it is visible here.
			if s.isClosed() {
				return nil, nil, false
			}
			s.finish(err)
			return nil, err, true
		}
		if s.cause != nil {
			if err := s.cause(); err != nil {
				s.finish(err)
				return nil, err, true
			}
		}
		s.finish(nil)
		return nil, nil, false
	}
}

// next returns the next message which passes the options, or an error which
// ends the stream (ok is true for both), or ok=false at the end.
func (s *core) next() (raw any, err error, ok bool) {
	for {
		raw, err, ok = s.step()
		if !ok || err != nil {
			return raw, err, ok
		}
		if len(s.actions) > 0 {
			if a, isAction := raw.(actioner); isAction && !s.actions[strings.ToUpper(a.RealtimeAction())] {
				continue
			}
		}
		return raw, nil, true
	}
}

// afterDelivery counts a message handed to the consumer and, at MaxMessages, closes
// the stream. It reports whether the stream is over.
func (s *core) afterDelivery() bool {
	if s.maxMessages > 0 && s.delivered.Add(1) >= s.maxMessages {
		_ = s.close()
		return true
	}
	return false
}

type actioner interface{ RealtimeAction() string }

// Items returns an iterator over the messages which pass the Actions of the
// options, up to MaxMessages. The first error ends the iteration: it is the
// error of the subscription, of the caller's context or of the client. A stream
// closed with Close, or one which reached MaxMessages, ends without an error.
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (s *Stream[T]) Items() iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for {
			raw, err, ok := s.c.next()
			if !ok {
				return
			}
			var item T
			if err == nil {
				item = raw.(T)
			}
			if !yield(item, err) || err != nil {
				return
			}
			if s.c.afterDelivery() {
				return
			}
		}
	}
}

// Err returns the error which ended the stream, or nil.
func (s *Stream[T]) Err() error { return s.c.errValue() }

func (s *core) errValue() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Close ends the stream and releases its subscription. It never waits for the
// consumer, is idempotent and safe to call from any goroutine; Items ends
// without an error.
func (s *Stream[T]) Close() error { return s.c.close() }

func (s *core) close() error {
	s.closeOnce.Do(func() {
		close(s.closed)
		s.cancel()
		if s.cleanup != nil {
			s.cleanup()
		}
	})
	return nil
}

// Documents reads the stream as JSON documents (see op.DocumentSource), with
// the same options as Items, until the subscription ends or MaxMessages
// documents were read, then closes the stream. A canceled context ends it
// normally, without an error.
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (s *Stream[T]) Documents() iter.Seq2[jsondoc.JSONDoc, error] {
	return s.c.documents()
}

// documents is not inlined: its closure (and the closures of its defers) would
// be compiled again into every instantiation of Stream.Documents.
//
//go:noinline
func (s *core) documents() iter.Seq2[jsondoc.JSONDoc, error] {
	return func(yield func(jsondoc.JSONDoc, error) bool) {
		defer s.close()
		for {
			raw, err, ok := s.next()
			if !ok {
				return
			}
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return
				}
				yield(jsondoc.Empty(), err)
				return
			}
			u, ok := raw.(jsondoc.Unwrapper)
			if !ok {
				continue
			}
			if !yield(u.GetJSONDoc(), nil) || s.afterDelivery() {
				return
			}
		}
	}
}
