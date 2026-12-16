package api_test

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	notif "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/currenttenant"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// reconnectWait is how long a test waits for a reconnect: the first retry
// comes after notification2.MinimumRetryInterval, the next one after twice it.
func reconnectWait(retries int) time.Duration {
	d := time.Duration(0)
	interval := notification2.MinimumRetryInterval
	for i := 0; i < retries; i++ {
		d += time.Duration(interval) * time.Second
		interval *= 2
	}
	return d + 5*time.Second
}

// drainStream reads the stream until it ends and returns the errors it yielded.
func drainStream(t *testing.T, st *notif.MessageStream, timeout time.Duration) []error {
	t.Helper()
	got := make(chan []error, 1)
	go func() {
		var errs []error
		for _, err := range st.Items() {
			if err != nil {
				errs = append(errs, err)
			}
		}
		got <- errs
	}()
	select {
	case errs := <-got:
		return errs
	case <-time.After(timeout):
		t.Fatal("the stream did not end")
		return nil
	}
}

func assertNoLeak(t *testing.T, baseline int) {
	t.Helper()
	assert.Eventually(t, func() bool { return runtime.NumGoroutine() <= baseline+2 }, 3*time.Second, 50*time.Millisecond,
		"no goroutines are left running (baseline %d, now %d)", baseline, runtime.NumGoroutine())
}

// The token of the subscription expires and its renewal is answered with 404
// (the subscription was deleted): the stream ends with ErrSubscriptionRejected
// instead of retrying forever.
func TestNotification2Offline_RejectedRenewalEndsStream(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	_ = client.Tenants.Current.Get(context.Background(), currenttenant.GetOptions{})
	baseline := runtime.NumGoroutine()
	srv.Notification2.SetTokenLifetime(time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	nc, err := client.Notification2.CreateClient(ctx, notif.ClientOptions{
		Consumer: "rejectConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "rejectSub"},
	})
	require.NoError(t, err)
	require.NoError(t, nc.ConnectContext(ctx))
	st := notif.StreamClient(ctx, nc, stream.Options{})
	defer st.Close()

	conn := srv.Notification2.WaitForConnection(2 * time.Second)
	require.NotNil(t, conn)
	require.NoError(t, nc.Err(), "no error while the client runs")

	// The fake signs its tokens, so the SDK only renews one that has expired
	// (the SDK allows 5 seconds): wait until the one second token is over.
	time.Sleep(2 * time.Second)
	srv.Notification2.FailTokens(404, -1)
	conn.Close()

	errs := drainStream(t, st, reconnectWait(1))
	require.Len(t, errs, 1, "Items yields the error once")
	assert.ErrorIs(t, errs[0], notification2.ErrSubscriptionRejected)
	assert.True(t, api.IsNotFound(errs[0]), "the error of the renewal is kept")
	assert.ErrorIs(t, nc.Err(), notification2.ErrSubscriptionRejected)
	assert.ErrorIs(t, st.Err(), notification2.ErrSubscriptionRejected)
	select {
	case <-nc.Done():
	default:
		t.Error("Done is closed when the client stops")
	}
	st.Close()
	assertNoLeak(t, baseline)
}

// The reconnect is answered with 403: the stream ends and names the status.
func TestNotification2Offline_RejectedUpgradeEndsStream(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	_ = client.Tenants.Current.Get(context.Background(), currenttenant.GetOptions{})
	baseline := runtime.NumGoroutine()

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: notif.ClientOptions{
		Consumer: "upgradeConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "upgradeSub"},
	}})
	require.NoError(t, res.Err)
	st := res.Data
	defer st.Close()

	conn := srv.Notification2.WaitForConnection(2 * time.Second)
	require.NotNil(t, conn)
	srv.Notification2.FailUpgrades(403, -1)
	conn.Close()

	errs := drainStream(t, st, reconnectWait(1))
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], notification2.ErrSubscriptionRejected)
	assert.Contains(t, errs[0].Error(), "403")
	assert.Contains(t, errs[0].Error(), "injected upgrade failure", "the message of the platform, not only the bad handshake")
	var upgrade *notification2.UpgradeError
	require.ErrorAs(t, errs[0], &upgrade)
	assert.Equal(t, 403, upgrade.Status)
	assert.Equal(t, "injected upgrade failure", upgrade.Message)
	assert.ErrorIs(t, st.Err(), notification2.ErrSubscriptionRejected)
	st.Close()
	assertNoLeak(t, baseline)
}

