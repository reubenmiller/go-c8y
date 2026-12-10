package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syncBuffer is a log sink which the test reads while the client may still log.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newLogClient(t *testing.T, handler slog.Handler, retry time.Duration) (*Client, *fakeserver.FakeServer) {
	t.Helper()
	srv := fakeserver.New(t)
	c, err := NewClient(nil, ClientOptions{
		Host: srv.URL(), Tenant: "t12345", Username: "admin", Password: "pw",
		Logger: slog.New(handler),
	})
	require.NoError(t, err)
	c.retryInterval = retry
	t.Cleanup(func() { _ = c.Close() })
	return c, srv
}

// After the lost connection the client logs "Retrying" with the wait as
// duration text, in a JSON handler and in a text handler.
func TestLogRecords_RetryingIsConstantWithDurationText(t *testing.T) {
	for name, newHandler := range map[string]func(*syncBuffer) slog.Handler{
		"json": func(b *syncBuffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
		"text": func(b *syncBuffer) slog.Handler { return slog.NewTextHandler(b, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			var buf syncBuffer
			c, srv := newLogClient(t, newHandler(&buf), 50*time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			require.NoError(t, c.ConnectContext(ctx))
			s := newJSONStream(t, ctx, c, Alarms("*"))
			defer s.Close()
			waitConn(t, srv, "/alarms/*")

			srv.Realtime.DropConnections()
			require.Eventually(t, func() bool { return strings.Contains(buf.String(), "Retrying") }, 10*time.Second, 10*time.Millisecond)
			out := buf.String()
			assert.NotContains(t, out, "Retrying in")
			if name == "json" {
				assert.Contains(t, out, `"msg":"Retrying"`)
				assert.Contains(t, out, `"retryIn":"50ms"`)
				// The lost connection is logged at Info.
				assert.Contains(t, out, `"level":"INFO","msg":"ws ReadJSON"`)
			} else {
				assert.Contains(t, out, "msg=Retrying")
				assert.Contains(t, out, "retryIn=50ms")
			}
		})
	}
}

func TestLogRecords_EstablishingConnectionHasTheURLAsAttribute(t *testing.T) {
	var buf syncBuffer
	c, srv := newLogClient(t, slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}), time.Second)
	require.NoError(t, c.ConnectContext(context.Background()))

	for line := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
		var rec map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &rec))
		if rec["msg"] == "Establishing connection" {
			assert.Equal(t, "DEBUG", rec["level"])
			assert.Contains(t, rec["url"], strings.TrimPrefix(srv.URL(), "http"))
			return
		}
	}
	t.Fatalf("no Establishing connection record in %s", buf.String())
}

// Closing the stream and the client logs nothing at Info or above.
func TestLogRecords_NormalCloseIsQuiet(t *testing.T) {
	c, srv, _, logs := newStateClient(t, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	s := newJSONStream(t, ctx, c, Alarms("*"))
	conn := waitConn(t, srv, "/alarms/*")
	publish(t, conn, "/alarms/*")
	require.NoError(t, nextItem(t, s))

	logs.mu.Lock()
	before := len(logs.records)
	logs.mu.Unlock()

	s.Close()
	require.NoError(t, c.Close())
	time.Sleep(200 * time.Millisecond) // the reader and the workers finish after Close

	logs.mu.Lock()
	defer logs.mu.Unlock()
	for _, r := range logs.records[before:] {
		assert.Less(t, r.Level, slog.LevelInfo, "a normal close logged %q at %s", r.Message, r.Level)
	}
}

// A canceled context ends the stream quietly too.
func TestLogRecords_ContextCancelIsQuiet(t *testing.T) {
	c, srv, _, logs := newStateClient(t, time.Second)
	require.NoError(t, c.ConnectContext(context.Background()))
	ctx, cancel := context.WithCancel(context.Background())
	s := newJSONStream(t, ctx, c, Alarms("*"))
	defer s.Close()
	waitConn(t, srv, "/alarms/*")

	logs.mu.Lock()
	before := len(logs.records)
	logs.mu.Unlock()
	cancel()
	time.Sleep(200 * time.Millisecond)

	logs.mu.Lock()
	defer logs.mu.Unlock()
	for _, r := range logs.records[before:] {
		assert.Less(t, r.Level, slog.LevelInfo, "a canceled context logged %q at %s", r.Message, r.Level)
	}
}
