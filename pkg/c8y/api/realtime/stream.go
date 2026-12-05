package realtime

import (
	"context"
	"errors"
	"sync"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/streamcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// StreamData wraps a realtime message with its action type and typed data payload.
// The Action field indicates what triggered the realtime notification (e.g., "CREATE", "UPDATE", "DELETE").
type StreamData[T any] struct {
	// Action indicates the realtime action that triggered this message.
	// Common values: "CREATE", "UPDATE", "DELETE"
	Action string

	Channel string

	// Data contains the typed payload of the realtime message
	Data T
}

// Stream provides an iterator pattern for realtime subscriptions with automatic type conversion.
// It allows consumers to iterate over typed messages from a realtime subscription.
//
// The methods are Items, Seq, Next and Value to read, Err to ask why the stream
// ended, Close, Documents and WithOptions.
//
// IMPORTANT: Resource Management
// Always call Close() when done with the stream, typically via defer.
// While the subscription will eventually be cleaned up when the context times out,
// defer stream.Close() ensures immediate cleanup when your code exits early.
// Close never waits for the consumer, is idempotent and safe to call from any
// goroutine.
//
// How a stream ends:
//   - Close (or the end of a Documents loop): Items ends without an error.
//   - the caller's context ends: Items yields the context's error once.
//   - the realtime client fails for good (for example a rejected handshake):
//     Items yields the client's error once (errors.Is(err, ErrHandshakeFailed))
//     and Err returns it.
//
// Messages which the server publishes while the client reconnects after a lost
// connection are not delivered.
//
// REQUIRED pattern (consistent with Go best practices):
//
// Using range with Items() (with error handling):
//
//	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
//	defer cancel()
//
//	streamResult := client.Events.SubscribeStream(ctx, deviceID)
//	if streamResult.Err != nil {
//	    return streamResult.Err
//	}
//	stream := streamResult.Data
//	defer stream.Close() // Required: ensures cleanup
//
//	for event, err := range stream.Items() {
//	    if err != nil {
//	        return err
//	    }
//	    if event.Type() == "targetType" {
//	        break // Safe: defer stream.Close() will cleanup
//	    }
//	}
//
// Using range with Seq() (errors stop iteration):
//
//	for event := range stream.Seq() {
//	    log.Printf("Event: %s", event.Type())
//	}
//	if err := stream.Err(); err != nil {
//	    return err
//	}
//
// Using Next() (traditional iterator):
//
//	for stream.Next() {
//	    event := stream.Value()
//	    log.Printf("Event: %s", event.Type())
//	}
//	if err := stream.Err(); err != nil {
//	    return err
//	}
//
// Cleanup happens via:
// 1. defer stream.Close() - immediate cleanup (recommended)
// 2. defer cancel() - cleanup when context cancelled
// 3. Context timeout - cleanup as safety fallback
type Stream[T any] = streamcore.Stream[*Message, T]

// StreamOptions limit how long a stream is read by Documents.
type StreamOptions = streamcore.Options

// NewStream creates a new typed stream from a realtime subscription.
// The transform function converts each Message to the desired type T.
// The ackChan is optionally used to wait for initial subscription acknowledgment.
// The cleanup function is called when Close() is invoked for explicit resource cleanup.
//
// If the provided context has a cancel function, you can optionally call stream.Close()
// to explicitly trigger cleanup before the context timeout.
func NewStream[T any](
	ctx context.Context,
	messages <-chan *Message,
	ackChan <-chan error,
	transform func(*Message) T,
	cleanup func(),
) *Stream[T] {
	return streamcore.New(streamcore.Config[*Message, T]{
		Ctx:       ctx,
		Messages:  messages,
		Ack:       ackChan,
		Transform: transform,
		Cleanup:   cleanup,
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
func NewPatternStream[T any](ctx context.Context, c *Client, transform func(*Message) T, patterns ...string) *Stream[T] {
	p := c.subscribePatterns(ctx, patterns)
	return streamcore.New(streamcore.Config[*Message, T]{
		Ctx:       p.ctx,
		Messages:  p.messages,
		Ack:       p.ack,
		Transform: transform,
		Cause:     c.Err,
		Cleanup:   p.close,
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
