package main

import (
	"bufio"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBinary_RealtimeSubscribeDelay starts the binary with
// --realtime-subscribe-delay and checks that a subscribe is answered late.
func TestBinary_RealtimeSubscribeDelay(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fakeserver")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	require.NoError(t, err, string(out))

	cmd := exec.Command(bin, "--realtime-subscribe-delay", "150ms")
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	line, err := bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)
	host := strings.TrimSpace(strings.TrimPrefix(line, "C8Y_HOST="))

	ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(host, "http")+"/cep/realtime", nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	defer ws.Close()
	require.NoError(t, ws.WriteJSON([]any{map[string]any{"channel": "/meta/handshake", "version": "1.0"}}))
	var reply []map[string]any
	require.NoError(t, ws.ReadJSON(&reply))
	clientID, _ := reply[0]["clientId"].(string)

	start := time.Now()
	require.NoError(t, ws.WriteJSON([]any{map[string]any{"channel": "/meta/subscribe", "clientId": clientID, "subscription": "/probe_x/1"}}))
	require.NoError(t, ws.ReadJSON(&reply))
	assert.Equal(t, "/meta/subscribe", reply[0]["channel"])
	assert.GreaterOrEqual(t, time.Since(start), 140*time.Millisecond)
}

// buildBinary builds the command into a temporary directory.
func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fakeserver")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	require.NoError(t, err, string(out))
	return bin
}

// startBinary starts the binary and returns its host.
func startBinary(t *testing.T, bin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(bin, args...)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)
	return strings.TrimSpace(strings.TrimPrefix(line, "C8Y_HOST="))
}

// TestBinary_Help checks that -help says what the fake holds.
func TestBinary_Help(t *testing.T) {
	out, err := exec.Command(buildBinary(t), "-help").CombinedOutput()
	require.NoError(t, err, string(out))
	for _, want := range []string{
		"-addr", "-tls", "-realtime-subscribe-delay", "t12345", "admin-pass", "TestDevice001", "thin-edge",
		"/_fake/realtime/drop", "/_fake/notification2/rejectUpgrades", "/_fake/notification2/failTokens", "OFFLINE_TESTING.md",
	} {
		assert.Contains(t, string(out), want)
	}
}

// post sends a POST request without a body and returns the status.
func post(t *testing.T, url string) int {
	t.Helper()
	resp, err := http.Post(url, "", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	return resp.StatusCode
}

// realtimeHandshake opens a realtime websocket and does the handshake. A
// refused upgrade returns the error with the HTTP status and body.
func realtimeHandshake(t *testing.T, host string) (ws *websocket.Conn, status int, body string, err error) {
	t.Helper()
	ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(host, "http")+"/cep/realtime", nil)
	if resp != nil {
		defer resp.Body.Close()
		status = resp.StatusCode
		if err != nil {
			b, _ := io.ReadAll(resp.Body)
			body = string(b)
		}
	}
	if err != nil {
		return nil, status, body, err
	}
	require.NoError(t, ws.WriteJSON([]any{map[string]any{"channel": "/meta/handshake", "version": "1.0"}}))
	var reply []map[string]any
	require.NoError(t, ws.ReadJSON(&reply))
	assert.Equal(t, true, reply[0]["successful"])
	return ws, status, "", nil
}

// TestBinary_ControlEndpoint drives the realtime hooks of a separate process
// over HTTP: drop the socket, refuse the next upgrade with a message.
func TestBinary_ControlEndpoint(t *testing.T) {
	host := startBinary(t, buildBinary(t))

	ws, _, _, err := realtimeHandshake(t, host)
	require.NoError(t, err)
	defer ws.Close()

	assert.Equal(t, http.StatusNoContent, post(t, host+"/_fake/realtime/drop"))
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, _, err = ws.ReadMessage()
	require.Error(t, err, "the server closed the socket")

	// The server keeps listening: a new connection works.
	again, _, _, err := realtimeHandshake(t, host)
	require.NoError(t, err)
	again.Close()

	assert.Equal(t, http.StatusNoContent, post(t, host+"/_fake/realtime/rejectUpgrades?status=403&count=1&message=Access%20Denied"))
	_, status, body, err := realtimeHandshake(t, host)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Contains(t, body, "Access Denied")

	// count 1: the next upgrade works.
	ok, _, _, err := realtimeHandshake(t, host)
	require.NoError(t, err)
	ok.Close()

	assert.Equal(t, http.StatusBadRequest, post(t, host+"/_fake/realtime/rejectUpgrades"))
	assert.Equal(t, http.StatusNotFound, post(t, host+"/_fake/nothing"))
}
