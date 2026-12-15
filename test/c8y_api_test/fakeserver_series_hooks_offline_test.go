package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	notif "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of this file check the series endpoint, the token lifetime, the
// refused upgrade page, the subscription filters and the /_fake/ control
// endpoint of the fake server (openspec change fake-series-and-hooks, PR 10a).
// They run offline only.

// rawRequest sends a request to the fake server with the admin credentials.
func rawRequest(t *testing.T, srv *fakeserver.FakeServer, method, path string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL()+path, nil)
	require.NoError(t, err)
	req.SetBasicAuth("admin", "admin-pass")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, resp.Header, string(body)
}

// seriesProbeDevice stores the data of the live probe: c8y_Temperature.T values
// 20 to 24 with the unit C, one per minute from 15:11:20Z to 15:15:20Z.
func seriesProbeDevice(t *testing.T, client *api.Client, srv *fakeserver.FakeServer) string {
	t.Helper()
	id := fidelityDevice(t, client, "series-device")
	start := time.Date(2026, 12, 10, 15, 11, 20, 0, time.UTC)
	for i := 0; i < 5; i++ {
		storeMeasurement(t, srv, id, "c8y_Temperature", "T", float64(20+i), "C", start.Add(time.Duration(i)*time.Minute))
	}
	return id
}

func storeMeasurement(t *testing.T, srv *fakeserver.FakeServer, source, fragment, series string, value float64, unit string, at time.Time) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"source": map[string]any{"id": source}, "type": fragment, "time": at.UTC().Format(time.RFC3339Nano),
		fragment: map[string]any{series: map[string]any{"value": value, "unit": unit}},
	})
	require.NoError(t, err)
	srv.Measurements.Create(body, srv.URL()+"/measurement/measurements")
}

func listSeries(t *testing.T, client *api.Client, device string, opt measurements.ListSeriesOptions) map[time.Time][2]float64 {
	t.Helper()
	opt.Source = device
	opt.DateFrom = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	opt.DateTo = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	res := client.Measurements.ListSeries(context.Background(), opt)
	require.NoError(t, res.Err)
	out := map[time.Time][2]float64{}
	for at, v := range res.Data.GetValuesForSeriesByName("T") {
		out[at] = [2]float64{v.GetMin(), v.GetMax()}
	}
	return out
}

func at(minute, second int) time.Time {
	return time.Date(2026, 12, 10, 15, minute, second, 0, time.UTC)
}

func TestFakeSeries_RawValuesKeyedByTime(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := seriesProbeDevice(t, client, srv)

	res := client.Measurements.ListSeries(context.Background(), measurements.ListSeriesOptions{
		Source:   device,
		DateFrom: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		DateTo:   time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
	})
	require.NoError(t, res.Err)
	assert.JSONEq(t, `[{"name":"T","type":"c8y_Temperature","unit":"C"}]`, res.Data.Get("series").Raw)
	assert.False(t, res.Data.Get("truncated").Bool())
	values := res.Data.Get("values").Map()
	require.Len(t, values, 5)
	assert.JSONEq(t, `[{"min":20,"max":20}]`, values["2026-12-10T15:11:20.000Z"].Raw)
	assert.JSONEq(t, `[{"min":24,"max":24}]`, values["2026-12-10T15:15:20.000Z"].Raw)

	got := listSeries(t, client, device, measurements.ListSeriesOptions{})
	assert.Equal(t, map[time.Time][2]float64{
		at(11, 20): {20, 20}, at(12, 20): {21, 21}, at(13, 20): {22, 22}, at(14, 20): {23, 23}, at(15, 20): {24, 24},
	}, got)
}

func TestFakeSeries_MinuteBucketsThreeWays(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := seriesProbeDevice(t, client, srv)

	want := map[time.Time][2]float64{
		at(11, 0): {20, 20}, at(12, 0): {21, 21}, at(13, 0): {22, 22}, at(14, 0): {23, 23}, at(15, 0): {24, 24},
	}
	assert.Equal(t, want, listSeries(t, client, device, measurements.ListSeriesOptions{AggregationType: types.MeasurementAggregationTypeMinutely}))
	assert.Equal(t, want, listSeries(t, client, device, measurements.ListSeriesOptions{AggregationInterval: "1m"}))
	assert.Equal(t, want, listSeries(t, client, device, measurements.ListSeriesOptions{AggregationInterval: "60s"}))
}

