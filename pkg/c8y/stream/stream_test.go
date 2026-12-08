package stream

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ident(s string) string { return s }

func newTestStream(ctx context.Context, messages <-chan string, cause func() error, cleanup func()) *Stream[string] {
	return New(Config[string]{
		Ctx:     ctx,
		Source:  Chan(messages, ident),
		Cleanup: cleanup,
		Cause:   cause,
	})
}

// A cancelled context yields its error exactly once, whichever case of the
// select Go would pick, also when the sender closes the channel because of the
// cancellation.
func TestContextCancelled_YieldsErrorOnce(t *testing.T) {
	for i := 0; i < 200; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		ch := make(chan string)
		s := newTestStream(ctx, ch, nil, nil)

		got := make(chan []error, 1)
		go func() {
			var errs []error
			for _, err := range s.Items() {
				errs = append(errs, err)
			}
			got <- errs
		}()
		if i%2 == 0 {
			// the sender closes its channel because of the cancellation
			go func() {
				<-ctx.Done()
				close(ch)
			}()
		}
		cancel()
		select {
		case errs := <-got:
			require.Len(t, errs, 1, "run %d", i)
			assert.ErrorIs(t, errs[0], context.Canceled, "run %d", i)
		case <-time.After(5 * time.Second):
			t.Fatalf("run %d: Items did not end", i)
		}
		assert.ErrorIs(t, s.Err(), context.Canceled)
		_ = s.Close()
	}
}

// Close from another goroutine, twice, ends Items without an error.
func TestClose_FromAnotherGoroutine_EndsWithoutError(t *testing.T) {
	for i := 0; i < 200; i++ {
		var cleanups int
		var mu sync.Mutex
		s := newTestStream(context.Background(), make(chan string), nil, func() {
			mu.Lock()
			cleanups++
			mu.Unlock()
		})
		got := make(chan []error, 1)
		go func() {
			var errs []error
			for _, err := range s.Items() {
				errs = append(errs, err)
			}
			got <- errs
		}()
		var wg sync.WaitGroup
		for j := 0; j < 2; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				assert.NoError(t, s.Close())
			}()
		}
		wg.Wait()
		select {
		case errs := <-got:
			assert.Empty(t, errs, "run %d", i)
		case <-time.After(5 * time.Second):
			t.Fatalf("run %d: Items did not end", i)
		}
		assert.NoError(t, s.Err())
		mu.Lock()
		assert.Equal(t, 1, cleanups, "the cleanup runs once")
		mu.Unlock()
	}
}

// A channel closed by the client ends the stream with the cause of the client.
func TestClientFailure_IsYieldedOnce(t *testing.T) {
	cause := errors.New("handshake failed")
	ch := make(chan string, 2)
	ch <- "a"
	close(ch)
	s := newTestStream(context.Background(), ch, func() error { return cause }, nil)

	var items []string
	var errs []error
	for item, err := range s.Items() {
		if err != nil {
			errs = append(errs, err)
			continue
		}
		items = append(items, item)
	}
	assert.Equal(t, []string{"a"}, items)
	assert.Equal(t, []error{cause}, errs)
	assert.Equal(t, cause, s.Err())

	// the stream is over: reading again yields nothing
	for range s.Items() {
		t.Fatal("an ended stream yields nothing")
	}
}

// Without a cause a closed channel is a normal end.
func TestChannelClosed_WithoutCause_EndsWithoutError(t *testing.T) {
	ch := make(chan string)
	close(ch)
	s := newTestStream(context.Background(), ch, func() error { return nil }, nil)
	for range s.Items() {
		t.Fatal("no items expected")
	}
	assert.NoError(t, s.Err())
}

// The failure of the subscription is yielded before any message.
func TestAckError_EndsTheStream(t *testing.T) {
	ack := make(chan error, 1)
	ack <- errors.New("subscribe refused")
	close(ack)
	s := New(Config[string]{
		Ctx: context.Background(), Source: Chan(make(chan string), ident), Ack: ack,
	})
	var errs []error
	for _, err := range s.Items() {
		errs = append(errs, err)
	}
	require.Len(t, errs, 1)
	assert.EqualError(t, s.Err(), "subscribe refused")
}

