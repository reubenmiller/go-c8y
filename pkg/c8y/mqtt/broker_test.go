package mqtt_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/mqtt"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const adminPassword = "admin-pass"

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func newClient(t *testing.T, baseURL string, opts ...func(*api.ClientOptions)) *api.Client {
	t.Helper()
	o := api.ClientOptions{
		BaseURL: baseURL,
		Auth:    authentication.AuthOptions{Tenant: "t12345", Username: "admin", Password: adminPassword},
	}
	for _, f := range opts {
		f(&o)
	}
	client, err := api.NewClient(o)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func newFake(t *testing.T) (*fakeserver.FakeServer, *api.Client) {
	t.Helper()
	fs := fakeserver.New(t)
	return fs, newClient(t, fs.URL())
}

func brokerURL(fs *fakeserver.FakeServer, endpoint mqtt.Endpoint) string {
	if endpoint == mqtt.Service {
		return fs.MQTTServiceURL()
	}
	return fs.MQTTCoreURL()
}

func connect(t *testing.T, fs *fakeserver.FakeServer, client *api.Client, endpoint mqtt.Endpoint, clientID string, edit ...func(*mqtt.Options)) *mqtt.Conn {
	t.Helper()
	opts := mqtt.Options{Endpoint: endpoint, ClientID: clientID, URL: brokerURL(fs, endpoint)}
	for _, f := range edit {
		f(&opts)
	}
	conn, err := mqtt.Connect(testContext(t), client, opts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func publish(t *testing.T, conn *mqtt.Conn, topic, payload string) {
	t.Helper()
	require.NoError(t, conn.Publish(testContext(t), mqtt.Message{Topic: topic, Payload: []byte(payload)}))
}

// reader collects the messages of a stream.
type reader struct {
	messages chan mqtt.Message
	err      chan error
}

func read(s *stream.Stream[mqtt.Message]) *reader {
	r := &reader{messages: make(chan mqtt.Message, 100), err: make(chan error, 1)}
	go func() {
		var last error
		for m, err := range s.Items() {
			if err != nil {
				last = err
				break
			}
			r.messages <- m
		}
		r.err <- last
	}()
	return r
}

func (r *reader) next(t *testing.T) mqtt.Message {
	t.Helper()
	select {
	case m := <-r.messages:
		return m
	case err := <-r.err:
		t.Fatalf("the stream ended: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("no message")
	}
	return mqtt.Message{}
}

func (r *reader) end(t *testing.T) error {
	t.Helper()
	select {
	case err := <-r.err:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the stream did not end")
	}
	return nil
}

func subscribe(t *testing.T, conn *mqtt.Conn, topics ...string) *reader {
	t.Helper()
	s := conn.Subscribe(context.Background(), topics...)
	require.NoError(t, s.Err())
	t.Cleanup(func() { _ = s.Close() })
	return read(s)
}

func deviceID(t *testing.T, fs *fakeserver.FakeServer, externalID string) string {
	t.Helper()
	doc, ok := fs.ExternalIDs.Get("c8y_Serial:" + externalID)
	require.True(t, ok, "no device %s", externalID)
	return gjson.GetBytes(doc, "managedObject.id").String()
}

func document(t *testing.T, store *fakeserver.Store, id string) gjson.Result {
	t.Helper()
	doc, ok := store.Get(id)
	require.True(t, ok)
	return gjson.ParseBytes(doc)
}

func operation(deviceID, fragment string, value any) operations.CreateOptions {
	return operations.CreateOptions{Body: map[string]any{"deviceId": deviceID, fragment: value}}
}

func TestCoreSmartREST(t *testing.T) {
	fs, client := newFake(t)
	ctx := testContext(t)
	conn := connect(t, fs, client, mqtt.Core, "dev01")

	publish(t, conn, "s/us", "100,My device,my_Type")
	mo := deviceID(t, fs, "dev01")
	replies := subscribe(t, conn, "s/ds", "s/e")

	publish(t, conn, "s/us", "211,25.5\n400,my_Event,\"text, with a comma\"")
	assert.Equal(t, 1, len(fs.Measurements.List()))
	measurement := gjson.ParseBytes(fs.Measurements.List()[0])
	assert.Equal(t, 25.5, measurement.Get("c8y_TemperatureMeasurement.T.value").Float())
	assert.Equal(t, "text, with a comma", gjson.ParseBytes(fs.Events.List()[0]).Get("text").String())
	device := document(t, fs.ManagedObjects, mo)
	assert.Equal(t, "My device", device.Get("name").String())
	assert.Equal(t, "CONNECTED", device.Get("c8y_Connection.status").String())

	publish(t, conn, "s/us", "114,c8y_Restart,c8y_Command")
	result := client.Operations.Create(ctx, operation(mo, "c8y_Command", map[string]any{"text": "ls, -l"}))
	require.NoError(t, result.Err)
	m := replies.next(t)
	assert.Equal(t, "s/ds", m.Topic)
	assert.Equal(t, `511,dev01,"ls, -l"`, string(m.Payload))
	assert.Equal(t, 1, m.QoS)

	publish(t, conn, "s/us", "501,c8y_Command")
	assert.Equal(t, "EXECUTING", gjson.ParseBytes(fs.Operations.List()[0]).Get("status").String())
	publish(t, conn, "s/us", "503,c8y_Command,done")
	operation := gjson.ParseBytes(fs.Operations.List()[0])
	assert.Equal(t, "SUCCESSFUL", operation.Get("status").String())
	assert.Equal(t, "done", operation.Get("c8y_Command.result").String())

	require.NoError(t, conn.Close())
	assert.Eventually(t, func() bool {
		return document(t, fs.ManagedObjects, mo).Get("c8y_Connection.status").String() == "DISCONNECTED"
	}, 5*time.Second, 10*time.Millisecond)
}

func TestPendingOperationsAfterSubscribe(t *testing.T) {
	fs, client := newFake(t)
	conn := connect(t, fs, client, mqtt.Core, "dev02")
	publish(t, conn, "s/us", "100")
	mo := deviceID(t, fs, "dev02")
	require.NoError(t, client.Operations.Create(testContext(t), operation(mo, "c8y_Restart", map[string]any{})).Err)

	replies := subscribe(t, conn, "s/ds")
	assert.Equal(t, "510,dev02", string(replies.next(t).Payload))
	// 500 asks for them again
	publish(t, conn, "s/us", "500")
	assert.Equal(t, "510,dev02", string(replies.next(t).Payload))
}

func TestErrorRows(t *testing.T) {
	fs, client := newFake(t)
	conn := connect(t, fs, client, mqtt.Core, "dev03")
	publish(t, conn, "s/us", "100")
	replies := subscribe(t, conn, "s/e", "s/ds")

	cases := []struct{ row, topic, want string }{
		{"999,a", "s/e", "40,999,No static template for this message id"},
		{"100", "s/e", "41,100,Device already existing"},
		{"101", "s/e", "41,101,requires '1' value: childId"},
		{"200,a", "s/e", "41,200,requires '3' values: fragment, series, value"},
		{"211,warm", "s/e", "41,211,value is not a number"},
		{"211,NaN", "s/e", "41,211,value is not a number"},
		{`400,a,"b`, "s/e", "50,,Error of type: SuperCsvException with message: unexpected end of file while reading quoted column beginning on line 1 and ending on line 1"},
		{"506,12345678", "s/e", "50,506,Error of type: DeviceControlServiceException with message: Finding device data from database failed"},
		{"408,c8y_Command,x", "s/e", "41,408,requires '1' value: parameters"},
		{"123", "s/ds", "124,"},
		{"600", "s/ds", "601,"},
		{"602", "s/ds", "603,100,"},
		{"105", "s/ds", "106"},
	}
	for _, tc := range cases {
		publish(t, conn, "s/us", tc.row)
		m := replies.next(t)
		assert.Equal(t, tc.topic, m.Topic, tc.row)
		assert.True(t, strings.HasPrefix(string(m.Payload), tc.want), "%s: got %q", tc.row, m.Payload)
	}

	publish(t, conn, "measurement/measurements/create", "{}")
	assert.Equal(t, "50,,The fake server does not support JSON via MQTT", string(replies.next(t).Payload))
}

func TestTemplates(t *testing.T) {
	fs, client := newFake(t)
	conn := connect(t, fs, client, mqtt.Core, "dev04")
	replies := subscribe(t, conn, "s/e")
	rows := []string{
		"101,child1,Child one,my_Child", "101,child1", "102,svc1,systemd,sshd,up", "102,svc1,systemd,sshd,down",
		"104,maintenance", "110,sn,model,rev", "111,imei", "112,1,2,3,4", "113,a=1", "114,c8y_Restart",
		"115,fw,1.0,http://example.com", "116,a,1,u,b,2,u", "117,10", "117,20", "118,syslog", "119,conf", "120,typeA,http://example.com,file",
		"121,true,p1", "122,agent,1,u,m", "125", "140,a,1,apt,u", "141,b,2,apt,u", "142,a,1", "143,apt", "150,passthrough",
		"200,my_M,s,1,unit", "201,my_M,,f,a,1,u,f,b,2,", "210,-50,1", "212,90",
		"301,al,text", "301,al,text", "302,al2", "303,al3", "304,al4", "305,al,MINOR", "305,al,BAD", "307,al,frag", "306,al", "306,al",
		"400,ev,hi", "401,1,2,3,4", "402,5,6,7,8", "407,ev,frag",
		"501,c8y_Restart", "502,c8y_Restart,no", "503,c8y_Restart", "507,c8y_Restart,why", "211,1,not a time",
	}
	publish(t, conn, "s/us", strings.Join(rows, "\n"))
	publish(t, conn, "s/us/child1", "211,3")
	publish(t, conn, "t/us", "211,4")
	// Every row above is accepted: the first answer is that of the last one
	publish(t, conn, "s/us", "999")
	assert.Equal(t, "40,999,No static template for this message id", string(replies.next(t).Payload))

	device := document(t, fs.ManagedObjects, deviceID(t, fs, "dev04"))
	assert.Equal(t, "maintenance", device.Get("status").String())
	assert.Equal(t, 10.0, device.Get("c8y_RequiredAvailability.responseInterval").Float())
	assert.Equal(t, `["b"]`, device.Get("c8y_SoftwareList.#.name").Raw)
	assert.Equal(t, 5.0, device.Get("c8y_Position.lat").Float())
	assert.Equal(t, "Child one", document(t, fs.ManagedObjects, deviceID(t, fs, "dev04:child1")).Get("name").String())
	assert.Equal(t, "down", document(t, fs.ManagedObjects, deviceID(t, fs, "dev04:svc1")).Get("status").String())
	for _, raw := range fs.Alarms.List() {
		alarm := gjson.ParseBytes(raw)
		if alarm.Get("type").String() == "al" {
			assert.Equal(t, "CLEARED", alarm.Get("status").String())
			assert.Equal(t, "MINOR", alarm.Get("severity").String())
			assert.EqualValues(t, 2, alarm.Get("count").Int())
		}
	}
}

func TestService(t *testing.T) {
	fs, client := newFake(t)
	ctx := testContext(t)
	conn := connect(t, fs, client, mqtt.Service, "svc01")
	replies := subscribe(t, conn, "s/ds", "s/e")

	// The broker answers 0x10 (no matching subscribers), which is a success
	publish(t, conn, "s/us", "100")
	mo := deviceID(t, fs, "svc01")
	require.NoError(t, client.Operations.Create(ctx, operation(mo, "c8y_Restart", map[string]any{})).Err)
	assert.Equal(t, "510,svc01", string(replies.next(t).Payload))
	assert.Empty(t, document(t, fs.ManagedObjects, mo).Get("c8y_Connection.status").String())

	err := conn.Publish(ctx, mqtt.Message{Topic: "factory/line1", Payload: []byte("1")})
	require.ErrorIs(t, err, mqtt.ErrPublishRefused)
	var mqttErr *mqtt.Error
	require.ErrorAs(t, err, &mqttErr)
	assert.Equal(t, 0x87, mqttErr.Code)
	assert.NotEmpty(t, mqttErr.Hint)

	refused := conn.Subscribe(ctx, "factory/#")
	require.ErrorIs(t, refused.Err(), mqtt.ErrSubscriptionRefused)

	for _, msg := range []mqtt.Message{{Topic: "s/us", QoS: 2}, {Topic: "s/us", Retain: true}} {
		require.ErrorIs(t, conn.Publish(ctx, msg), mqtt.ErrNotSupported)
	}
	require.ErrorIs(t, conn.Publish(ctx, mqtt.Message{Topic: "s/us", Payload: bytes.Repeat([]byte("a"), 200_000)}), mqtt.ErrNotSupported)
}

func TestCoreTopicsAndLimits(t *testing.T) {
	fs, client := newFake(t)
	ctx := testContext(t)
	conn := connect(t, fs, client, mqtt.Core, "dev05")

	// No device yet: the operations topic is refused
	require.ErrorIs(t, conn.Subscribe(ctx, "s/ds").Err(), mqtt.ErrSubscriptionRefused)
	// The platform would drop an unknown topic, so it is refused at once
	require.ErrorIs(t, conn.Publish(ctx, mqtt.Message{Topic: "factory/line1", Payload: []byte("1")}), mqtt.ErrNotSupported)
	require.ErrorIs(t, conn.Subscribe(ctx, "factory/#").Err(), mqtt.ErrSubscriptionRefused)
	require.ErrorIs(t, conn.Publish(ctx, mqtt.Message{Topic: "s/us", Payload: bytes.Repeat([]byte("a"), 20_000)}), mqtt.ErrNotSupported)
	require.NoError(t, conn.Publish(ctx, mqtt.Message{Topic: "s/us", Payload: []byte("100"), QoS: mqtt.AtMostOnce}))
	require.NoError(t, conn.Publish(ctx, mqtt.Message{Topic: "s/us", Payload: []byte("211,1"), QoS: 2}))
}

func TestConcurrentPublishAndSubscribe(t *testing.T) {
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		t.Run(endpoint.String(), func(t *testing.T) {
			fs, client := newFake(t)
			conn := connect(t, fs, client, endpoint, "dev06")
			publish(t, conn, "s/us", "100")
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					for range 5 {
						s := conn.Subscribe(context.Background(), "s/ds", "s/e")
						assert.NoError(t, s.Err())
						assert.NoError(t, conn.Publish(context.Background(), mqtt.Message{Topic: "s/us", Payload: []byte("600")}))
						assert.NoError(t, s.Close())
					}
				})
			}
			wg.Wait()
		})
	}
}

