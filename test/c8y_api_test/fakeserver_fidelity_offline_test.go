package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	notif "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	usersgroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	userrolesgroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/rolegroups"
	userrolesusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of this file check what the fake server does like the platform
// (openspec change fake-server-fidelity). They run offline only.

func fidelityDevice(t *testing.T, client *api.Client, name string) string {
	t.Helper()
	res := client.Devices.Create(context.Background(), managedobjects.CreateOptions{Body: map[string]any{"name": name}})
	require.NoError(t, res.Err)
	return res.Data.ID()
}

type n2Item struct {
	identifier, action, description, id string
}

// collectNotifications reads the stream in the background.
func collectNotifications(stream *notif.MessageStream) <-chan n2Item {
	out := make(chan n2Item, 16)
	go func() {
		defer close(out)
		for msg, err := range stream.Items() {
			if err != nil {
				return
			}
			out <- n2Item{identifier: msg.Identifier, action: msg.Action, description: msg.Description, id: msg.Data.Get("id").String()}
		}
	}()
	return out
}

func subscribeAlarms(t *testing.T, client *api.Client, subscription, subscriber string) (*notif.MessageStream, <-chan n2Item) {
	t.Helper()
	res := client.Notification2.SubscribeStream(context.Background(), notif.SubscribeStreamOptions{ClientOptions: notif.ClientOptions{
		Consumer: subscriber,
		Options:  notif.CreateTokenOptions{Subscription: subscription, Subscriber: subscriber},
	}})
	require.NoError(t, res.Err)
	t.Cleanup(func() { _ = res.Data.Close() })
	return res.Data, collectNotifications(res.Data)
}

func createAlarmSubscription(t *testing.T, client *api.Client, name, deviceID string) {
	t.Helper()
	res := client.Notification2.Create(context.Background(), notif.CreateOptions{
		Context:            "mo",
		Subscription:       name,
		Source:             map[string]any{"id": deviceID},
		SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarms"}},
	})
	require.NoError(t, res.Err)
}

func createFidelityAlarm(t *testing.T, client *api.Client, deviceID, typ string) string {
	t.Helper()
	res := client.Alarms.Create(context.Background(), alarms.CreateOptions{Body: map[string]any{
		"source": map[string]any{"id": deviceID}, "type": typ, "severity": "MAJOR", "text": typ, "time": time.Now().UTC().Format(time.RFC3339Nano),
	}})
	require.NoError(t, res.Err)
	return res.Data.ID()
}

func expectNotification(t *testing.T, ch <-chan n2Item) n2Item {
	t.Helper()
	select {
	case m, ok := <-ch:
		require.True(t, ok, "the stream ended")
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("no notification within 5s")
		return n2Item{}
	}
}

func expectNoNotification(t *testing.T, ch <-chan n2Item) {
	t.Helper()
	select {
	case m := <-ch:
		t.Fatalf("unexpected notification %+v", m)
	case <-time.After(400 * time.Millisecond):
	}
}

func TestFakeFidelity_Notification2_AlarmReachesSubscriber(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	device := fidelityDevice(t, client, "n2-dev-12")
	createAlarmSubscription(t, client, "alarmsOfDevice", device)
	_, msgs := subscribeAlarms(t, client, "alarmsOfDevice", "alarmConsumer")

	alarmID := createFidelityAlarm(t, client, device, "ci_alarm")

	m := expectNotification(t, msgs)
	assert.Equal(t, "CREATE", m.action)
	assert.Equal(t, alarmID, m.id)
	assert.Equal(t, "/t12345/alarms/"+device, m.description)
}

func TestFakeFidelity_Notification2_AnotherSourceGetsNothing(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	device12 := fidelityDevice(t, client, "n2-dev-12")
	device13 := fidelityDevice(t, client, "n2-dev-13")
	createAlarmSubscription(t, client, "alarmsOfDevice", device12)
	_, msgs := subscribeAlarms(t, client, "alarmsOfDevice", "alarmConsumer")

	createFidelityAlarm(t, client, device13, "other")
	expectNoNotification(t, msgs)

	own := createFidelityAlarm(t, client, device12, "own")
	assert.Equal(t, own, expectNotification(t, msgs).id)
	expectNoNotification(t, msgs)
}

