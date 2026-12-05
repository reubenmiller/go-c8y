package notification2

import (
	"context"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestStream(ctx context.Context, messages <-chan *Message, cleanup func()) *Stream[string] {
	return NewStream(ctx, nil, messages, func(m *Message) string { return m.Identifier }, cleanup, stream.Options{})
}

// Closing a stream ends Items without an error (it used to yield
// context.Canceled), and cancelling the context yields the error once.
func TestStream_CloseAndContext(t *testing.T) {
	for i := 0; i < 200; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		s := newTestStream(ctx, make(chan *Message), nil)
		got := make(chan []error, 1)
		go func() {
			var errs []error
			for _, err := range s.Items() {
				errs = append(errs, err)
			}
			got <- errs
		}()
		if i%2 == 0 {
			require.NoError(t, s.Close())
			require.NoError(t, s.Close())
		} else {
			cancel()
		}
		select {
		case errs := <-got:
			if i%2 == 0 {
				assert.Empty(t, errs, "close, run %d", i)
			} else {
				require.Len(t, errs, 1, "cancel, run %d", i)
				assert.ErrorIs(t, errs[0], context.Canceled)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("run %d: Items did not end", i)
		}
		cancel()
		_ = s.Close()
	}
}