func TestTwoReaders(t *testing.T) {
	fs, client := newFake(t)
	conn := connect(t, fs, client, mqtt.Core, "dev07")
	publish(t, conn, "s/us", "100")
	first, second := conn.Subscribe(context.Background(), "s/ds"), conn.Subscribe(context.Background(), "s/ds")
	a, b := read(first), read(second)
	publish(t, conn, "s/us", "600")
	assert.Equal(t, "s/ds", a.next(t).Topic)
	assert.Equal(t, "s/ds", b.next(t).Topic)

	// The topic stays subscribed for the other reader
	require.NoError(t, first.Close())
	publish(t, conn, "s/us", "600")
	assert.Equal(t, "s/ds", b.next(t).Topic)
	require.NoError(t, second.Close())
	assert.Eventually(t, func() bool {
		return len(fs.MQTT.Connections()[0].Topics) == 0
	}, 5*time.Second, 10*time.Millisecond)
}

func TestSlowReader(t *testing.T) {
	fs, client := newFake(t)
	conn := connect(t, fs, client, mqtt.Core, "dev08")
	publish(t, conn, "s/us", "100")
	s := conn.Subscribe(context.Background(), "s/ds")
	require.NoError(t, s.Err())
	defer s.Close()

	// Another stream gets every message in order
	const count = 3000
	others := conn.Subscribe(context.Background(), "s/e")
	require.NoError(t, others.Err())
	defer others.Close()
	got := make(chan int, 1)
	go func() {
		n := 0
		for m, err := range others.Items() {
			if err != nil || !strings.HasPrefix(string(m.Payload), "40,"+strconv.Itoa(5000+n)+",") {
				break
			}
			if n++; n == count {
				break
			}
		}
		got <- n
	}()
	for i := range count {
		publish(t, conn, "s/us", "600\n"+strconv.Itoa(5000+i))
	}
	select {
	case n := <-got:
		assert.Equal(t, count, n)
	case <-time.After(10 * time.Second):
		t.Fatal("the other stream did not get every message")
	}
	var last error
	for _, err := range s.Items() {
		last = err
	}
	require.ErrorIs(t, last, mqtt.ErrSlowConsumer)
	publish(t, conn, "s/us", "600")
}

