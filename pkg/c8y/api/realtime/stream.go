package realtime

import (
	"context"
	"errors"
	"sync"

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
// Closing the stream releases the subscriptions at once (the hub never waits
// for a closed stream), unsubscribes a pattern from the server when no other
// stream uses it, and stops the goroutines which merge several patterns, even
// when ctx is still running. When the client fails for good the stream ends
// with the client's error.
func NewPatternStream[T any](ctx context.Context, c *Client, transform func(*Message) T, opt SubscribeStreamOptions, patterns ...string) *stream.Stream[T] {
	p := c.subscribePatterns(ctx, patterns)
	return stream.New(stream.Config[T]{
		Ctx:     p.ctx,
		Source:  stream.Chan(p.messages, transform),
		Ack:     p.ack,
		Cause:   c.Err,
		Cleanup: p.close,
		Options: opt,
	})
}

// patternSubscription is the part of a pattern stream which does not depend on
// the type of its values (so it is compiled once, not once per type).
type patternSubscription struct {
	ctx      context.Context
	messages <-chan *Message
	ack      <-chan error
	close    func()
}

func (c *Client) subscribePatterns(ctx context.Context, patterns []string) patternSubscription {
	streamCtx, cancel := context.WithCancel(ctx)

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
				forward(streamCtx, in, out)
			}()
		}
	}
	if len(patterns) > 1 {
		go func() {
			forwarders.Wait()
			close(out)
		}()
	}

	return patternSubscription{
		ctx:      streamCtx,
		messages: out,
		ack:      joinAcks(streamCtx, acks),
		close: func() {
			// release first: the hub may be waiting to deliver to this stream
			for _, sub := range subs {
				sub.release()
			}
			for _, sub := range subs {
				c.unsubscribe(sub)
			}
			cancel()
		},
	}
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

// joinAcks combines the acknowledgements of several subscriptions into one
// channel which delivers their joined error, if any.
func joinAcks(ctx context.Context, acks []<-chan error) <-chan error {
	if len(acks) == 1 {
		return acks[0]
	}
	joined := make(chan error, 1)
	go func() {
		defer close(joined)
		var errs []error
		for _, ack := range acks {
			select {
			case err, ok := <-ack:
				if ok && err != nil {
					errs = append(errs, err)
				}
			case <-ctx.Done():
				return
			}
		}
		if err := errors.Join(errs...); err != nil {
			joined <- err
		}
	}()
	return joined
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
