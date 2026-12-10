package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	notif "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/currenttenant"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/microservice"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stateRecorder collects the states which a client reports.
type stateRecorder struct {
	mu     sync.Mutex
	states []notification2.State
	errs   []error
}

func (r *stateRecorder) record(state notification2.State, err error) {
	r.mu.Lock()
	r.states = append(r.states, state)
	r.errs = append(r.errs, err)
	r.mu.Unlock()
}

func (r *stateRecorder) snapshot() []notification2.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]notification2.State(nil), r.states...)
}

func (r *stateRecorder) errOf(state notification2.State) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, s := range r.states {
		if s == state {
			return r.errs[i]
		}
	}
	return nil
}

func (r *stateRecorder) has(states ...notification2.State) func() bool {
	return func() bool {
		got := r.snapshot()
		if len(got) < len(states) {
			return false
		}
		for i, s := range states {
			if got[i] != s {
				return false
			}
		}
		return true
	}
}

func recordedOptions(rec *stateRecorder, name string) notif.ClientOptions {
	return notif.ClientOptions{
		Consumer:          name + "Consumer",
		Options:           notif.CreateTokenOptions{Subscription: name},
		ConnectionOptions: notification2.ConnectionOptions{OnStateChange: rec.record},
	}
}

// The old and the new name of the terminal errors are the same values.
func TestNotification2Offline_ErrorsReachableFromServicePackage(t *testing.T) {
	assert.Same(t, notification2.ErrSubscriptionRejected, notif.ErrSubscriptionRejected)
	assert.Same(t, notification2.ErrClientClosed, notif.ErrClientClosed)
	var c *notif.Client
	assert.IsType(t, (*notification2.Client)(nil), c)
}

// The state is connected, reconnecting (with the cause), connected after a
// dropped websocket.
func TestNotification2Offline_StateDropAndReconnect(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	rec := &stateRecorder{}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: recordedOptions(rec, "stateDrop")})
	require.NoError(t, res.Err)
	defer res.Data.Close()

	conn := srv.Notification2.WaitForConnection(3 * time.Second)
	require.NotNil(t, conn)
	require.Eventually(t, rec.has(notification2.StateConnected), time.Second, 10*time.Millisecond)
	conn.Close()
	require.Eventually(t, rec.has(notification2.StateConnected, notification2.StateReconnecting, notification2.StateConnected), reconnectWait(1), 50*time.Millisecond)
	assert.Error(t, rec.errOf(notification2.StateReconnecting), "the cause is reported")
}

// A rejected subscription reports reconnecting and then rejected, and the
// stream ends with an error that matches both names. StateRejected is
// delivered before the stream ends, even with a slow callback.
func TestNotification2Offline_StateRejected(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	rec := &stateRecorder{}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	opts := recordedOptions(rec, "stateRejected")
	opts.ConnectionOptions.OnStateChange = func(state notification2.State, err error) {
		if state == notification2.StateRejected {
			time.Sleep(200 * time.Millisecond)
		}
		rec.record(state, err)
	}
	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: opts})
	require.NoError(t, res.Err)
	defer res.Data.Close()
	conn := srv.Notification2.WaitForConnection(3 * time.Second)
	require.NotNil(t, conn)

	srv.Notification2.FailUpgrades(http.StatusForbidden, -1)
	conn.Close()
	errs := drainStream(t, res.Data, reconnectWait(1))
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], notif.ErrSubscriptionRejected)
	assert.ErrorIs(t, errs[0], notification2.ErrSubscriptionRejected)

	assert.True(t, rec.has(notification2.StateConnected, notification2.StateReconnecting, notification2.StateRejected)(), "reported before the stream ended, got %v", rec.snapshot())
	assert.ErrorIs(t, rec.errOf(notification2.StateRejected), notif.ErrSubscriptionRejected)
}

// Close while the client waits to reconnect reports closed. Run it with -race.
func TestNotification2Offline_CloseDuringReconnect(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	_ = client.Tenants.Current.Get(context.Background(), currenttenant.GetOptions{})
	baseline := runtime.NumGoroutine()
	rec := &stateRecorder{}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	nc, err := client.Notification2.CreateClient(ctx, recordedOptions(rec, "closeReconnect"))
	require.NoError(t, err)
	require.NoError(t, nc.ConnectContext(ctx))
	conn := srv.Notification2.WaitForConnection(3 * time.Second)
	require.NotNil(t, conn)

	conn.Close()
	require.Eventually(t, rec.has(notification2.StateConnected, notification2.StateReconnecting), 3*time.Second, 5*time.Millisecond)
	require.NoError(t, nc.Close())
	require.Eventually(t, rec.has(notification2.StateConnected, notification2.StateReconnecting, notification2.StateClosed), time.Second, 5*time.Millisecond)
	assert.NoError(t, nc.Close(), "Close twice reports once")
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, []notification2.State{notification2.StateConnected, notification2.StateReconnecting, notification2.StateClosed}, rec.snapshot())
	assertNoLeak(t, baseline)
}