// One subscription name for two devices (two mo subscriptions): a consumer of
// that name gets the alarms of both, as on the platform.
func TestFakeFidelity_Notification2_OneNameForTwoSources(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	device1 := fidelityDevice(t, client, "n2-dev-1")
	device2 := fidelityDevice(t, client, "n2-dev-2")
	createAlarmSubscription(t, client, "alarmsOfFleet", device1)
	createAlarmSubscription(t, client, "alarmsOfFleet", device2)
	_, msgs := subscribeAlarms(t, client, "alarmsOfFleet", "fleetConsumer")

	first := createFidelityAlarm(t, client, device1, "first")
	assert.Equal(t, first, expectNotification(t, msgs).id)
	second := createFidelityAlarm(t, client, device2, "second")
	assert.Equal(t, second, expectNotification(t, msgs).id)
}

func TestFakeFidelity_Notification2_UnacknowledgedMessageComesAgain(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := fidelityDevice(t, client, "n2-dev")
	createAlarmSubscription(t, client, "alarmsOfDevice", device)

	stream, msgs := subscribeAlarms(t, client, "alarmsOfDevice", "alarmConsumer")
	alarmID := createFidelityAlarm(t, client, device, "ci_alarm")
	first := expectNotification(t, msgs)
	assert.Equal(t, alarmID, first.id)
	// The handler fails: no acknowledgement, and the connection is lost.
	require.NoError(t, stream.Close())
	assert.Equal(t, 1, srv.Notification2.Pending("alarmsOfDevice", "alarmConsumer"))

	// The next connection of the subscriber gets the message again.
	stream2, msgs2 := subscribeAlarms(t, client, "alarmsOfDevice", "alarmConsumer")
	again := expectNotification(t, msgs2)
	assert.Equal(t, first.identifier, again.identifier)
	assert.Equal(t, alarmID, again.id)

	// Now it is acknowledged: it is not sent a third time.
	require.NoError(t, stream2.AcknowledgeMessage(again.identifier))
	require.Eventually(t, func() bool { return srv.Notification2.Pending("alarmsOfDevice", "alarmConsumer") == 0 }, 2*time.Second, 20*time.Millisecond)
	require.NoError(t, stream2.Close())
	_, msgs3 := subscribeAlarms(t, client, "alarmsOfDevice", "alarmConsumer")
	expectNoNotification(t, msgs3)
}

func TestFakeFidelity_Notification2_TenantContextAndActions(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	device := fidelityDevice(t, client, "n2-dev")
	res := client.Notification2.Create(ctx, notif.CreateOptions{
		Context:            "tenant",
		Subscription:       "allAlarms",
		SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarms", "events"}},
	})
	require.NoError(t, res.Err)
	_, msgs := subscribeAlarms(t, client, "allAlarms", "tenantConsumer")

	alarmID := createFidelityAlarm(t, client, device, "ci_alarm")
	assert.Equal(t, n2Item{action: "CREATE", id: alarmID}, withoutTransport(expectNotification(t, msgs)))

	upd := client.Alarms.Update(ctx, alarmID, alarms.UpdateOptions{Body: map[string]any{"status": "ACKNOWLEDGED"}})
	require.NoError(t, upd.Err)
	assert.Equal(t, n2Item{action: "UPDATE", id: alarmID}, withoutTransport(expectNotification(t, msgs)))

	// Events are in the filter too: create and delete.
	ev := client.Events.Create(ctx, events.CreateOptions{Body: map[string]any{
		"source": map[string]any{"id": device}, "type": "ci_event", "text": "x", "time": time.Now().UTC().Format(time.RFC3339Nano),
	}})
	require.NoError(t, ev.Err)
	assert.Equal(t, n2Item{action: "CREATE", id: ev.Data.ID()}, withoutTransport(expectNotification(t, msgs)))
	require.NoError(t, client.Events.Delete(ctx, ev.Data.ID(), events.DeleteOptions{}).Err)
	assert.Equal(t, n2Item{action: "DELETE", id: ev.Data.ID()}, withoutTransport(expectNotification(t, msgs)))

	// A measurement is not in the filter.
	m := client.Measurements.Create(ctx, measurements.CreateOptions{Body: map[string]any{
		"source": map[string]any{"id": device}, "type": "ci_m", "time": time.Now().UTC().Format(time.RFC3339Nano),
		"c8y_T": map[string]any{"T": map[string]any{"value": 1, "unit": "C"}},
	}})
	require.NoError(t, m.Err)
	expectNoNotification(t, msgs)
}

