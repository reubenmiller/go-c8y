package api_test

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	notif "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/microservice"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// logRecords collects log records with their attributes.
type logRecords struct {
	mu      sync.Mutex
	records []slog.Record
}

func (l *logRecords) Enabled(context.Context, slog.Level) bool { return true }
func (l *logRecords) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	l.records = append(l.records, r)
	l.mu.Unlock()
	return nil
}
func (l *logRecords) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *logRecords) WithGroup(string) slog.Handler      { return l }

// errText returns the text of the err attribute of the first record with the
// message.
func (l *logRecords) errText(msg string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.records {
		if r.Message != msg {
			continue
		}
		text := ""
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "err" {
				text = a.Value.String()
				return false
			}
			return true
		})
		return text, true
	}
	return "", false
}

// The platform answers a refused upgrade with an HTML page: the first connect
// reports the message of the page, not markup, and the log record keeps the
// dial error.
func TestNotification2Offline_FirstConnectRefusedWithHTMLPage(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	logs := &logRecords{}
	// CreateClient renews a token which is not valid, so the client is made
	// from the token directly
	nc, err := notification2.NewClient(client.BaseURL().String(), nil, notification2.Subscription{
		Consumer: "htmlConsumer",
		Token:    "invalidtoken",
	}, notification2.ConnectionOptions{})
	require.NoError(t, err)
	nc.SetLogger(slog.New(logs))
	nc.SetConnector(client)
	defer nc.Close()

	err = nc.ConnectContext(ctx)
	require.Error(t, err)
	assert.ErrorIs(t, err, notification2.ErrSubscriptionRejected)
	assert.Contains(t, err.Error(), "status 401")
	assert.Contains(t, err.Error(), "Failed to create producer/consumer:")
	assert.NotContains(t, err.Error(), "<")
	var ue *notification2.UpgradeError
	require.ErrorAs(t, err, &ue)
	assert.Equal(t, 401, ue.Status)

	logged, ok := logs.errText("Failed to establish connection")
	require.True(t, ok, "the failed connect is logged")
	assert.Equal(t, "websocket: bad handshake", logged)
}

// An empty token is a 400 page.
func TestNotification2Offline_FirstConnectEmptyTokenPage(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	srv.Notification2.FailUpgradesWithMessage(400, 1, "Invalid query params: JWT String argument cannot be null or empty.", fakeserver.UpgradeFormatHTML)
	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: notif.ClientOptions{
		Consumer: "emptyConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "emptySub"},
	}})
	require.Error(t, res.Err)
	assert.Contains(t, res.Err.Error(), "status 400 (Invalid query params: JWT String argument cannot be null or empty.)")
	assert.False(t, res.Retryable)
}

// A reconnect which meets the HTML page names the message too.
func TestNotification2Offline_ReconnectRejectedWithHTMLPage(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	rec := &stateRecorder{}
	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: recordedOptions(rec, "htmlReconnect")})
	require.NoError(t, res.Err)
	defer res.Data.Close()
	conn := srv.Notification2.WaitForConnection(3 * time.Second)
	require.NotNil(t, conn)

	srv.Notification2.FailUpgradesWithMessage(403, -1, "Access denied", fakeserver.UpgradeFormatHTML)
	conn.Close()
	errs := drainStream(t, res.Data, reconnectWait(1))
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], notification2.ErrSubscriptionRejected)
	assert.Contains(t, errs[0].Error(), "status 403 (Access denied)")
	assert.Equal(t, 1, strings.Count(errs[0].Error(), "status 403"), errs[0].Error())
	assert.NotContains(t, errs[0].Error(), "<")
}

// The helper which creates the subscription again after a refused first connect
// has the status and the message in its record and in the error of its state
// callback.
func TestNotification2Offline_HelperRecordNamesRefusedFirstConnect(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	_, srv := testcore.CreateTestClientWithFakeServer(t)
	logs := &logRecords{}
	client, err := api.NewClientFromEnvironment(api.ClientOptions{Logger: slog.New(logs), Retry: &api.RetryOptions{Count: 1}})
	require.NoError(t, err)
	ms := &microservice.Microservice{Client: client}
	ms.SetServiceUsers([]model.ServiceUser{{Tenant: "t12345", Username: "service_app", Password: "pw"}})

	var mu sync.Mutex
	var rejected []error
	srv.Notification2.FailUpgradesWithMessage(403, 1, "Access Denied", fakeserver.UpgradeFormatJSON)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- ms.SubscribeNotifications(ctx, "t12345", microservice.NotificationOptions{
			ClientOptions: notif.ClientOptions{Consumer: "recordConsumer"},
			Subscription: &notif.CreateOptions{
				Context:            "tenant",
				Subscription:       "recordSub",
				SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarms"}},
			},
			OnStateChange: func(_ string, state notification2.State, err error) {
				if state == notification2.StateRejected {
					mu.Lock()
					rejected = append(rejected, err)
					mu.Unlock()
				}
			},
		}, func(context.Context, microservice.NotificationMessage) error { return nil })
	}()

	require.Eventually(t, func() bool {
		_, ok := logs.errText("Notification subscription rejected, creating it again")
		return ok
	}, 10*time.Second, 50*time.Millisecond)
	text, _ := logs.errText("Notification subscription rejected, creating it again")
	assert.Contains(t, text, "status 403")
	assert.Contains(t, text, "Access Denied")

	mu.Lock()
	require.Len(t, rejected, 1)
	assert.Contains(t, rejected[0].Error(), "status 403")
	assert.Contains(t, rejected[0].Error(), "Access Denied")
	mu.Unlock()

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("SubscribeNotifications did not return after cancellation")
	}
}
