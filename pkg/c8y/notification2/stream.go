package notification2

import (
	"context"
	"encoding/json"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/streamcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// StreamData wraps a realtime message with its action type and typed data payload.
// The Action field indicates what triggered the realtime notification (e.g., "CREATE", "UPDATE", "DELETE").
type StreamData[T any] struct {
	Identifier string

	Description string

	Action string

	// Data contains the typed payload of the realtime message
	Data T
}

// GetJSONDoc returns the payload as a JSON document, so StreamData is a
// jsondoc.Unwrapper and Stream.Documents yields the payloads.
func (d StreamData[T]) GetJSONDoc() jsondoc.JSONDoc {
	if v, ok := any(d.Data).(jsondoc.Unwrapper); ok {
		return v.GetJSONDoc()
	}
	b, err := json.Marshal(d.Data)
	if err != nil {
		return jsondoc.Empty()
	}
	return jsondoc.New(b)
}

// Stream provides an iterator pattern for realtime subscriptions with automatic type conversion.
// It allows consumers to iterate over typed messages from a realtime subscription.
//
// IMPORTANT: Resource Management
// Always call Close() when done with the stream, typically via defer.
// While the subscription will eventually be cleaned up when the context times out,
// defer stream.Close() ensures immediate cleanup when your code exits early.
// Close never waits for the consumer, is idempotent and safe to call from any
// goroutine. Close ends Items without an error; a cancelled context ends it with
// the error of the context.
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
type Stream[T any] struct {
	*coreStream[T]
	client *Client
}

// coreStream is the lifecycle shared with the realtime streams.
type coreStream[T any] = streamcore.Stream[*Message, T]

// NewStream creates a new typed stream from a realtime subscription.
// The transform function converts each Message to the desired type T.
// The cleanup function is called when Close() is invoked for explicit resource cleanup.
//
// If the provided context has a cancel function, you can optionally call stream.Close()
// to explicitly trigger cleanup before the context timeout.
func NewStream[T any](
	ctx context.Context,
	client *Client,
	messages <-chan *Message,
	transform func(*Message) T,
	cleanup func(),
) *Stream[T] {
	return &Stream[T]{
		client: client,
		coreStream: streamcore.New(streamcore.Config[*Message, T]{
			Ctx:       ctx,
			Messages:  messages,
			Transform: transform,
			Cleanup:   cleanup,
		}),
	}
}

// AcknowledgeMessage tells the server that the message was processed.
func (s *Stream[T]) AcknowledgeMessage(messageIdentifier string) error {
	return s.client.SendMessageAck(messageIdentifier)
}