// A callback which calls Close does not deadlock, and a slow callback does not
// lose a message which the client already read.
func TestNotification2Offline_CallbackMayCloseAndMayBeSlow(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var nc *notification2.Client
	closed := make(chan struct{})
	opts := notif.ClientOptions{
		Consumer: "cbConsumer",
		Options:  notif.CreateTokenOptions{Subscription: "cb"},
		ConnectionOptions: notification2.ConnectionOptions{OnStateChange: func(state notification2.State, _ error) {
			switch state {
			case notification2.StateConnected:
				time.Sleep(100 * time.Millisecond)
				_ = nc.Close()
			case notification2.StateClosed:
				close(closed)
			}
		}},
	}
	var err error
	nc, err = client.Notification2.CreateClient(ctx, opts)
	require.NoError(t, err)
	require.NoError(t, nc.ConnectContext(ctx))
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the callback which calls Close deadlocked")
	}
}

func storeID(doc json.RawMessage) string {
	var v struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(doc, &v)
	return v.ID
}

// The helper creates the subscription, delivers an alarm, and does not fail on
// the existing subscription of a second run.
func TestNotification2Offline_HelperCreatesSubscription(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ms := &microservice.Microservice{Client: client}
	ms.SetServiceUsers([]model.ServiceUser{{Tenant: "t12345", Username: "service_app", Password: "pw"}})
	device := fidelityDevice(t, client, "helper-create-dev")

	opts := microservice.NotificationOptions{
		ClientOptions: notif.ClientOptions{Consumer: "helperConsumer"},
		Subscription: &notif.CreateOptions{
			Context:            "tenant",
			Subscription:       "alarmsOfTenant",
			SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarms"}},
		},
	}

	run := func(typ string) {
		ctx, cancel := context.WithCancel(context.Background())
		got := make(chan string, 4)
		done := make(chan error, 1)
		go func() {
			done <- ms.SubscribeNotifications(ctx, "t12345", opts, func(_ context.Context, msg microservice.NotificationMessage) error {
				got <- msg.Data.Get("type").String()
				return nil
			})
		}()
		conn := srv.Notification2.WaitForConnection(3 * time.Second)
		require.NotNil(t, conn)
		time.Sleep(400 * time.Millisecond) // the fake attaches the consumer shortly after the upgrade
		createFidelityAlarm(t, client, device, typ)
		select {
		case v := <-got:
			assert.Equal(t, typ, v)
		case <-time.After(5 * time.Second):
			t.Fatal("no alarm delivered")
		}
		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(3 * time.Second):
			t.Fatal("SubscribeNotifications did not return after cancellation")
		}
	}
	run("first")
	assert.Equal(t, 1, len(srv.Notification2Subscriptions.List()), "one subscription")
	run("second") // the subscription exists: 409 is ignored
	assert.Equal(t, 1, len(srv.Notification2Subscriptions.List()))
}

// Without a Subscription option a rejected subscription ends the call with an
// error that wraps ErrSubscriptionRejected, and the state callback got
// StateRejected.
func TestNotification2Offline_HelperRejectedWithoutSubscription(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	_ = client.Tenants.Current.Get(context.Background(), currenttenant.GetOptions{})
	baseline := runtime.NumGoroutine()
	ms := &microservice.Microservice{Client: client}
	ms.SetServiceUsers([]model.ServiceUser{{Tenant: "t12345", Username: "service_app", Password: "pw"}})

	var mu sync.Mutex
	var states []notif.State
	opts := microservice.NotificationOptions{
		ClientOptions: notif.ClientOptions{Consumer: "rejConsumer", Options: notif.CreateTokenOptions{Subscription: "rejSub"}},
		OnStateChange: func(tenant string, state notif.State, _ error) {
			assert.Equal(t, "t12345", tenant)
			if state == notif.StateRejected {
				time.Sleep(200 * time.Millisecond) // a slow callback is still called once
			}
			mu.Lock()
			states = append(states, state)
			mu.Unlock()
		},
	}
	done := make(chan error, 1)
	go func() {
		done <- ms.SubscribeNotifications(context.Background(), "t12345", opts, func(context.Context, microservice.NotificationMessage) error { return nil })
	}()
	conn := srv.Notification2.WaitForConnection(3 * time.Second)
	require.NotNil(t, conn)
	srv.Notification2.FailUpgrades(http.StatusForbidden, -1)
	conn.Close()

	select {
	case err := <-done:
		require.Error(t, err)
		assert.True(t, errors.Is(err, notif.ErrSubscriptionRejected), "got %v", err)
		assert.Contains(t, err.Error(), "403")
		assert.Contains(t, err.Error(), "injected upgrade failure", "the message of the platform")
	case <-time.After(reconnectWait(1)):
		t.Fatal("SubscribeNotifications did not return after the rejection")
	}
	mu.Lock()
	assert.Contains(t, states, notif.StateRejected)
	assert.Equal(t, 1, countState(states, notif.StateRejected), "reported once")
	mu.Unlock()
	assertNoLeak(t, baseline)
}