type states struct {
	mu   sync.Mutex
	list []stream.State
}

func (s *states) add(state stream.State, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, state)
}

func (s *states) has(state stream.State) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.list {
		if v == state {
			return true
		}
	}
	return false
}

func (s *states) count(state stream.State) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, v := range s.list {
		if v == state {
			n++
		}
	}
	return n
}

// restored waits until the connection is back after a loss.
func (s *states) restored(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool { return s.count(stream.StateConnected) == 2 }, 15*time.Second, 10*time.Millisecond)
}

func TestSecondClientWithTheSameID(t *testing.T) {
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		t.Run(endpoint.String(), func(t *testing.T) {
			fs, client := newFake(t)
			first := connect(t, fs, client, endpoint, "dev09")
			publish(t, first, "s/us", "100")
			replies := subscribe(t, first, "s/e")
			second := connect(t, fs, client, endpoint, "dev09")

			// Core MQTT does not say why it closes the older connection
			want := mqtt.ErrConnectionLost
			if endpoint == mqtt.Service {
				want = mqtt.ErrReplaced
			}
			require.ErrorIs(t, replies.end(t), want)
			require.ErrorIs(t, first.Publish(testContext(t), mqtt.Message{Topic: "s/us", Payload: []byte("600")}), want)
			publish(t, second, "s/us", "600")
			assert.Equal(t, 2, fs.MQTT.Connects())
		})
	}
}