func TestFakeSeries_LargerIntervals(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := seriesProbeDevice(t, client, srv)

	assert.Equal(t, map[time.Time][2]float64{at(10, 0): {20, 23}, at(15, 0): {24, 24}},
		listSeries(t, client, device, measurements.ListSeriesOptions{AggregationInterval: "5m"}))
	assert.Equal(t, map[time.Time][2]float64{at(0, 0): {20, 24}},
		listSeries(t, client, device, measurements.ListSeriesOptions{AggregationInterval: "1h"}))
}

func TestFakeSeries_IntervalWinsOverType(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := seriesProbeDevice(t, client, srv)

	got := listSeries(t, client, device, measurements.ListSeriesOptions{
		AggregationType: types.MeasurementAggregationTypeHourly, AggregationInterval: "1m",
	})
	assert.Len(t, got, 5, "1-minute buckets, not one hour")
}

func TestFakeSeries_Functions(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := seriesProbeDevice(t, client, srv)

	res := client.Measurements.ListSeries(context.Background(), measurements.ListSeriesOptions{
		Source: device, AggregationInterval: "1h",
		// The dates are set: ListSeriesOptions sends a zero time as 0001-01-01.
		DateFrom: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), DateTo: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
		AggregationFunction: []types.MeasurementAggregationFunction{types.MeasurementAggregationAvg, types.MeasurementAggregationCount},
	})
	require.NoError(t, res.Err)
	values := res.Data.Get("values").Map()
	require.Len(t, values, 1)
	assert.JSONEq(t, `[{"avg":22,"count":5}]`, values["2026-12-10T15:00:00.000Z"].Raw)

	status, _, body := rawRequest(t, srv, http.MethodGet, "/measurement/measurements/series?source="+device+"&aggregationType=MINUTELY&aggregationFunction=avg")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"values":{"2026-12-10T15:11:00.000Z":[{"avg":20}]`)

	status, _, body = rawRequest(t, srv, http.MethodGet, "/measurement/measurements/series?source="+device+"&aggregationInterval=1h&aggregationFunction=median")
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Contains(t, body, "Invalid aggregation function: median")
}

func TestFakeSeries_WrongIntervalAndType(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := seriesProbeDevice(t, client, srv)

	res := client.Measurements.ListSeries(context.Background(), measurements.ListSeriesOptions{Source: device, AggregationInterval: "MINUTELY"})
	require.Error(t, res.Err)
	assert.Equal(t, http.StatusUnprocessableEntity, res.HTTPStatus)
	assert.Contains(t, res.Err.Error(), "Invalid aggregation interval: MINUTELY")

	for _, bad := range []string{"bogus", "0m", "1000s", "05m", "5x"} {
		status, _, _ := rawRequest(t, srv, http.MethodGet, "/measurement/measurements/series?source="+device+"&aggregationInterval="+bad)
		assert.Equal(t, http.StatusUnprocessableEntity, status, bad)
	}

	status, _, body := rawRequest(t, srv, http.MethodGet, "/measurement/measurements/series?source="+device+"&aggregationType=bogus")
	assert.Equal(t, http.StatusBadRequest, status)
	assert.JSONEq(t, `{"error":"measurements/Bad Request","message":"The aggregationType param value is incorrect. Possible values: [HOURLY, DAILY, MINUTELY]","info":"https://cumulocity.com/api/core/"}`, body)
}

func TestFakeSeries_TwoSeriesInAStableOrder(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := fidelityDevice(t, client, "two-series")
	storeMeasurement(t, srv, device, "c8y_Temperature", "T", 20, "C", at(11, 20))
	storeMeasurement(t, srv, device, "c8y_Temperature", "T", 21, "C", at(12, 20))
	storeMeasurement(t, srv, device, "c8y_Humidity", "H", 55, "%", at(12, 20))

	path := "/measurement/measurements/series?source=" + device + "&series=c8y_Temperature.T&series=c8y_Humidity.H"
	_, _, first := rawRequest(t, srv, http.MethodGet, path)
	_, _, second := rawRequest(t, srv, http.MethodGet, path)
	assert.Equal(t, first, second)

	var answer struct {
		Series []struct{ Name, Type, Unit string } `json:"series"`
		Values map[string][]map[string]float64     `json:"values"`
	}
	require.NoError(t, json.Unmarshal([]byte(first), &answer))
	require.Len(t, answer.Series, 2)
	assert.Equal(t, "T", answer.Series[0].Name)
	assert.Equal(t, "H", answer.Series[1].Name)
	assert.Equal(t, "%", answer.Series[1].Unit)
	assert.Contains(t, first, `"2026-12-10T15:11:20.000Z":[{"max":20,"min":20},null]`)
	assert.Equal(t, 55.0, answer.Values["2026-12-10T15:12:20.000Z"][1]["max"])

	// Without the parameter the series are sorted by type and name.
	_, _, third := rawRequest(t, srv, http.MethodGet, "/measurement/measurements/series?source="+device)
	require.NoError(t, json.Unmarshal([]byte(third), &answer))
	assert.Equal(t, "H", answer.Series[0].Name)
}

func TestFakeSeries_Truncated(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	device := fidelityDevice(t, client, "many-values")
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 5001; i++ {
		storeMeasurement(t, srv, device, "c8y_Temperature", "T", 1, "C", start.Add(time.Duration(i)*time.Second))
	}
	_, _, body := rawRequest(t, srv, http.MethodGet, "/measurement/measurements/series?source="+device)
	var answer struct {
		Values    map[string]any `json:"values"`
		Truncated bool           `json:"truncated"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &answer))
	assert.True(t, answer.Truncated)
	assert.Len(t, answer.Values, 5000)
}

