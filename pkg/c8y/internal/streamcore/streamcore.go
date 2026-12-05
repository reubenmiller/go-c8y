// Package streamcore is the lifecycle of the realtime and Notification 2.0
// streams: one way to read (Items), one way to end (Close, the caller's context
// or the failure of the client) and one place that says why a stream ended.
package streamcore

import (
	"context"
	"errors"
	"iter"
	"strings"
	"sync"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Options limit what Documents reads.
type Options struct {
	// Actions keeps only messages with one of these realtime actions
	// (case-insensitive, e.g. "CREATE", "UPDATE", "DELETE"). Empty keeps all.
	Actions []string
	// MaxMessages stops the stream after this many messages. 0 is unlimited.
	MaxMessages int64
	// Timeout stops the stream after this duration. 0 is unlimited.
	Timeout time.Duration
}

// Config creates a Stream.
type Config[M, T any] struct {
	// Ctx is the caller's context. When it ends, Items yields its error once.
	Ctx context.Context
	// Messages delivers the raw messages. The sender closes it when the
	// subscription ends.
	Messages <-chan M
	// Ack, when set, delivers the result of the subscription once; Items waits
	// for it before the first message and yields its error.
	Ack <-chan error
	// Transform converts a raw message.
	Transform func(M) T
	// Cleanup runs once, when Close is called. It must not wait for the consumer.
	Cleanup func()
	// Cause, when set, tells why the client ended the subscription (the channel
	// of Messages closed without a Close of the stream): a non-nil error is
	// yielded by Items and returned by Err.
	Cause func() error
}

// Stream delivers the messages of a subscription as typed values.
//
// Close ends the stream without an error, a cancelled context ends it with the
// error of the context, and a client which stopped for good ends it with the
// error of the client. Items yields that error once, then ends, and Err returns
// it. Close is idempotent and safe to call from any goroutine. Items, Documents
// and Next are for one consumer at a time.
type Stream[M, T any] struct {
	messages <-chan M
	ack      <-chan error
	// parent is the caller's context; ctx is its child, which Close and the
	// timeout of Documents cancel. A sender which stops because parent ended can
	// close the messages before ctx knows, so the caller's context is asked too.
	parent    context.Context
	ctx       context.Context
	cancel    context.CancelFunc
	transform func(M) T
	cleanup   func()
	cause     func() error

	// closed is closed by Close, before the cleanup runs, so that a consumer
	// which wakes up sees a Close and not a cancelled context.
	closed    chan struct{}
	closeOnce sync.Once

	mu      sync.Mutex
	opts    Options
	err     error
	current T
	ackDone bool
	ended   bool
}

// New creates a stream.
func New[M, T any](cfg Config[M, T]) *Stream[M, T] {
	parent := cfg.Ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	return &Stream[M, T]{
		messages:  cfg.Messages,
		ack:       cfg.Ack,
		parent:    parent,
		ctx:       ctx,
		cancel:    cancel,
		transform: cfg.Transform,
		cleanup:   cfg.Cleanup,
		cause:     cfg.Cause,
		closed:    make(chan struct{}),
	}
}

// ctxErr is the error of the caller's context, or of the context of the stream
// (cancelled by the timeout of Documents).
func (s *Stream[M, T]) ctxErr() error {
	if err := s.parent.Err(); err != nil {
		return err
	}
	return s.ctx.Err()
}

func (s *Stream[M, T]) isClosed() bool {
	select {
	case <-s.closed:
		return true
	default:
		return false
	}
}

// finish records the end of the stream. A nil err is a normal end.
func (s *Stream[M, T]) finish(err error) {
	s.mu.Lock()
	s.ended = true
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
}

func (s *Stream[M, T]) isEnded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

// consumeAck waits, once, for the result of the subscription.
func (s *Stream[M, T]) consumeAck() error {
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

// recv returns the next step of the stream: a message, or an error which ends
// the stream (ok is true for both), or ok=false at a normal end.
func (s *Stream[M, T]) recv() (item T, err error, ok bool) {
	var zero T
	if s.isEnded() || s.isClosed() {
		return zero, nil, false
	}
	if err := s.consumeAck(); err != nil {
		s.finish(err)
		return zero, err, true
	}
	for {
		// Order matters: a Close wins over a cancelled context (Close cancels it
		// too), and the context wins over a channel which the cancellation
		// closed.
		if s.isClosed() {
			return zero, nil, false
		}
		if err := s.ctxErr(); err != nil {
			s.finish(err)
			return zero, err, true
		}
		select {
		case msg, open := <-s.messages:
			if open {
				s.mu.Lock()
				s.current = s.transform(msg)
				item = s.current
				s.mu.Unlock()
				return item, nil, true
			}
			if s.isClosed() {
				return zero, nil, false
			}
			if err := s.ctxErr(); err != nil {
				s.finish(err)
				return zero, err, true
			}
			if s.cause != nil {
				if err := s.cause(); err != nil {
					s.finish(err)
					return zero, err, true
				}
			}
			s.finish(nil)
			return zero, nil, false
		case <-s.closed:
		case <-s.ctx.Done():
		case <-s.parent.Done():
		}
	}
}

// Items returns an iterator over the messages. The first error ends the
// iteration: it is the error of the subscription, of the caller's context or of
// the client. A stream closed with Close ends without an error.
func (s *Stream[M, T]) Items() iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for {
			item, err, ok := s.recv()
			if !ok {
				return
			}
			if !yield(item, err) || err != nil {
				return
			}
		}
	}
}

