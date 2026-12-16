package realtime

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errAttr returns the err attribute of the first record with the message.
func (l *recordLog) errAttr(msg string) (error, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.records {
		if r.Message != msg {
			continue
		}
		var found error
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "err" {
				found, _ = a.Value.Any().(error)
				return false
			}
			return true
		})
		return found, true
	}
	return nil, false
}

// The first connect which the server refuses returns a *ConnectError whose text
// names the status and the message once; Err is the dial error.
func TestConnectError_FirstConnectNamesStatusAndMessage(t *testing.T) {
	c, srv, _, _ := newStateClient(t, 20*time.Millisecond)
	srv.Realtime.FailUpgradesWithMessage(403, -1, "Access Denied")

	err := c.ConnectContext(context.Background())
	require.Error(t, err)
	var connErr *ConnectError
	require.ErrorAs(t, err, &connErr)
	assert.Equal(t, 403, connErr.StatusCode)
	assert.Equal(t, "Access Denied", connErr.Message)
	assert.Contains(t, connErr.Err.Error(), "bad handshake")
	assert.NotContains(t, connErr.Err.Error(), "403", "Err is the error of the dialer")

	assert.Contains(t, err.Error(), "status 403")
	assert.Contains(t, err.Error(), "Access Denied")
	assert.Equal(t, 1, strings.Count(err.Error(), "status 403"), err.Error())
	assert.Equal(t, 1, strings.Count(err.Error(), "Access Denied"), err.Error())
}

// A connection failure without an answer keeps the text of the dialer.
func TestConnectError_NoAnswerKeepsDialerText(t *testing.T) {
	err := &ConnectError{URL: "ws://localhost:1/cep/realtime", Err: errors.New("connection refused")}
	assert.Equal(t, "realtime: failed to connect to ws://localhost:1/cep/realtime: connection refused", err.Error())

	err.StatusCode = 503
	assert.Equal(t, "realtime: failed to connect to ws://localhost:1/cep/realtime: connection refused: the websocket upgrade was answered with status 503", err.Error())
}

// A rejected reconnect names the status once, and the record of a failed
// reconnect dial has the *ConnectError as its err.
func TestConnectError_ReconnectNamesStatusOnce(t *testing.T) {
	c, srv, states, logs := newStateClient(t, 20*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, c.ConnectContext(ctx))
	states.waitFor(t, StateConnected)

	// a 503 is retried and logged
	srv.Realtime.FailUpgradesWithMessage(503, 1, "Service Unavailable")
	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting, StateConnected)
	logged, ok := logs.errAttr("Failed to get advice from server")
	require.True(t, ok, "the failed reconnect dial is logged")
	var connErr *ConnectError
	require.ErrorAs(t, logged, &connErr)
	assert.Equal(t, 503, connErr.StatusCode)
	assert.Contains(t, logged.Error(), "status 503 (Service Unavailable)")

	// a 403 ends the client
	srv.Realtime.FailUpgradesWithMessage(403, -1, "Access Denied")
	srv.Realtime.DropConnections()
	states.waitFor(t, StateConnected, StateReconnecting, StateConnected, StateReconnecting, StateRejected)
	err := c.Err()
	require.ErrorIs(t, err, ErrHandshakeFailed)
	assert.Equal(t, 1, strings.Count(err.Error(), "status 403"), err.Error())
	assert.Equal(t, 1, strings.Count(err.Error(), "Access Denied"), err.Error())
}