func TestKeepOlder(t *testing.T) {
	fs, client := newFake(t)
	first := connect(t, fs, client, mqtt.Core, "dev10")
	fs.MQTT.KeepOlder(1)
	second := connect(t, fs, client, mqtt.Core, "dev10")
	time.Sleep(700 * time.Millisecond)
	publish(t, first, "s/us", "100")
	publish(t, second, "s/us", "600")
	assert.Len(t, fs.MQTT.Connections(), 2)
}

func TestReconnect(t *testing.T) {
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		t.Run(endpoint.String(), func(t *testing.T) {
			fs, client := newFake(t)
			var seen states
			conn := connect(t, fs, client, endpoint, "dev11", func(o *mqtt.Options) { o.OnStateChange = seen.add })
			publish(t, conn, "s/us", "100")
			replies := subscribe(t, conn, "s/ds")

			assert.Equal(t, 1, fs.MQTT.Drop(endpoint.String(), "dev11", "reset"))
			seen.restored(t)
			assert.Equal(t, 2, fs.MQTT.Connects())
			publish(t, conn, "s/us", "600")
			assert.Equal(t, "s/ds", replies.next(t).Topic)
			assert.True(t, seen.has(stream.StateReconnecting))
			require.NoError(t, conn.Close())
			require.NoError(t, replies.end(t))
			assert.Eventually(t, func() bool { return seen.has(stream.StateClosed) }, 5*time.Second, 10*time.Millisecond)
		})
	}
}

