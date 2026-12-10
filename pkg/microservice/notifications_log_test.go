package microservice

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	notification2api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// The backoff of a failed subscription is logged as duration text.
func TestSubscribeNotifications_BackoffIsDurationText(t *testing.T) {
	old := notificationMinBackoff
	notificationMinBackoff = time.Second
	defer func() { notificationMinBackoff = old }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"general/internalError","message":"down"}`))
	}))
	defer srv.Close()

	var logs safeBuffer
	ms, err := New(Options{Host: srv.URL, Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	require.NoError(t, err)
	ms.SetServiceUsers([]model.ServiceUser{{Tenant: "t1", Username: "u", Password: "p"}})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- ms.SubscribeNotifications(ctx, "t1", NotificationOptions{
			ClientOptions: notification2api.ClientOptions{Consumer: "c"},
		}, nil)
	}()
	require.Eventually(t, func() bool { return strings.Contains(logs.String(), "retrying") }, 10*time.Second, 10*time.Millisecond, logs.String())
	cancel()
	require.NoError(t, <-done)

	assert.Contains(t, logs.String(), `"msg":"Notification subscription failed, retrying"`)
	assert.Contains(t, logs.String(), `"retryIn":"1s"`)
}