func countState(states []notif.State, want notif.State) int {
	n := 0
	for _, s := range states {
		if s == want {
			n++
		}
	}
	return n
}

// A token request which fails with 404 (the subscription is gone) ends the
// call too.
func TestNotification2Offline_HelperTokenNotFound(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ms := &microservice.Microservice{Client: client}
	ms.SetServiceUsers([]model.ServiceUser{{Tenant: "t12345", Username: "service_app", Password: "pw"}})
	srv.Notification2.FailTokens(http.StatusNotFound, -1)

	var rejected bool
	err := ms.SubscribeNotifications(context.Background(), "t12345", microservice.NotificationOptions{
		ClientOptions: notif.ClientOptions{Options: notif.CreateTokenOptions{Subscription: "gone"}},
		OnStateChange: func(_ string, state notification2.State, _ error) {
			rejected = rejected || state == notification2.StateRejected
		},
	}, func(context.Context, microservice.NotificationMessage) error { return nil })
	require.Error(t, err)
	assert.ErrorIs(t, err, notif.ErrSubscriptionRejected)
	assert.True(t, rejected)
}

// With a Subscription option the helper creates the subscription again after a
// rejection, reconnects and delivers the next alarm.
func TestNotification2Offline_HelperRecreatesSubscription(t *testing.T) {
	if !testcore.IsOffline() {
		t.Skip("offline-only test")
	}
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ms := &microservice.Microservice{Client: client}
	ms.SetServiceUsers([]model.ServiceUser{{Tenant: "t12345", Username: "service_app", Password: "pw"}})
	device := fidelityDevice(t, client, "helper-recreate-dev")

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	got := make(chan string, 4)
	done := make(chan error, 1)
	go func() {
		done <- ms.SubscribeNotifications(ctx, "t12345", microservice.NotificationOptions{
			ClientOptions: notif.ClientOptions{Consumer: "recreateConsumer"},
			Subscription: &notif.CreateOptions{
				Context:            "tenant",
				Subscription:       "recreateSub",
				SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarms"}},
			},
		}, func(_ context.Context, msg microservice.NotificationMessage) error {
			got <- msg.Data.Get("type").String()
			return nil
		})
	}()
	conn := srv.Notification2.WaitForConnection(3 * time.Second)
	require.NotNil(t, conn)

	// The platform deletes the subscription and refuses the consumer once.
	for _, sub := range srv.Notification2Subscriptions.List() {
		srv.Notification2Subscriptions.Delete(storeID(sub))
	}
	srv.Notification2.FailUpgrades(http.StatusForbidden, 1)
	conn.Close()

	reconnected := srv.Notification2.WaitForConnection(reconnectWait(1) + 5*time.Second)
	require.NotNil(t, reconnected, "the helper reconnects")
	assert.Equal(t, 1, len(srv.Notification2Subscriptions.List()), "the subscription is created again")
	time.Sleep(400 * time.Millisecond)
	createFidelityAlarm(t, client, device, "afterRecreate")
	select {
	case v := <-got:
		assert.Equal(t, "afterRecreate", v)
	case <-time.After(5 * time.Second):
		t.Fatal("no alarm delivered after the subscription was created again")
	}
	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("SubscribeNotifications did not return after cancellation")
	}
}

// HealthHandler: no checks answers UP; a failing check answers 503 with the
// details.
func TestMicroserviceHealthHandler_Checks(t *testing.T) {
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ms := &microservice.Microservice{Client: client}

	get := func() (int, string) {
		rec := httptest.NewRecorder()
		ms.HealthHandler(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		return rec.Code, rec.Body.String()
	}
	code, body := get()
	assert.Equal(t, http.StatusOK, code)
	assert.JSONEq(t, `{"status":"UP"}`, body)

	var failing error
	ms.AddHealthCheck("ok", func(context.Context) error { return nil })
	ms.AddHealthCheck("notifications", func(context.Context) error { return failing })
	code, body = get()
	assert.Equal(t, http.StatusOK, code)
	assert.JSONEq(t, `{"status":"UP"}`, body)

	failing = errors.New("subscription rejected")
	code, body = get()
	assert.Equal(t, http.StatusServiceUnavailable, code)
	assert.JSONEq(t, `{"status":"DOWN","details":{"notifications":"subscription rejected"}}`, body)
}