func TestCloseWhileReconnecting(t *testing.T) {
	fs, client := newFake(t)
	var seen states
	conn := connect(t, fs, client, mqtt.Core, "dev12", func(o *mqtt.Options) { o.OnStateChange = seen.add })
	fs.MQTT.Refuse("core", 3, -1)
	fs.MQTT.Drop("core", "dev12", "reset")
	require.Eventually(t, func() bool { return seen.has(stream.StateReconnecting) }, 5*time.Second, 10*time.Millisecond)
	require.ErrorIs(t, conn.Publish(testContext(t), mqtt.Message{Topic: "s/us"}), mqtt.ErrConnectionLost)
	require.NoError(t, conn.Close())
	require.NoError(t, conn.Close())
	require.ErrorIs(t, conn.Publish(testContext(t), mqtt.Message{Topic: "s/us"}), mqtt.ErrClosed)
	require.ErrorIs(t, conn.Subscribe(context.Background(), "s/e").Err(), mqtt.ErrClosed)
}

func TestLoginRefused(t *testing.T) {
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		t.Run(endpoint.String(), func(t *testing.T) {
			fs, client := newFake(t)
			_, err := mqtt.Connect(testContext(t), client, mqtt.Options{
				Endpoint: endpoint, ClientID: "dev13", URL: brokerURL(fs, endpoint),
				Auth: mqtt.Password("admin", "wrong-secret"),
			})
			require.ErrorIs(t, err, mqtt.ErrNotAuthorized)
			assert.NotContains(t, err.Error(), "wrong-secret")
		})
	}
}

func TestWebsocket(t *testing.T) {
	fs, client := newFake(t)
	wsURL := "ws" + strings.TrimPrefix(fs.URL(), "http") + "/mqtt"
	conn := connect(t, fs, client, mqtt.Core, "dev14", func(o *mqtt.Options) { o.URL = wsURL })
	publish(t, conn, "s/us", "100")
	replies := subscribe(t, conn, "s/ds")
	publish(t, conn, "s/us", "600")
	assert.Equal(t, "s/ds", replies.next(t).Topic)

	// A normal close by the broker is final
	fs.MQTT.Drop("core", "dev14", "close")
	require.ErrorIs(t, replies.end(t), mqtt.ErrConnectionLost)
}

// connectProxy is an HTTP proxy which only knows CONNECT.
func connectProxy(t *testing.T, tunnels chan<- string) *url.URL {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				req, err := http.ReadRequest(reader)
				if err != nil || req.Method != http.MethodConnect {
					return
				}
				target, err := net.Dial("tcp", req.Host)
				if err != nil {
					return
				}
				defer target.Close()
				tunnels <- req.Host
				_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
				go func() { _, _ = io.Copy(target, reader) }()
				_, _ = io.Copy(conn, target)
			}()
		}
	}()
	return &url.URL{Scheme: "http", Host: l.Addr().String()}
}