func withoutTransport(m n2Item) n2Item {
	return n2Item{action: m.action, id: m.id}
}

func TestFakeFidelity_Notification2_DuplicateSubscription(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	device := fidelityDevice(t, client, "n2-dev")
	create := func(source string) error {
		return client.Notification2.Create(ctx, notif.CreateOptions{
			Context:            "mo",
			Subscription:       "alarmsOfDevice",
			Source:             map[string]any{"id": source},
			SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarms"}},
		}).Err
	}
	require.NoError(t, create(device))
	err := create(device)
	require.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrConflict), "got %v", err)

	list, err := client.Notification2.List(ctx, notif.ListOptions{}).Collect()
	require.NoError(t, err)
	assert.Len(t, list, 1)

	// Another source is another subscription.
	assert.NoError(t, create(fidelityDevice(t, client, "n2-dev-2")))
}

func TestFakeFidelity_Notification2_SignedToken(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	res := client.Notification2.CreateToken(ctx, notif.CreateTokenOptions{Subscription: "mySub", ExpiresIn: 30 * time.Minute})
	require.NoError(t, res.Err)
	token := res.Data.Token()

	parsed, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return srv.Notification2.SigningKey(), nil }, jwt.WithValidMethods([]string{"HS256"}))
	require.NoError(t, err)
	assert.True(t, parsed.Valid)

	// The SDK keeps a valid token (it logs "Token is invalid" for a bad one).
	renewed, err := client.Notification2.RenewToken(ctx, notif.ClientOptions{Token: token, Options: notif.CreateTokenOptions{Subscription: "mySub"}})
	require.NoError(t, err)
	assert.Equal(t, token, renewed)

	// A token of another server is rejected on the upgrade.
	other, otherSrv := testcore.CreateTestClientWithFakeServer(t)
	foreign := other.Notification2.CreateToken(ctx, notif.CreateTokenOptions{Subscription: "mySub", ExpiresIn: 30 * time.Minute})
	require.NoError(t, foreign.Err)
	require.NotEqual(t, srv.URL(), otherSrv.URL())
	wsURL := "ws" + strings.TrimPrefix(srv.URL(), "http") + "/notification2/consumer/?token="
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL+foreign.Data.Token(), nil)
	if resp != nil {
		resp.Body.Close()
	}
	if conn != nil {
		conn.Close()
	}
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	conn, resp, err = websocket.DefaultDialer.Dial(wsURL+token, nil)
	require.NoError(t, err)
	conn.Close()
	if resp != nil {
		resp.Body.Close()
	}
}