func TestFakeNotification2_TokenLifetimeFollowsTheRequest(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()

	lifetime := func(token string) time.Duration {
		parsed, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return srv.Notification2.SigningKey(), nil }, jwt.WithValidMethods([]string{"HS256"}))
		require.NoError(t, err)
		claims := parsed.Claims.(jwt.MapClaims)
		return time.Duration(claims["exp"].(float64)-claims["iat"].(float64)) * time.Second
	}

	res := client.Notification2.CreateToken(ctx, notif.CreateTokenOptions{Subscription: "lifetimeSub", ExpiresIn: time.Minute})
	require.NoError(t, res.Err)
	assert.Equal(t, time.Minute, lifetime(res.Data.Token()))

	res = client.Notification2.CreateToken(ctx, notif.CreateTokenOptions{Subscription: "lifetimeSub"})
	require.NoError(t, res.Err)
	assert.Equal(t, 1440*time.Minute, lifetime(res.Data.Token()))

	// SetTokenLifetime wins.
	srv.Notification2.SetTokenLifetime(10 * time.Second)
	res = client.Notification2.CreateToken(ctx, notif.CreateTokenOptions{Subscription: "lifetimeSub", ExpiresIn: time.Hour})
	require.NoError(t, res.Err)
	assert.Equal(t, 10*time.Second, lifetime(res.Data.Token()))
}

func TestFakeNotification2_RefusedUpgradeIsAnHTMLPage(t *testing.T) {
	testcore.SkipLive(t)
	_, srv := testcore.CreateTestClientWithFakeServer(t)

	status, header, body := rawRequest(t, srv, http.MethodGet, "/notification2/consumer/?token=invalidtoken")
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "text/html;charset=iso-8859-1", header.Get("Content-Type"))
	assert.Contains(t, body, "<title>Error 401 Failed to create producer/consumer: Exception when verifying claims of Notifications 2.0 token ending validtoken : ")
	assert.Contains(t, body, "<h2>HTTP ERROR 401 Failed to create producer/consumer:")

	status, header, body = rawRequest(t, srv, http.MethodGet, "/notification2/consumer/?token=")
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "text/html;charset=iso-8859-1", header.Get("Content-Type"))
	assert.Contains(t, body, "<title>Error 400 Invalid query params: JWT String argument cannot be null or empty.</title>")

	// An expired token is answered like an invalid one.
	now := time.Now().Unix()
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "s", "topic": "t12345/expiredSub", "iat": now - 3600, "exp": now - 600,
	}).SignedString(srv.Notification2.SigningKey())
	require.NoError(t, err)
	status, header, body = rawRequest(t, srv, http.MethodGet, "/notification2/consumer/?token="+url.QueryEscape(expired))
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "text/html;charset=iso-8859-1", header.Get("Content-Type"))
	assert.Contains(t, body, "<title>Error 401 ")
}