// Seq returns an iterator over the messages which stops at the first error;
// Err tells which.
func (s *Stream[M, T]) Seq() iter.Seq[T] {
	return func(yield func(T) bool) {
		for item, err := range s.Items() {
			if err != nil || !yield(item) {
				return
			}
		}
	}
}

// Next advances to the next message and reports whether there is one. Value
// returns it. When it returns false, Err tells why the stream ended.
func (s *Stream[M, T]) Next() bool {
	_, err, ok := s.recv()
	return ok && err == nil
}

// Value returns the message of the last successful Next.
func (s *Stream[M, T]) Value() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

// Err returns the error which ended the stream, or nil.
func (s *Stream[M, T]) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Close ends the stream and releases its subscription. It never waits for the
// consumer, is idempotent and safe to call from any goroutine; Items ends
// without an error.
func (s *Stream[M, T]) Close() error {
	s.closeOnce.Do(func() {
		close(s.closed)
		s.cancel()
		if s.cleanup != nil {
			s.cleanup()
		}
	})
	return nil
}

// WithOptions sets the limits Documents applies and returns the stream.
func (s *Stream[M, T]) WithOptions(opts Options) *Stream[M, T] {
	s.mu.Lock()
	s.opts = opts
	s.mu.Unlock()
	return s
}

type actioner interface{ RealtimeAction() string }

// Documents reads the stream as JSON documents (see op.DocumentSource) until
// the subscription ends, MaxMessages documents were read or Timeout passed,
// then closes the stream. Reaching the timeout or cancelling the context ends
// the stream normally, without an error.
func (s *Stream[M, T]) Documents() iter.Seq2[jsondoc.JSONDoc, error] {
	return func(yield func(jsondoc.JSONDoc, error) bool) {
		defer s.Close()
		s.mu.Lock()
		opts := s.opts
		s.mu.Unlock()
		if opts.Timeout > 0 {
			timer := time.AfterFunc(opts.Timeout, s.cancel)
			defer timer.Stop()
		}
		actions := map[string]bool{}
		for _, a := range opts.Actions {
			if a = strings.TrimSpace(a); a != "" {
				actions[strings.ToUpper(a)] = true
			}
		}
		var count int64
		for item, err := range s.Items() {
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return
				}
				yield(jsondoc.Empty(), err)
				return
			}
			if len(actions) > 0 {
				if a, ok := any(item).(actioner); ok && !actions[strings.ToUpper(a.RealtimeAction())] {
					continue
				}
			}
			u, ok := any(item).(jsondoc.Unwrapper)
			if !ok {
				continue
			}
			if !yield(u.GetJSONDoc(), nil) {
				return
			}
			count++
			if opts.MaxMessages > 0 && count >= opts.MaxMessages {
				return
			}
		}
	}
}
