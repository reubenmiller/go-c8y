package realtime

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

func testStream(opt SubscribeStreamOptions, msgs ...[2]string) *stream.Stream[StreamData[jsondoc.JSONDoc]] {
	ch := make(chan *Message, len(msgs))
	for _, m := range msgs {
		msg := &Message{Channel: "/alarms/1"}
		msg.Payload.RealtimeAction = m[0]
		msg.Payload.Data = jsondoc.New([]byte(m[1]))
		ch <- msg
	}
	return NewStream(context.Background(), ch, nil, func(msg *Message) StreamData[jsondoc.JSONDoc] {
		return StreamData[jsondoc.JSONDoc]{Action: msg.Payload.RealtimeAction, Channel: msg.Channel, Data: msg.Payload.Data}
	}, nil, opt)
}

func read(s *stream.Stream[StreamData[jsondoc.JSONDoc]]) (docs []string, errs []error) {
	for d, err := range s.Documents() {
		if err != nil {
			errs = append(errs, err)
			continue
		}
		docs = append(docs, string(d.Raw()))
	}
	return
}

// Items and Documents apply the same Actions and MaxMessages.
func TestStreamItemsAndDocuments_ApplyOptions(t *testing.T) {
	msgs := [][2]string{{"CREATE", `{"id":"1"}`}, {"UPDATE", `{"id":"2"}`}, {"CREATE", `{"id":"3"}`}, {"CREATE", `{"id":"4"}`}}
	opt := SubscribeStreamOptions{Actions: []string{"create"}, MaxMessages: 2}

	docs, errs := read(testStream(opt, msgs...))
	if len(errs) != 0 || len(docs) != 2 || docs[0] != `{"id":"1"}` || docs[1] != `{"id":"3"}` {
		t.Errorf("documents: docs=%v errs=%v", docs, errs)
	}

	var items []string
	for item, err := range testStream(opt, msgs...).Items() {
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, string(item.Data.Raw()))
	}
	if len(items) != 2 || items[0] != docs[0] || items[1] != docs[1] {
		t.Errorf("items %v differ from documents %v", items, docs)
	}
}