func TestProxy(t *testing.T) {
	fs, _ := newFake(t)
	tunnels := make(chan string, 4)
	proxy := connectProxy(t, tunnels)
	client := newClient(t, fs.URL(), func(o *api.ClientOptions) {
		o.Transport = &http.Transport{Proxy: http.ProxyURL(proxy)}
	})
	conn := connect(t, fs, client, mqtt.Core, "dev15")
	publish(t, conn, "s/us", "100")
	assert.Equal(t, strings.TrimPrefix(fs.MQTTCoreURL(), "mqtt://"), <-tunnels)
}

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

func TestNoSecretsInLogsAndDryRun(t *testing.T) {
	fs, _ := newFake(t)
	var logs syncBuffer
	client := newClient(t, fs.URL(), func(o *api.ClientOptions) {
		o.Logger = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	})
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		conn := connect(t, fs, client, endpoint, "dev16")
		publish(t, conn, "s/us", "100")

		dry, err := mqtt.Connect(api.WithDryRun(testContext(t), true), client, mqtt.Options{Endpoint: endpoint, ClientID: "dry", URL: "mqtt://127.0.0.1:1"})
		require.NoError(t, err)
		require.NoError(t, dry.Publish(testContext(t), mqtt.Message{Topic: "s/us", Payload: []byte("211,1")}))
		require.NoError(t, dry.Close())

		connects := fs.MQTT.Connects()
		require.NoError(t, conn.Publish(api.WithDryRun(testContext(t), true), mqtt.Message{Topic: "s/us", Payload: []byte("211,1")}))
		assert.Equal(t, connects, fs.MQTT.Connects())
	}
	assert.Contains(t, logs.String(), "DRY RUN")
	assert.NotContains(t, logs.String(), adminPassword)
	assert.Empty(t, fs.Measurements.List())
}

func TestCertificate(t *testing.T) {
	fs, err := fakeserver.NewTLSServer("")
	require.NoError(t, err)
	t.Cleanup(fs.Close)
	client := newClient(t, fs.URL(), func(o *api.ClientOptions) { o.InsecureSkipVerify = true })
	ctx := testContext(t)

	keyPEM, err := certutil.MakeEllipticPrivateKeyPEM()
	require.NoError(t, err)
	key, err := certutil.ParsePrivateKeyPEM(keyPEM)
	require.NoError(t, err)
	csr, err := certutil.CreateCertificateSigningRequest(pkix.Name{CommonName: "certdev"}, key)
	require.NoError(t, err)
	enrolled := client.Devices.Enroll(ctx, "certdev", devices.EnrollOptions{CSR: csr, Register: true, RemoveRequest: true})
	require.NoError(t, enrolled.Err)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: enrolled.Data.Raw})
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)

	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		t.Run(endpoint.String(), func(t *testing.T) {
			auth := func(o *mqtt.Options) { o.Auth = mqtt.Certificate(pair) }
			conn := connect(t, fs, client, endpoint, "certdev", auth)
			publish(t, conn, "s/us", "211,1")
			if endpoint == mqtt.Service {
				// A certificate device may use any topic of the MQTT Service
				replies := subscribe(t, conn, "factory/line1")
				publish(t, conn, "factory/line1", "1")
				assert.Empty(t, replies.messages)
			}
			_, err := mqtt.Connect(ctx, client, mqtt.Options{Endpoint: endpoint, ClientID: "otherdev", URL: brokerURL(fs, endpoint), Auth: mqtt.Certificate(pair)})
			require.Error(t, err)
		})
	}

	// Core MQTT also over a websocket, with a password
	conn := connect(t, fs, client, mqtt.Core, "dev17", func(o *mqtt.Options) {
		o.URL = "wss" + strings.TrimPrefix(fs.URL(), "https") + "/mqtt"
	})
	publish(t, conn, "s/us", "100")
}

func TestOtherTenant(t *testing.T) {
	fs, err := fakeserver.NewServerWithOptions("", fakeserver.Options{Tenant: "t67890"})
	require.NoError(t, err)
	t.Cleanup(fs.Close)
	client := newClient(t, fs.URL(), func(o *api.ClientOptions) { o.Auth.Tenant = "" })
	conn := connect(t, fs, client, mqtt.Core, "dev18")
	publish(t, conn, "s/us", "100")
	assert.Equal(t, "t67890/admin", fs.MQTT.Connections()[0].Username)
}

