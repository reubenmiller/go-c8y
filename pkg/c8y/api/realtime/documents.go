package realtime

import (
	"context"
	"encoding/json"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

// GetJSONDoc returns the message payload as a JSON document, so StreamData is
// a jsondoc.Unwrapper like the other models.
func (d StreamData[T]) GetJSONDoc() jsondoc.JSONDoc {
	if v, ok := any(d.Data).(jsondoc.Unwrapper); ok {
		return v.GetJSONDoc() // includes jsondoc.JSONDoc itself
	}
	b, err := json.Marshal(d.Data)
	if err != nil {
		return jsondoc.Empty()
	}
	return jsondoc.New(b)
}

// RealtimeAction returns the action that triggered the message (for example stream.ActionCreate).
func (d StreamData[T]) RealtimeAction() string { return d.Action }

// SubscribeStream subscribes to one or more channel patterns (e.g.
// Alarms("*"), Measurements("12345")) and returns one stream of their
// messages, with the payload as a JSON document. Use it for channels that no
// typed service covers, or to listen to several kinds of data at once.
//
// Close the stream (or cancel ctx) to end it: Close releases the subscriptions
// at once and stops the goroutines which merge the patterns, even while ctx is
// running. Messages which the server publishes while the client reconnects
// after a lost connection are not delivered. When the client fails for good,
// Items yields the client's error (for example ErrHandshakeFailed).
//
// opt filters and limits the stream: Items and Documents both keep only the
// messages with one of opt.Actions and end after opt.MaxMessages. Use
// SubscribeStreamOptions{} for all messages.
//
//	patterns := []string{realtime.Alarms("*"), realtime.Events("*")}
//	result := client.Realtime().SubscribeStream(ctx, patterns, realtime.SubscribeStreamOptions{Actions: []string{stream.ActionCreate}})
func (c *Client) SubscribeStream(ctx context.Context, patterns []string, opt SubscribeStreamOptions) op.Result[*stream.Stream[StreamData[jsondoc.JSONDoc]]] {
	if err := c.ConnectContext(ctx); err != nil {
		if dry, ok := DryRunStream[StreamData[jsondoc.JSONDoc]](ctx, c, err, patterns...); ok {
			return dry
		}
		return op.Failed[*stream.Stream[StreamData[jsondoc.JSONDoc]]](err, false)
	}
	st, err := NewPatternStream(ctx, c, jsonStreamData, opt, patterns...)
	if err != nil {
		return op.Failed[*stream.Stream[StreamData[jsondoc.JSONDoc]]](err, SubscribeRetryable(err))
	}
	return op.OK(st)
}
