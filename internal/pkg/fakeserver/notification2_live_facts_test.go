package fakeserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of this file follow the live check L1 (run 50282116952): see
// docs/maintainers/FAKESERVER_COVERAGE.md.

func notification2ConsumerURL(fs *FakeServer, token string) string {
	return "ws" + strings.TrimPrefix(fs.URL(), "http") + "/notification2/consumer/?token=" + token
}

func notification2Token(t *testing.T, fs *FakeServer, subscription string) string {
	t.Helper()
	status, body := doRequest(t, fs, "POST", "/notification2/token",
		`{"subscriber":"l1sub","subscription":"`+subscription+`","expiresInMinutes":1}`, jsonAccept)
	require.Equal(t, http.StatusOK, status, body)
	var resp struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &resp))
	return resp.Token
}

// A deleted subscription does not close its consumer: the socket stays open
// and silent. A token request for the deleted name still answers 200, and the
// old token still upgrades once the first consumer is gone (L1 fact 3).
func TestNotification2_DeletedSubscriptionKeepsConsumerOpenAndSilent(t *testing.T) {
	fs := New(t)
	device := postJSON(t, fs, "/inventory/managedObjects", `{"name":"d","c8y_IsDevice":{}}`)
	subID := postJSON(t, fs, "/notification2/subscriptions",
		`{"context":"mo","subscription":"delsub","source":{"id":"`+device+`"},"subscriptionFilter":{"apis":["alarms"]}}`)
	token := notification2Token(t, fs, "delsub")

	ws, resp, err := websocket.DefaultDialer.Dial(notification2ConsumerURL(fs, token), nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	defer ws.Close()

	alarm := `{"type":"c8y_A","text":"a","severity":"MINOR","time":"2026-12-18T11:00:00.000Z","source":{"id":"` + device + `"}}`
	postJSON(t, fs, "/alarm/alarms", alarm)
	require.NoError(t, ws.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, raw, err := ws.ReadMessage()
	require.NoError(t, err)
	lines := strings.SplitN(string(raw), "\n", 4)
	require.Len(t, lines, 4)
	assert.Equal(t, "/t12345/alarms/"+device, lines[1])
	assert.Equal(t, "CREATE", lines[2])

	status, _ := doRequest(t, fs, "DELETE", "/notification2/subscriptions/"+subID, "", jsonAccept)
	require.Equal(t, http.StatusNoContent, status)

	// nothing more is delivered, and the socket is not closed
	postJSON(t, fs, "/alarm/alarms", alarm)
	require.NoError(t, ws.SetReadDeadline(time.Now().Add(400*time.Millisecond)))
	_, _, err = ws.ReadMessage()
	var netErr interface{ Timeout() bool }
	require.ErrorAs(t, err, &netErr, "a read error other than a timeout means the socket was closed: %v", err)
	assert.True(t, netErr.Timeout())
	first := fs.Notification2.Connections()[0]
	assert.False(t, first.Closed())

	// the token request of the deleted name answers 200
	_ = notification2Token(t, fs, "delsub")

	// the old token upgrades after the first consumer is gone
	_ = ws.Close()
	require.Eventually(t, first.Closed, 3*time.Second, 20*time.Millisecond)
	ws2, resp2, err := websocket.DefaultDialer.Dial(notification2ConsumerURL(fs, token), nil)
	require.NoError(t, err)
	_ = resp2.Body.Close()
	_ = ws2.Close()
}

// An expired token is refused at the upgrade with the 401 page, without clock
// skew; a socket which is open at its expiry stays open (L1 fact 4).
func TestNotification2_ExpiredTokenIsRefusedOnConnect(t *testing.T) {
	fs := New(t)
	now := time.Now()
	expired := fs.Notification2.signToken(jwt.MapClaims{
		"sub": "l1sub", "topic": defaultTenant + "/expsub",
		"iat": now.Add(-time.Minute).Unix(), "exp": now.Add(-time.Second).Unix(),
	})
	_, resp, err := websocket.DefaultDialer.Dial(notification2ConsumerURL(fs, expired), nil)
	require.Error(t, err)
	require.NotNil(t, resp)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")
	assert.Contains(t, string(body), "JWT expired at ")
	assert.Contains(t, string(body), "Allowed clock skew: 0 milliseconds.")
	assert.Contains(t, string(body), "Notifications 2.0 token ending "+expired[len(expired)-10:]+" (public key SHA256 signature: ")
	assert.Regexp(t, `<title>Error 401 Failed to create producer/consumer: Exception when verifying claims of Notifications 2.0 token ending \S{10} \(public key SHA256 signature: [0-9a-f]{64}\): JWT expired at \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\. Current time: \S+, a difference of \d+ milliseconds\. Allowed clock skew: 0 milliseconds\.</title>`, string(body))

	// a token which is still valid connects, and stays connected past its exp
	short := fs.Notification2.signToken(jwt.MapClaims{
		"sub": "l1sub", "topic": defaultTenant + "/expsub",
		"iat": now.Unix(), "exp": now.Add(time.Second).Unix(),
	})
	ws, resp, err := websocket.DefaultDialer.Dial(notification2ConsumerURL(fs, short), nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	defer ws.Close()
	time.Sleep(1300 * time.Millisecond)
	assert.False(t, fs.Notification2.Connections()[0].Closed(), "an open socket is not closed at the expiry")
}