func TestDeviceCredentialsAndRoles(t *testing.T) {
	fs, client := newFake(t)
	ctx := testContext(t)
	const password = "device-secret-1!"
	csv := "ID,CREDENTIALS,NAME,TYPE,com_cumulocity_model_Agent.active,AUTH_TYPE\ndev20," + password + ",dev20,test,true,BASIC\n"
	result := client.Devices.Registration.CreateBulk(ctx, registration.CreateBulkOptions{Reader: strings.NewReader(csv)})
	require.NoError(t, result.Err)

	// The user name gets the tenant of the client
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		conn := connect(t, fs, client, endpoint, "dev20", func(o *mqtt.Options) { o.Auth = mqtt.Password("device_dev20", password) })
		publish(t, conn, "s/us", "600")
		require.NoError(t, conn.Close())
	}

	// A user without the "Mqtt service" permission cannot use the MQTT Service
	require.NoError(t, client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{"userName": "jane", "password": password}}).Err)
	opts := mqtt.Options{Endpoint: mqtt.Service, ClientID: "jane", URL: fs.MQTTServiceURL(), Auth: mqtt.Password("t12345/jane", password)}
	_, err := mqtt.Connect(ctx, client, opts)
	require.ErrorIs(t, err, mqtt.ErrNotAuthorized)
	opts.Endpoint, opts.URL = mqtt.Core, fs.MQTTCoreURL()
	conn, err := mqtt.Connect(ctx, client, opts)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
}

func TestConnectFailures(t *testing.T) {
	fs, client := newFake(t)
	ctx := testContext(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := "mqtt://" + l.Addr().String()
	require.NoError(t, l.Close())

	cases := map[string]mqtt.Options{
		"no client id":            {URL: fs.MQTTCoreURL()},
		"unknown endpoint":        {ClientID: "a", Endpoint: 7},
		"bad url":                 {ClientID: "a", URL: "http://localhost"},
		"nobody listens":          {ClientID: "a", URL: closed},
		"no TLS at the other":     {ClientID: "a", URL: strings.Replace(fs.MQTTCoreURL(), "mqtt://", "mqtts://", 1)},
		"missing files":           {ClientID: "a", URL: "mqtts://127.0.0.1:1", Auth: mqtt.CertificateFiles("missing.pem", "missing.key")},
		"certificate without TLS": {ClientID: "a", URL: fs.MQTTCoreURL(), Auth: mqtt.Certificate(tls.Certificate{Certificate: [][]byte{{1}}})},
		"no websocket there":      {ClientID: "a", URL: "ws" + strings.TrimPrefix(fs.URL(), "http") + "/elsewhere"},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := mqtt.Connect(ctx, client, opts)
			var mqttErr *mqtt.Error
			require.ErrorAs(t, err, &mqttErr)
		})
	}
	_, err = mqtt.Connect(ctx, nil, mqtt.Options{ClientID: "a"})
	require.Error(t, err)

	token := newClient(t, fs.URL(), func(o *api.ClientOptions) { o.Auth = authentication.AuthOptions{Token: "x.y.z"} })
	_, err = mqtt.Connect(ctx, token, mqtt.Options{ClientID: "a", URL: fs.MQTTCoreURL()})
	require.ErrorIs(t, err, mqtt.ErrNoCredentials)

	conn := connect(t, fs, client, mqtt.Core, "dev21")
	for _, filters := range [][]string{nil, {"s/#/x"}} {
		require.Error(t, conn.Subscribe(ctx, filters...).Err())
	}
	for _, msg := range []mqtt.Message{{}, {Topic: "s/+"}, {Topic: "s/us", QoS: 3}} {
		require.Error(t, conn.Publish(ctx, msg))
	}
}

// A refused login while reconnecting ends the connection.
func TestReconnectRefused(t *testing.T) {
	fs, client := newFake(t)
	conn := connect(t, fs, client, mqtt.Core, "dev22")
	replies := subscribe(t, conn, "s/e")
	fs.MQTT.Refuse("core", 5, 1)
	fs.MQTT.Drop("core", "dev22", "reset")
	require.ErrorIs(t, replies.end(t), mqtt.ErrNotAuthorized)
}

// The second loss right after a reconnect is final: it may be a fight.
func TestLossRightAfterReconnect(t *testing.T) {
	fs, client := newFake(t)
	var seen states
	conn := connect(t, fs, client, mqtt.Core, "dev23", func(o *mqtt.Options) { o.OnStateChange = seen.add })
	replies := subscribe(t, conn, "s/e")
	fs.MQTT.Drop("core", "dev23", "reset")
	seen.restored(t)
	publish(t, conn, "s/us", "999")
	replies.next(t)
	fs.MQTT.Drop("core", "dev23", "reset")
	require.ErrorIs(t, replies.end(t), mqtt.ErrConnectionLost)
}