func rawPost(t *testing.T, srv *fakeserver.FakeServer, path, body string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL()+path, strings.NewReader(body))
	require.NoError(t, err)
	req.SetBasicAuth("admin", "admin-pass")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, resp.Header, string(out)
}

func TestFakeNotification2_TypeFilter(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()
	device := fidelityDevice(t, client, "type-filter-device")

	res := client.Notification2.Create(ctx, notif.CreateOptions{
		Context: "tenant", Subscription: "typeFilterSub",
		SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"events"}, TypeFilter: "'app_Input' or 'app_Other'"},
	})
	require.NoError(t, res.Err)
	_, items := subscribeAlarms(t, client, "typeFilterSub", "typeFilterConsumer")

	create := func(typ string) string {
		r := client.Events.Create(ctx, events.CreateOptions{Body: map[string]any{
			"source": map[string]any{"id": device}, "type": typ, "text": typ, "time": time.Now().UTC().Format(time.RFC3339Nano),
		}})
		require.NoError(t, r.Err)
		return r.Data.ID()
	}
	first, _, third := create("app_Input"), create("app_Summary"), create("app_Other")
	assert.Equal(t, first, expectNotification(t, items).id)
	assert.Equal(t, third, expectNotification(t, items).id)
	expectNoNotification(t, items)
}

func TestFakeNotification2_UnsupportedTypeFilterIsRefused(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	res := client.Notification2.Create(context.Background(), notif.CreateOptions{
		Context: "tenant", Subscription: "badFilter",
		SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"events"}, TypeFilter: "type like 'a%'"},
	})
	require.Error(t, res.Err)
	assert.Equal(t, http.StatusUnprocessableEntity, res.HTTPStatus)
}

func TestFakeNotification2_AlarmsWithChildren(t *testing.T) {
	testcore.SkipLive(t)
	client, _ := testcore.CreateTestClientWithFakeServer(t)
	ctx := context.Background()

	group := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "g", "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, group.Err)
	sub := client.ManagedObjects.ChildAssets.Create(ctx, group.Data.ID(), childassets.CreateOptions{Body: map[string]any{"name": "s", "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, sub.Err)
	device := client.ManagedObjects.ChildAssets.Create(ctx, sub.Data.ID(), childassets.CreateOptions{Body: map[string]any{"name": "d", "c8y_IsDevice": map[string]any{}}})
	require.NoError(t, device.Err)

	res := client.Notification2.Create(ctx, notif.CreateOptions{
		Context: "mo", Subscription: "childrenSub", Source: map[string]any{"id": group.Data.ID()},
		SubscriptionFilter: notif.SubscriptionFilter{APIs: []string{"alarmsWithChildren", "measurements"}},
	})
	require.NoError(t, res.Err)
	_, items := subscribeAlarms(t, client, "childrenSub", "childrenConsumer")

	storeAlarmAndMeasurement := func() string {
		m := client.Measurements.Create(ctx, measurements.CreateOptions{Body: map[string]any{
			"source": map[string]any{"id": device.Data.ID()}, "type": "c8y_T", "time": time.Now().UTC().Format(time.RFC3339Nano),
			"c8y_T": map[string]any{"T": map[string]any{"value": 1, "unit": "C"}},
		}})
		require.NoError(t, m.Err)
		return createFidelityAlarm(t, client, device.Data.ID(), "child_alarm")
	}
	alarmID := storeAlarmAndMeasurement()
	assert.Equal(t, alarmID, expectNotification(t, items).id, "the alarm of the device below the group")
	expectNoNotification(t, items) // the measurement of a descendant is not delivered
}

// The control endpoint drops and refuses websockets and fails token requests.
func TestFakeControl_RefuseANotification2Reconnect(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	rec := &stateRecorder{}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: recordedOptions(rec, "controlRefuse")})
	require.NoError(t, res.Err)
	defer res.Data.Close()
	require.NotNil(t, srv.Notification2.WaitForConnection(3*time.Second))

	status, _, _ := rawPost(t, srv, "/_fake/notification2/rejectUpgrades?status=403&count=-1&message=Access%20Denied&format=json", "")
	require.Equal(t, http.StatusNoContent, status)
	status, _, _ = rawPost(t, srv, "/_fake/notification2/drop", "")
	require.Equal(t, http.StatusNoContent, status)

	errs := drainStream(t, res.Data, reconnectWait(1))
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], notification2.ErrSubscriptionRejected)
	assert.Contains(t, errs[0].Error(), "403")
	assert.Contains(t, errs[0].Error(), "Access Denied")
}

