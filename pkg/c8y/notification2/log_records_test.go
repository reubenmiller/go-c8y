package notification2

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/wsdial"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// logServer accepts websocket connections and, with drop, closes each one at
// once.
func logServer(t *testing.T, drop bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		if drop {
			_ = conn.Close()
			return
		}
		go func() {
			defer conn.Close()
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLogRecords_NormalCloseIsQuiet(t *testing.T) {
	srv := logServer(t, false)
	var logs lockedBuffer
	c, err := NewClient(srv.URL, nil, Subscription{Token: "t"}, ConnectionOptions{})
	require.NoError(t, err)
	c.SetLogger(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo})))
	require.NoError(t, c.ConnectContext(context.Background()))

	require.NoError(t, c.Unsubscribe())
	require.NoError(t, c.Close())
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, logs.String(), "a normal close logs nothing at Info or above")

	// The same records are there at Debug.
	var debug lockedBuffer
	c, err = NewClient(srv.URL, nil, Subscription{Token: "t"}, ConnectionOptions{})
	require.NoError(t, err)
	c.SetLogger(slog.New(slog.NewTextHandler(&debug, &slog.HandlerOptions{Level: slog.LevelDebug})))
	require.NoError(t, c.ConnectContext(context.Background()))
	require.NoError(t, c.Unsubscribe())
	require.NoError(t, c.Close())
	require.Eventually(t, func() bool {
		out := debug.String()
		return strings.Contains(out, `level=DEBUG msg=unsubscribing`) && strings.Contains(out, `level=DEBUG msg="Worker is shutting down"`)
	}, 5*time.Second, 10*time.Millisecond, debug.String())
	assert.Contains(t, debug.String(), "level=DEBUG msg=\"Establishing connection\" url=")
}

func TestLogRecords_RetryingHasDurationText(t *testing.T) {
	srv := logServer(t, true)
	for name, newHandler := range map[string]func(*lockedBuffer) slog.Handler{
		"json": func(b *lockedBuffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
		"text": func(b *lockedBuffer) slog.Handler { return slog.NewTextHandler(b, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			var logs lockedBuffer
			c, err := NewClient(srv.URL, nil, Subscription{Token: "t"}, ConnectionOptions{})
			require.NoError(t, err)
			c.SetLogger(slog.New(newHandler(&logs)))
			require.NoError(t, c.ConnectContext(context.Background()))
			defer c.Close()

			require.Eventually(t, func() bool { return strings.Contains(logs.String(), "Retrying") }, 10*time.Second, 10*time.Millisecond, logs.String())
			out := logs.String()
			assert.NotContains(t, out, "Retrying in")
			if name == "json" {
				assert.Contains(t, out, `"level":"WARN","msg":"Retrying","retryIn":"5s"`)
			} else {
				assert.Contains(t, out, "level=WARN msg=Retrying retryIn=5s")
			}
		})
	}
}

func TestDryRunSubscribeLogsAtDebug(t *testing.T) {
	var info lockedBuffer
	c, err := NewClient("http://127.0.0.1:1", nil, Subscription{Token: "t", Consumer: "c1"}, ConnectionOptions{})
	require.NoError(t, err)
	c.SetLogger(slog.New(slog.NewTextHandler(&info, nil)))
	_, ok := DryRunStream[string](context.Background(), c, wsdial.ErrDryRun)
	require.True(t, ok)
	assert.Empty(t, info.String())

	var debug lockedBuffer
	c, err = NewClient("http://127.0.0.1:1", nil, Subscription{Token: "t", Consumer: "c1"}, ConnectionOptions{})
	require.NoError(t, err)
	c.SetLogger(slog.New(slog.NewJSONHandler(&debug, &slog.HandlerOptions{Level: slog.LevelDebug})))
	_, ok = DryRunStream[string](context.Background(), c, wsdial.ErrDryRun)
	require.True(t, ok)
	assert.Contains(t, debug.String(), `"level":"DEBUG","msg":"DRY RUN subscribe"`)
}
