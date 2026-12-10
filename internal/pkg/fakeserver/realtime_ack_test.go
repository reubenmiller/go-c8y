package fakeserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bayeuxClient is a minimal Bayeux client for the tests of the fake.
type bayeuxClient struct {
	t  *testing.T
	ws *websocket.Conn
	id string
}

func dialBayeux(t *testing.T, fs *FakeServer) *bayeuxClient {
	t.Helper()
	url := "ws" + strings.TrimPrefix(fs.URL(), "http") + "/cep/realtime"
	ws, resp, err := websocket.DefaultDialer.Dial(url, nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	t.Cleanup(func() { _ = ws.Close() })
	c := &bayeuxClient{t: t, ws: ws}
	c.send(map[string]any{"channel": "/meta/handshake", "version": "1.0", "supportedConnectionTypes": []string{"websocket"}})
	reply := c.read()
	require.Equal(t, "/meta/handshake", reply[0].Channel)
	c.id = reply[0].ClientID
	return c
}

func (c *bayeuxClient) send(msg map[string]any) {
	c.t.Helper()
	if c.id != "" {
		msg["clientId"] = c.id
	}
	require.NoError(c.t, c.ws.WriteJSON([]any{msg}))
}

func (c *bayeuxClient) read() []realtimeBayeuxMessage {
	c.t.Helper()
	require.NoError(c.t, c.ws.SetReadDeadline(time.Now().Add(5*time.Second)))
	var batch []realtimeBayeuxMessage
	require.NoError(c.t, c.ws.ReadJSON(&batch))
	return batch
}

// subscribe sends a subscribe and returns the answer and the time it took.
func (c *bayeuxClient) subscribe(channel string) (realtimeBayeuxMessage, time.Duration) {
	c.t.Helper()
	start := time.Now()
	c.send(map[string]any{"channel": "/meta/subscribe", "subscription": channel})
	for {
		for _, m := range c.read() {
			if m.Channel == "/meta/subscribe" {
				return m, time.Since(start)
			}
		}
	}
}

func createObject(t *testing.T, fs *FakeServer, id string) {
	t.Helper()
	fs.ManagedObjects.CreateWithID(id, json.RawMessage(`{"id":"`+id+`","name":"x"}`))
}

func createOperation(t *testing.T, fs *FakeServer, deviceID string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, fs.URL()+"/devicecontrol/operations",
		strings.NewReader(`{"deviceId":"`+deviceID+`","c8y_Restart":{}}`))
	require.NoError(t, err)
	req.SetBasicAuth("t12345/admin", "admin-pass")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Less(t, resp.StatusCode, 300)
}

func TestRealtime_SubscribeDelay(t *testing.T) {
	fs := New(t)
	createObject(t, fs, "4711")
	fs.Realtime.SetSubscribeDelay(150 * time.Millisecond)
	c := dialBayeux(t, fs)

	c.send(map[string]any{"channel": "/meta/subscribe", "subscription": "/operations/4711"})
	start := time.Now()
	// During the delay the channel is not active: this operation is lost.
	time.Sleep(50 * time.Millisecond)
	createOperation(t, fs, "4711")

	var answered time.Duration
	for answered == 0 {
		for _, m := range c.read() {
			require.NotEqual(t, "/operations/4711", m.Channel, "published during the delay")
			if m.Channel == "/meta/subscribe" {
				require.NotNil(t, m.Successful)
				assert.True(t, *m.Successful)
				answered = time.Since(start)
			}
		}
	}
	assert.GreaterOrEqual(t, answered, 140*time.Millisecond)

	createOperation(t, fs, "4711")
	for _, m := range c.read() {
		assert.Equal(t, "/operations/4711", m.Channel)
	}
}

