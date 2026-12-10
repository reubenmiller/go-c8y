package realtime

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

// StreamData wraps a realtime message with its action type and typed data payload.
// The Action field indicates what triggered the realtime notification:
// stream.ActionCreate, stream.ActionUpdate or stream.ActionDelete.
type StreamData[T any] struct {
	// Action indicates the realtime action that triggered this message.
	// It is one of stream.ActionCreate, stream.ActionUpdate and stream.ActionDelete.
	Action string

	Channel string

	// Data contains the typed payload of the realtime message
	Data T
}

// SubscribeStreamOptions filter and limit a realtime stream: Actions and
// MaxMessages, applied by Items and Documents. It is [stream.Options].
type SubscribeStreamOptions = stream.Options

// NewStream creates a stream from a channel of realtime messages. The transform
// function converts each Message to the desired type T. ackChan is optionally
// used to wait for the acknowledgement of the subscription. The cleanup function
// is called when Close is invoked.
//
// The streams of the SubscribeStream methods are made by [NewPatternStream];
// use NewStream when you deliver the messages yourself.
func NewStream[T any](
	ctx context.Context,
	messages <-chan *Message,
	ackChan <-chan error,
	transform func(*Message) T,
	cleanup func(),
	opt SubscribeStreamOptions,
) *stream.Stream[T] {
	return stream.New(stream.Config[T]{
		Ctx:     ctx,
		Source:  stream.Chan(messages, transform),
		Ack:     ackChan,
		Cleanup: cleanup,
		Options: opt,
	})
}

// NewPatternStream subscribes to the channel patterns and returns one stream of
// their messages converted by transform. It is the building block of the
// SubscribeStream methods; the client must be connected.
//
// It returns when the platform has acknowledged the subscription of every
// pattern, so an event which is created after it returned is delivered. It
// fails when a pattern is rejected (a [*SubscribeError], for which
// errors.Is(err, [ErrSubscriptionRejected]) is true: the id does not exist),
// when ctx ends (the error of ctx) and when the platform gives no answer within
// 10 seconds. A failed call has released and unsubscribed its patterns and
// leaves no goroutine running. [SubscribeRetryable] tells whether a failed call
// may be sent again.
//
// Closing the stream releases the subscriptions at once (the hub never waits
// for a closed stream), unsubscribes a pattern from the server when no other
// stream uses it, and stops the goroutines which merge several patterns, even
// when ctx is still running. When the client fails for good the stream ends
// with the client's error. When the platform rejects a pattern after a
// reconnect, the stream ends with the [*SubscribeError] of that pattern.
func NewPatternStream[T any](ctx context.Context, c *Client, transform func(*Message) T, opt SubscribeStreamOptions, patterns ...string) (*stream.Stream[T], error) {
	p, err := c.subscribePatterns(ctx, patterns)
	if err != nil {
		return nil, err
	}
	return stream.New(stream.Config[T]{
		Ctx:     p.ctx,
		Source:  stream.Chan(p.messages, transform),
		Cause:   p.cause,
		Cleanup: p.close,
		Options: opt,
	}), nil
}

// SubscribeRetryable tells whether a failed SubscribeStream, or a failed
// [NewPatternStream], may be sent again: only when the platform gave no answer
// in time. The subscription was not made then, so a resend is safe. A rejected
// channel will be rejected again, and the error of a context is the caller's.
func SubscribeRetryable(err error) bool {
	return errors.Is(err, errReplyTimeout)
}

// patternSubscription is the part of a pattern stream which does not depend on
// the type of its values (so it is compiled once, not once per type).
type patternSubscription struct {
	ctx      context.Context
	messages <-chan *Message
	// cause is the error which ended the messages: the rejection of a pattern
	// after a reconnect, else the error of the client.
	cause func() error
	close func()
}

// subscribePatterns subscribes to the patterns and waits for the platform to
// acknowledge all of them. On an error it has released and unsubscribed them.
func (c *Client) subscribePatterns(ctx context.Context, patterns []string) (patternSubscription, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	// stops the forwarders when a pattern ends: that ends the stream
	forwardCtx, stopForwarding := context.WithCancel(streamCtx)

	out := make(chan *Message, 10)
	subs := make([]*subscription, 0, len(patterns))
	acks := make([]<-chan error, 0, len(patterns))
	var forwarders sync.WaitGroup
	for _, pattern := range patterns {
		in := out
		if len(patterns) > 1 {
			in = make(chan *Message, 10)
		}
		sub, ack := c.subscribe(streamCtx, pattern, in, true)
		acks = append(acks, ack)
		if sub == nil { // the pattern is invalid: its channel is closed already
			continue
		}
		subs = append(subs, sub)
		if len(patterns) > 1 {
			forwarders.Add(1)
			go func() {
				defer forwarders.Done()
				defer stopForwarding()
				forward(forwardCtx, in, out)
			}()
		}
	}
	if len(patterns) > 1 {
		go func() {
			forwarders.Wait()
			close(out)
		}()
	}

	p := patternSubscription{
		ctx:      streamCtx,
		messages: out,
		cause: func() error {
			for _, sub := range subs {
				if err := sub.rejectedBy(); err != nil {
					return err
				}
			}
			return c.Err()
		},
		close: func() {
			// release first: the hub may be waiting to deliver to this stream
			for _, sub := range subs {
				sub.release()
			}
			for _, sub := range subs {
				c.unsubscribe(sub)
			}
			stopForwarding()
			cancel()
		},
	}

	if err := awaitAcks(ctx, c.replyTimeout, patterns, acks); err != nil {
		p.close()
		return patternSubscription{}, err
	}
	return p, nil
}

// noAnswerError is the error of a subscribe which the platform did not answer
// within the timeout.
type noAnswerError struct {
	channel string
	wait    time.Duration
}

func (e noAnswerError) Error() string {
	return fmt.Sprintf("realtime: no answer to the subscription to %s within %s", e.channel, e.wait)
}

// Is matches the timeout of a reply, see [SubscribeRetryable].
func (e noAnswerError) Is(target error) bool { return target == errReplyTimeout }

// awaitAcks waits for the acknowledgement of every pattern and returns the
// first error: a rejection, the end of ctx, a client which closed or the
// missing answer within the timeout.
func awaitAcks(ctx context.Context, wait time.Duration, patterns []string, acks []<-chan error) error {
	for i, ack := range acks {
		select {
		case err, ok := <-ack:
			if err == nil && ok {
				continue
			}
			if err == nil {
				// closed without an answer: the context ended or the client closed
				if ctxErr := ctx.Err(); ctxErr != nil {
					return ctxErr
				}
				return ErrClientClosed
			}
			if errors.Is(err, errReplyTimeout) {
				return noAnswerError{channel: patterns[i], wait: wait}
			}
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// forward copies the messages of in to out until in is closed or ctx ends.
func forward(ctx context.Context, in <-chan *Message, out chan<- *Message) {
	for {
		select {
		case msg, ok := <-in:
			if !ok {
				return
			}
			select {
			case out <- msg:
			case <-ctx.Done():
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// jsonStreamData converts a message to a stream value with the payload as a
// JSON document.
func jsonStreamData(msg *Message) StreamData[jsondoc.JSONDoc] {
	return StreamData[jsondoc.JSONDoc]{
		Action:  msg.Payload.RealtimeAction,
		Channel: msg.Channel,
		Data:    jsondoc.New(msg.Payload.Data.Bytes()),
	}
}