func TestControlEndpoints(t *testing.T) {
	fs, client := newFake(t)
	connect(t, fs, client, mqtt.Core, "dev24")
	do := func(method, path string) int {
		req, err := http.NewRequestWithContext(testContext(t), method, fs.URL()+"/_fake/mqtt/"+path, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		return resp.StatusCode
	}
	assert.Equal(t, http.StatusOK, do(http.MethodGet, "connections"))
	assert.Equal(t, http.StatusNoContent, do(http.MethodPost, "keepOlder?count=1"))
	assert.Equal(t, http.StatusNoContent, do(http.MethodPost, "refuse?endpoint=core&code=3&count=0"))
	assert.Equal(t, http.StatusNoContent, do(http.MethodPost, "drop?endpoint=core&clientId=other&mode=reset"))
	assert.Equal(t, http.StatusMethodNotAllowed, do(http.MethodGet, "drop"))
	assert.Equal(t, http.StatusNotFound, do(http.MethodPost, "nothing"))
	for _, bad := range []string{"drop", "drop?endpoint=core&mode=x", "refuse?endpoint=core", "keepOlder?count=x"} {
		assert.Equal(t, http.StatusBadRequest, do(http.MethodPost, bad), bad)
	}
}

// socksProxy is a SOCKS5 proxy without a login for one address form.
func socksProxy(t *testing.T, tunnels chan<- string) *url.URL {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	serve := func(conn net.Conn) {
		defer conn.Close()
		header := make([]byte, 2)
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}
		if _, err := io.CopyN(io.Discard, conn, int64(header[1])); err != nil {
			return
		}
		_, _ = conn.Write([]byte{5, 0})
		// version, CONNECT, reserved, IPv4, address and port
		request := make([]byte, 10)
		if _, err := io.ReadFull(conn, request); err != nil || request[3] != 1 {
			return
		}
		address := net.JoinHostPort(net.IP(request[4:8]).String(), strconv.Itoa(int(binary.BigEndian.Uint16(request[8:]))))
		target, err := net.Dial("tcp", address)
		if err != nil {
			return
		}
		defer target.Close()
		tunnels <- address
		_, _ = conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		go func() { _, _ = io.Copy(target, conn) }()
		_, _ = io.Copy(conn, target)
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	return &url.URL{Scheme: "socks5", Host: l.Addr().String()}
}

func TestSOCKSProxy(t *testing.T) {
	fs, _ := newFake(t)
	tunnels := make(chan string, 4)
	proxy := socksProxy(t, tunnels)
	client := newClient(t, fs.URL(), func(o *api.ClientOptions) {
		o.Transport = &http.Transport{Proxy: http.ProxyURL(proxy)}
	})
	conn := connect(t, fs, client, mqtt.Core, "dev25")
	publish(t, conn, "s/us", "100")
	assert.Equal(t, strings.TrimPrefix(fs.MQTTCoreURL(), "mqtt://"), <-tunnels)
}

// Close and a canceled Connect leave no goroutine of the connection.
func TestNoGoroutineLeft(t *testing.T) {
	fs, client := newFake(t)
	fs.MQTTCoreURL()
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer silent.Close()
	// goroutines of the two MQTT libraries and of this package
	running := func() int {
		buf := make([]byte, 1<<20)
		n := 0
		for _, stack := range strings.Split(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
			if strings.Contains(stack, "eclipse/paho") || strings.Contains(stack, "pkg/c8y/mqtt.(") {
				n++
			}
		}
		return n
	}
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		conn := connect(t, fs, client, endpoint, "dev26")
		publish(t, conn, "s/us", "100")
		stream := conn.Subscribe(context.Background(), "s/ds")
		require.NoError(t, stream.Err())
		require.NoError(t, conn.Close())

		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		opts := mqtt.Options{Endpoint: endpoint, ClientID: "dev26", URL: brokerURL(fs, endpoint)}
		_, err := mqtt.Connect(canceled, client, opts)
		require.Error(t, err)

		// refused, and a broker which never answers
		opts.Auth = mqtt.Password("admin", "wrong")
		_, err = mqtt.Connect(testContext(t), client, opts)
		require.ErrorIs(t, err, mqtt.ErrNotAuthorized)
		opts.URL = "mqtt://" + silent.Addr().String()
		short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		_, err = mqtt.Connect(short, client, opts)
		cancel()
		require.ErrorIs(t, err, context.DeadlineExceeded)
	}
	assert.Eventually(t, func() bool { return running() == 0 }, 30*time.Second, 50*time.Millisecond)
}