func TestFakeControl_DropOneSubscriptionAndFailTokens(t *testing.T) {
	testcore.SkipLive(t)
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	rec := &stateRecorder{}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res := client.Notification2.SubscribeStream(ctx, notif.SubscribeStreamOptions{ClientOptions: recordedOptions(rec, "dropOne")})
	require.NoError(t, res.Err)
	defer res.Data.Close()
	conn := srv.Notification2.WaitForConnection(3 * time.Second)
	require.NotNil(t, conn)

	// Another subscription name leaves the connection alone.
	rawPost(t, srv, "/_fake/notification2/drop?subscription=other", "")
	time.Sleep(200 * time.Millisecond)
	assert.False(t, conn.Closed())

	rawPost(t, srv, "/_fake/notification2/drop?subscription=dropOne", "")
	assert.Eventually(t, conn.Closed, 2*time.Second, 10*time.Millisecond)

	// The next token request fails once, the one after succeeds.
	status, _, _ := rawPost(t, srv, "/_fake/notification2/failTokens?status=404&count=1", "")
	require.Equal(t, http.StatusNoContent, status)
	first := client.Notification2.CreateToken(ctx, notif.CreateTokenOptions{Subscription: "tokenSub"})
	require.Error(t, first.Err)
	assert.Equal(t, http.StatusNotFound, first.HTTPStatus)
	second := client.Notification2.CreateToken(ctx, notif.CreateTokenOptions{Subscription: "tokenSub"})
	require.NoError(t, second.Err)
}

func TestFakeControl_BadRequests(t *testing.T) {
	testcore.SkipLive(t)
	_, srv := testcore.CreateTestClientWithFakeServer(t)

	for path, want := range map[string]int{
		"/_fake/notification2/rejectUpgrades":                       http.StatusBadRequest, // no status
		"/_fake/notification2/rejectUpgrades?status=abc":            http.StatusBadRequest,
		"/_fake/notification2/rejectUpgrades?status=403&count=x":    http.StatusBadRequest,
		"/_fake/notification2/rejectUpgrades?status=403&format=xml": http.StatusBadRequest,
		"/_fake/notification2/failTokens?status=99":                 http.StatusBadRequest,
		"/_fake/nothing": http.StatusNotFound,
	} {
		status, _, body := rawPost(t, srv, path, "")
		assert.Equal(t, want, status, path)
		assert.Contains(t, body, "error")
	}
	status, _, _ := rawRequest(t, srv, http.MethodGet, "/_fake/realtime/drop")
	assert.Equal(t, http.StatusMethodNotAllowed, status)

	// count 0 clears a fault, and the control calls need no credentials.
	req, err := http.NewRequest(http.MethodPost, srv.URL()+"/_fake/notification2/failTokens?status=500&count=-1", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	status, _, _ = rawPost(t, srv, "/notification2/token", `{"subscription":"x"}`)
	assert.Equal(t, http.StatusInternalServerError, status)
	rawPost(t, srv, "/_fake/notification2/failTokens?status=500&count=0", "")
	status, _, _ = rawPost(t, srv, "/notification2/token", `{"subscription":"x"}`)
	assert.Equal(t, http.StatusOK, status)
}
