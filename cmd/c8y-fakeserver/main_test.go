package main

import (
	"bufio"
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