// A platform restart (503 on the next upgrades) is retried until it works.
func TestNotification2Offline_ServiceUnavailableKeepsRetrying(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: notif.ClientOptions{
		Consumer: "restartConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "restartSub"},
	}})
	require.NoError(t, res.Err)
	st := res.Data
	defer st.Close()

	conn := srv.Notification2.WaitForConnection(2 * time.Second)
	require.NotNil(t, conn)
	srv.Notification2.FailUpgrades(503, 2)
	conn.Close()

	reconnected := srv.Notification2.WaitForConnection(reconnectWait(3))
	require.NotNil(t, reconnected, "the client connects on the third try")
	pushTestMessage(t, reconnected, "after-restart")

	for msg, err := range st.Items() {
		require.NoError(t, err)
		assert.Equal(t, "after-restart", msg.Data.Get("id").String())
		break
	}
	assert.NoError(t, st.Err())
}

// StreamClient streams a client the caller created and connected, and Close
// unsubscribes.
func TestNotification2Offline_StreamClient(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	nc, err := client.Notification2.CreateClient(ctx, notif.ClientOptions{
		Consumer: "ownConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "ownSub"},
	})
	require.NoError(t, err)
	st := notif.StreamClient(ctx, nc, stream.Options{Actions: []string{stream.ActionCreate}})
	require.NoError(t, nc.ConnectContext(ctx))

	conn := srv.Notification2.WaitForConnection(2 * time.Second)
	require.NotNil(t, conn)
	pushTestMessage(t, conn, "1")

	for msg, err := range st.Items() {
		require.NoError(t, err)
		assert.Equal(t, stream.ActionCreate, msg.Action)
		assert.Equal(t, "1", msg.Data.Get("id").String())
		break
	}

	st.Close()
	select {
	case <-conn.Unsubscribed():
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not send the unsubscribe message")
	}
	select {
	case <-nc.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not close the client")
	}
	assert.NoError(t, nc.Err(), "a Close by the caller is not a rejection")
}

// SubscribeStream in dry run mode sends the token request only and returns the
// skipped result, as before.
func TestNotification2Offline_SubscribeStreamDryRunUnchanged(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res := client.Notification2.SubscribeStream(api.WithDryRun(ctx, true), notif.SubscribeStreamOptions{ClientOptions: notif.ClientOptions{
		Consumer: "dryConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "drySub"},
	}})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusSkipped, res.Status, "dry run skips")
	assert.Nil(t, srv.Notification2.WaitForConnection(200*time.Millisecond), "no websocket is opened")
}

// The first connect of a refused upgrade returns the same error as a refused
// reconnect: it wraps ErrSubscriptionRejected for a 4xx status, names the status
// and the message, and keeps the dial error. SubscribeStream marks it Retryable
// false for a rejection and true for a 5xx.
func TestNotification2Offline_FirstConnectRejected(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opts := notif.ClientOptions{
		Consumer: "firstConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "firstSub"},
	}

	srv.Notification2.FailUpgrades(403, -1)
	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: opts})
	require.Error(t, res.Err)
	assert.ErrorIs(t, res.Err, notification2.ErrSubscriptionRejected)
	assert.Contains(t, res.Err.Error(), "status 403 (injected upgrade failure)")
	assert.Contains(t, res.Err.Error(), "websocket: bad handshake", "the dial error stays")
	assert.False(t, res.Retryable, "a rejection would fail again")
	var ue *notification2.UpgradeError
	require.ErrorAs(t, res.Err, &ue)
	assert.Equal(t, 403, ue.Status)

	srv.Notification2.FailUpgrades(503, -1)
	res = client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: opts})
	require.Error(t, res.Err)
	assert.NotErrorIs(t, res.Err, notification2.ErrSubscriptionRejected)
	assert.Equal(t, "websocket: bad handshake", res.Err.Error(), "a 5xx keeps the error of the dialer")
	assert.True(t, res.Retryable, "a 5xx may pass on the next try")
}