func TestFakeFidelity_SourceAssetsAndDevices(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()

	group := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "group-1", "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, group.Err)
	sub := client.ManagedObjects.ChildAssets.Create(ctx, group.Data.ID(), childassets.CreateOptions{Body: map[string]any{"name": "sub-group", "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, sub.Err)
	device := client.ManagedObjects.ChildAssets.Create(ctx, sub.Data.ID(), childassets.CreateOptions{Body: map[string]any{"name": "device-2", "c8y_IsDevice": map[string]any{}}})
	require.NoError(t, device.Err)
	stranger := fidelityDevice(t, client, "stranger")

	alarmID := createFidelityAlarm(t, client, device.Data.ID(), "ci_alarm")
	createFidelityAlarm(t, client, stranger, "ci_alarm")
	_, err := client.Events.Create(ctx, events.CreateOptions{Body: map[string]any{
		"source": map[string]any{"id": device.Data.ID()}, "type": "ci_event", "text": "x", "time": time.Now().UTC().Format(time.RFC3339Nano),
	}}).Unwrap()
	require.NoError(t, err)

	source := group.Data.ID()
	count := func(opt alarms.CountOptions) int64 {
		opt.Source = source
		res := client.Alarms.Count(ctx, opt)
		require.NoError(t, res.Err)
		return res.Data
	}
	assert.EqualValues(t, 1, count(alarms.CountOptions{WithSourceAssets: true, WithSourceDevices: true}), "all levels, both flags")
	assert.EqualValues(t, 1, count(alarms.CountOptions{WithSourceAssets: true}))
	assert.EqualValues(t, 0, count(alarms.CountOptions{}), "no flags: only the alarms of the group itself")
	assert.EqualValues(t, 0, count(alarms.CountOptions{WithSourceDevices: true}), "the device is a child asset, not a child device")

	list, err := client.Alarms.List(ctx, alarms.ListOptions{Source: source, WithSourceAssets: true, WithSourceDevices: true}).Collect()
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, alarmID, list[0].ID())

	evs, err := client.Events.List(ctx, events.ListOptions{Source: source, WithSourceAssets: true}).Collect()
	require.NoError(t, err)
	assert.Len(t, evs, 1)
	evs, err = client.Events.List(ctx, events.ListOptions{Source: source}).Collect()
	require.NoError(t, err)
	assert.Empty(t, evs)

	// Without source the flags are ignored.
	all, err := client.Alarms.List(ctx, alarms.ListOptions{Type: []string{"ci_alarm"}, WithSourceAssets: true}).Collect()
	require.NoError(t, err)
	assert.Len(t, all, 2)
}

func TestFakeFidelity_ChildReferencesCarryAName(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	group := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "group-1"}})
	require.NoError(t, group.Err)
	pump := client.ManagedObjects.ChildAssets.Create(ctx, group.Data.ID(), childassets.CreateOptions{Body: map[string]any{
		"name": "pump-1", "type": "ci_pump", "c8y_IsDevice": map[string]any{},
	}})
	require.NoError(t, pump.Err)

	items, err := client.ManagedObjects.ChildAssets.ListAll(ctx, group.Data.ID(), childassets.ListOptions{}).Collect()
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, pump.Data.ID(), items[0].ID())
	assert.Equal(t, "pump-1", items[0].Name())
	assert.Equal(t, `{"id":"`+pump.Data.ID()+`","name":"pump-1","self":"`+pump.Data.Self()+`"}`, compactJSON(t, items[0].Bytes()), "a reference: no other fragment")
}

func TestFakeFidelity_RolesOfOneUser(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	for _, name := range []string{"alice", "bob"} {
		res := client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{"userName": name, "password": "Passw0rd!x"}})
		require.NoError(t, res.Err)
	}
	roles := func(user string) []string {
		items, err := client.UserRoles.Users.ListAll(ctx, user, userrolesusers.ListOptions{}).Collect()
		require.NoError(t, err)
		var ids []string
		for _, item := range items {
			ids = append(ids, item.ID())
		}
		return ids
	}
	assert.Empty(t, roles("alice"), "a new user has no roles")

	res := client.UserRoles.Users.AssignRole(ctx, "alice", "ROLE_ALARM_READ", userrolesusers.AssignRoleOptions{})
	require.NoError(t, res.Err)
	assert.Equal(t, []string{"ROLE_ALARM_READ"}, roles("alice"))
	assert.Empty(t, roles("bob"))

	// The platform answers 201 to a role that is assigned already, and keeps one.
	dup := client.UserRoles.Users.AssignRole(ctx, "alice", "ROLE_ALARM_READ", userrolesusers.AssignRoleOptions{})
	require.NoError(t, dup.Err)
	assert.Equal(t, http.StatusCreated, dup.HTTPStatus)
	assert.Equal(t, []string{"ROLE_ALARM_READ"}, roles("alice"))

	require.NoError(t, client.UserRoles.Users.UnassignRole(ctx, "alice", "ROLE_ALARM_READ", userrolesusers.UnassignRoleOptions{}).Err)
	assert.Empty(t, roles("alice"))
	missing := client.UserRoles.Users.UnassignRole(ctx, "alice", "ROLE_ALARM_READ", userrolesusers.UnassignRoleOptions{})
	assert.True(t, api.IsNotFound(missing.Err), "got %v", missing.Err)
}

