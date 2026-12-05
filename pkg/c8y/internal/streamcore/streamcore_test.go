package streamcore

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestStream(ctx context.Context, messages <-chan string, cause func() error, cleanup func()) *Stream[string, string] {
	return New(Config[string, string]{
		Ctx:       ctx,
		Messages:  messages,
		Transform: func(s string) string { return s },
		Cleanup:   cleanup,
		Cause:     cause,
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
	s := New(Config[string, string]{
		Ctx: context.Background(), Messages: make(chan string), Ack: ack, Transform: func(s string) string { return s },
	})
	var errs []error
	for _, err := range s.Items() {
		errs = append(errs, err)
	}
	require.Len(t, errs, 1)
	assert.EqualError(t, s.Err(), "subscribe refused")
}

func TestNextValueSeq(t *testing.T) {
	ch := make(chan string, 3)
	ch <- "a"
	ch <- "b"
	close(ch)
	s := newTestStream(context.Background(), ch, nil, nil)
	var got []string
	for s.Next() {
		got = append(got, s.Value())
	}
	assert.Equal(t, []string{"a", "b"}, got)
	assert.NoError(t, s.Err())
}