func TestRealtime_NoDelayAnswersAtOnce(t *testing.T) {
	fs := New(t)
	createObject(t, fs, "4711")
	c := dialBayeux(t, fs)
	m, took := c.subscribe("/operations/4711")
	assert.True(t, *m.Successful)
	assert.Less(t, took, 100*time.Millisecond)
	assert.Equal(t, []string{"/operations/4711"}, fs.Realtime.Connections()[0].Subscriptions())
}

func TestRealtime_RejectSubscriptions(t *testing.T) {
	fs := New(t)
	createObject(t, fs, "4711")
	c := dialBayeux(t, fs)

	for _, kind := range []string{"alarms", "alarmsWithChildren", "events", "managedobjects", "measurements", "operations"} {
		for _, id := range []string{"999999999999", "not-an-id"} {
			m, _ := c.subscribe("/" + kind + "/" + id)
			require.NotNil(t, m.Successful, kind+id)
			assert.False(t, *m.Successful, "/%s/%s", kind, id)
			assert.Empty(t, m.Error)
		}
		for _, id := range []string{"*", "4711"} {
			m, _ := c.subscribe("/" + kind + "/" + id)
			assert.True(t, *m.Successful, "/%s/%s", kind, id)
		}
	}
	m, _ := c.subscribe("/probe_nosuchchannel/1")
	assert.True(t, *m.Successful)

	// A rejected channel is not active.
	assert.NotContains(t, fs.Realtime.Connections()[0].Subscriptions(), "/operations/999999999999")
}

func TestRealtime_RejectSubscriptionsOff(t *testing.T) {
	fs := New(t)
	fs.Realtime.RejectSubscriptions(false)
	c := dialBayeux(t, fs)
	m, _ := c.subscribe("/operations/999999999999")
	assert.True(t, *m.Successful)
}

// TestRealtime_SubscribeDelayRejection checks that a rejection is answered
// after the delay too.
func TestRealtime_SubscribeDelayRejection(t *testing.T) {
	fs := New(t)
	fs.Realtime.SetSubscribeDelay(150 * time.Millisecond)
	c := dialBayeux(t, fs)
	m, took := c.subscribe("/operations/999999999999")
	require.NotNil(t, m.Successful)
	assert.False(t, *m.Successful)
	assert.GreaterOrEqual(t, took, 140*time.Millisecond)
	assert.Empty(t, fs.Realtime.Connections()[0].Subscriptions())
}

// TestRealtime_UnsubscribeDuringDelay checks that an unsubscribe sent while
// the subscribe answer is pending keeps the channel inactive: the delayed
// answer must not activate it again.
func TestRealtime_UnsubscribeDuringDelay(t *testing.T) {
	fs := New(t)
	createObject(t, fs, "4711")
	fs.Realtime.SetSubscribeDelay(150 * time.Millisecond)
	c := dialBayeux(t, fs)

	c.send(map[string]any{"channel": "/meta/subscribe", "subscription": "/operations/4711"})
	c.send(map[string]any{"channel": "/meta/unsubscribe", "subscription": "/operations/4711"})
	for answered := false; !answered; {
		for _, m := range c.read() {
			if m.Channel == "/meta/subscribe" {
				answered = true
			}
		}
	}
	assert.Empty(t, fs.Realtime.Connections()[0].Subscriptions())

	// A new subscribe after the unsubscribe activates the channel again.
	m, _ := c.subscribe("/operations/4711")
	require.NotNil(t, m.Successful)
	assert.True(t, *m.Successful)
	assert.Equal(t, []string{"/operations/4711"}, fs.Realtime.Connections()[0].Subscriptions())
}

func TestRealtime_FailUpgrades(t *testing.T) {
	fs := New(t)
	fs.Realtime.FailUpgrades(http.StatusForbidden, 1)
	url := "ws" + strings.TrimPrefix(fs.URL(), "http") + "/cep/realtime"

	_, resp, err := websocket.DefaultDialer.Dial(url, nil)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Contains(t, string(body), "injected upgrade failure")

	// only the next upgrade failed
	ws, resp, err := websocket.DefaultDialer.Dial(url, nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	_ = ws.Close()
}