// doc is a message with a realtime action and a payload, like StreamData.
type doc struct{ action, id string }

func (d doc) RealtimeAction() string { return d.action }
func (d doc) GetJSONDoc() jsondoc.JSONDoc {
	return jsondoc.New([]byte(`{"id":"` + d.id + `"}`))
}

func optionsStream(opt Options) *Stream[doc] {
	ch := make(chan doc, 10)
	for _, d := range []doc{{"UPDATE", "u1"}, {"CREATE", "c1"}, {"create", "c2"}, {"CREATE", "c3"}} {
		ch <- d
	}
	return New(Config[doc]{Ctx: context.Background(), Source: Chan(ch, func(d doc) doc { return d }), Options: opt})
}

// Items and Documents apply the same Actions and MaxMessages.
func TestOptions_ItemsAndDocumentsAgree(t *testing.T) {
	opt := Options{Actions: []string{" create "}, MaxMessages: 2}

	s := optionsStream(opt)
	var ids []string
	for d, err := range s.Items() {
		require.NoError(t, err)
		ids = append(ids, d.id)
	}
	assert.Equal(t, []string{"c1", "c2"}, ids)
	assert.NoError(t, s.Err())
	for range s.Items() {
		t.Fatal("a stream at MaxMessages is closed")
	}

	var docs []string
	for d, err := range optionsStream(opt).Documents() {
		require.NoError(t, err)
		docs = append(docs, d.Get("id").String())
	}
	assert.Equal(t, ids, docs)
}

func TestOptions_Empty_KeepsAll(t *testing.T) {
	n := 0
	s := optionsStream(Options{})
	for _, err := range s.Items() {
		require.NoError(t, err)
		if n++; n == 4 {
			break
		}
	}
	assert.Equal(t, 4, n)
}

// hookCtx runs hook on the n-th call of Err: the moment a Close from another
// goroutine lands between the isClosed check and the ctxErr call.
type hookCtx struct {
	context.Context
	n    int
	hook func()
}

func (h *hookCtx) Err() error {
	h.n--
	if h.n == 0 && h.hook != nil {
		h.hook()
	}
	return h.Context.Err()
}

// A Close which lands between the isClosed check and the ctxErr call at the top
// of the loop ends the stream without the error of the context it cancelled.
func TestClose_BetweenChecks_LoopTop_EndsWithoutError(t *testing.T) {
	hc := &hookCtx{Context: context.Background(), n: 1}
	s := newTestStream(hc, make(chan string), nil, nil)
	hc.hook = func() { _ = s.Close() }
	var errs []error
	for _, err := range s.Items() {
		errs = append(errs, err)
	}
	assert.Empty(t, errs)
	assert.NoError(t, s.Err())
}

// The same Close after the source reported a closed channel.
func TestClose_BetweenChecks_AfterClosedChannel_EndsWithoutError(t *testing.T) {
	ch := make(chan string)
	close(ch)
	hc := &hookCtx{Context: context.Background(), n: 2}
	s := newTestStream(hc, ch, nil, nil)
	hc.hook = func() { _ = s.Close() }
	var errs []error
	for _, err := range s.Items() {
		errs = append(errs, err)
	}
	assert.Empty(t, errs)
	assert.NoError(t, s.Err())
}

// The action constants are untyped, so they work as an Options.Actions entry
// and compare with the action of a message.
func TestActionConstants(t *testing.T) {
	assert.Equal(t, "CREATE", ActionCreate)
	assert.Equal(t, "UPDATE", ActionUpdate)
	assert.Equal(t, "DELETE", ActionDelete)

	ch := make(chan doc, 2)
	ch <- doc{ActionUpdate, "u1"}
	ch <- doc{ActionCreate, "c1"}
	close(ch)
	s := New(Config[doc]{
		Ctx:     context.Background(),
		Source:  Chan(ch, func(d doc) doc { return d }),
		Options: Options{Actions: []string{ActionCreate}},
	})
	var got []doc
	for d, err := range s.Items() {
		require.NoError(t, err)
		got = append(got, d)
	}
	require.Len(t, got, 1)
	assert.True(t, got[0].action == ActionCreate)
}