func TestFakeFidelity_GroupMembership(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	for _, name := range []string{"alice", "bob"} {
		require.NoError(t, client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{"userName": name, "password": "Passw0rd!x"}}).Err)
	}
	ops := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{"name": "ops"}})
	require.NoError(t, ops.Err)
	other := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{"name": "other"}})
	require.NoError(t, other.Err)

	require.NoError(t, client.UserGroups.Users.AssignUser(ctx, ops.Data.ID(), "alice", usersgroups.AssignUserOptions{}).Err)
	dup := client.UserGroups.Users.AssignUser(ctx, ops.Data.ID(), "alice", usersgroups.AssignUserOptions{})
	assert.True(t, errors.Is(dup.Err, api.ErrConflict), "got %v", dup.Err)

	members, err := client.UserGroups.Users.ListAll(ctx, ops.Data.ID(), usersgroups.ListOptions{}).Collect()
	require.NoError(t, err)
	require.Len(t, members, 1)
	assert.Equal(t, "alice", members[0].Username())

	groupsOf := func(user string) []string {
		items, err := client.UserGroups.ListByUser(ctx, user, usergroups.ListByUserOptions{}).Collect()
		require.NoError(t, err)
		var names []string
		for _, g := range items {
			names = append(names, g.Name())
		}
		return names
	}
	assert.Equal(t, []string{"ops"}, groupsOf("alice"))
	assert.Empty(t, groupsOf("bob"))

	// A role of a group is a role of that group only.
	require.NoError(t, client.UserRoles.Groups.AssignRole(ctx, ops.Data.ID(), "ROLE_EVENT_READ", userrolesgroups.AssignRoleOptions{}).Err)
	opsRoles, err := client.UserRoles.Groups.ListAll(ctx, ops.Data.ID(), userrolesgroups.ListOptions{}).Collect()
	require.NoError(t, err)
	assert.Len(t, opsRoles, 1)
	otherRoles, err := client.UserRoles.Groups.ListAll(ctx, other.Data.ID(), userrolesgroups.ListOptions{}).Collect()
	require.NoError(t, err)
	assert.Empty(t, otherRoles)

	require.NoError(t, client.UserGroups.Users.UnassignUser(ctx, ops.Data.ID(), "alice", usersgroups.UnassignUserOptions{}).Err)
	assert.Empty(t, groupsOf("alice"))
}

func TestFakeFidelity_MeasurementCollectionErrors(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	device := fidelityDevice(t, client, "m-dev")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	item := func(typ string) map[string]any {
		m := map[string]any{"source": map[string]any{"id": device}, "time": now, "c8y_Temperature": map[string]any{"T": map[string]any{"value": 1, "unit": "C"}}}
		if typ != "" {
			m["type"] = typ
		}
		return m
	}

	res := client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []any{item("a"), item("b"), item("")}}})
	require.Error(t, res.Err)
	var batch *core.BatchError
	require.True(t, errors.As(res.Err, &batch), "got %T: %v", res.Err, res.Err)
	assert.Equal(t, 2, batch.Index)
	assert.Equal(t, core.BatchAppliedNone, batch.Applied)
	assert.Equal(t, http.StatusUnprocessableEntity, batch.StatusCode())

	written, err := client.Measurements.List(ctx, measurements.ListOptions{Source: device}).Collect()
	require.NoError(t, err)
	assert.Empty(t, written, "nothing is written")

	// An item without a source or a time fails the same way.
	noSource := item("a")
	delete(noSource, "source")
	res = client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []any{item("a"), noSource}}})
	require.True(t, errors.As(res.Err, &batch))
	assert.Equal(t, 1, batch.Index)
	noTime := item("a")
	delete(noTime, "time")
	res = client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []any{noTime}}})
	require.True(t, errors.As(res.Err, &batch))
	assert.Equal(t, 0, batch.Index)

	// A valid collection is written.
	ok := client.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []any{item("a"), item("b")}}})
	require.NoError(t, ok.Err)
	written, err = client.Measurements.List(ctx, measurements.ListOptions{Source: device}).Collect()
	require.NoError(t, err)
	assert.Len(t, written, 2)
}

func compactJSON(t *testing.T, b []byte) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, json.Compact(&buf, b))
	return buf.String()
}
