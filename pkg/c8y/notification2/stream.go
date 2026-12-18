package notification2

import (
	"context"
	"encoding/json"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

// StreamData wraps a realtime message with its action type and typed data payload.
// The Action field indicates what triggered the realtime notification:
// stream.ActionCreate, stream.ActionUpdate or stream.ActionDelete.
type StreamData[T any] struct {
	// Identifier is the first header line of the message: the id which the
	// platform gave it. Pass it to [Stream.AcknowledgeMessage] when the message
	// is processed. The platform sends a message again when it is not
	// acknowledged.
	Identifier string

	// Description is the second header line of the message. It names the source
	// of the notification as "/<tenant>/<api>/<sourceId>", for example
	// /t12345/alarms/391020227 (checked live). Read it with
	// [DescriptionSource]. The live check recorded it for a subscription on a
	// device. For alarmsWithChildren and eventsWithChildren on a group it was
	// not checked whether the id is the group or the item's source (the
	// payload's source.id is the item's source).
	Description string

	// Action is the third header line of the message: the action of the change
	// (stream.ActionCreate, stream.ActionUpdate or stream.ActionDelete).
	Action string

	// Data contains the typed payload of the realtime message: the JSON of the
	// item as the REST API returns it, reduced to the fragments of
	// FragmentsToCopy when the subscription sets them. The payload of a DELETE
	// is not JSON (the platform sends a Java object string), so Data holds no
	// usable document for it: read the source id from Description.
	//
	// The payload of an alarm UPDATE has source.id and source.self but no
	// source.name. The CREATE of an alarm or an event and the UPDATE of an
	// event have source.name. Read the name from the CREATE or from the
	// inventory.
	Data T
}

// RealtimeAction returns the action of the message, so that the Actions option
// of the stream applies to it.
func (d StreamData[T]) RealtimeAction() string { return d.Action }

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

// Stream is the stream of a Notification 2.0 subscription: a [stream.Stream]
// (methods Items, Err, Close and Documents) which adds AcknowledgeMessage.
//
// IMPORTANT: Resource Management
// Always call Close() when done with the stream, typically via defer.
// While the subscription will eventually be cleaned up when the context times out,
// defer stream.Close() ensures immediate cleanup when your code exits early.
// Close never waits for the consumer, is idempotent and safe to call from any
// goroutine. Close ends Items without an error; a canceled context ends it with
// the error of the context.
//
//	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
//	defer cancel()
//
//	streamResult := client.Notification2.SubscribeStream(ctx, opts)
//	if streamResult.Err != nil {
//	    return streamResult.Err
//	}
//	stream := streamResult.Data
//	defer stream.Close() // Required: ensures cleanup
//
//	for msg, err := range stream.Items() {
//	    if err != nil {
//	        return err
//	    }
//	    log.Printf("%s: %s", msg.Action, msg.Identifier)
//	}
//
// Cleanup happens via:
// 1. defer stream.Close() - immediate cleanup (recommended)
// 2. defer cancel() - cleanup when context cancelled
// 3. Context timeout - cleanup as safety fallback
type Stream[T any] struct {
	*stream.Stream[T]
	client *Client
}

// NewStream creates a new typed stream from a Notification 2.0 subscription.
// The transform function converts each Message to the desired type T.
// When the client stops because the platform rejected the subscription, Items
// yields the error of Client.Err once (it wraps ErrSubscriptionRejected) and
// Err returns it.
// The cleanup function is called when Close() is invoked for explicit resource cleanup.
// opt filters and limits the stream. A message which opt.Actions drops is not
// acknowledged (see AcknowledgeMessage).
//
// If the provided context has a cancel function, you can optionally call stream.Close()
// to explicitly trigger cleanup before the context timeout.
func NewStream[T any](
	ctx context.Context,
	client *Client,
	messages <-chan *Message,
	transform func(*Message) T,
	cleanup func(),
	opt stream.Options,
) *Stream[T] {
	var cause func() error
	if client != nil {
		cause = client.Err
	}
	return &Stream[T]{
		client: client,
		Stream: stream.New(stream.Config[T]{
			Ctx:     ctx,
			Source:  stream.Chan(messages, transform),
			Cleanup: cleanup,
			Cause:   cause,
			Options: opt,
		}),
	}
}

// AcknowledgeMessage tells the server that the message was processed.
func (s *Stream[T]) AcknowledgeMessage(messageIdentifier string) error {
	return s.client.SendMessageAck(messageIdentifier)
}
