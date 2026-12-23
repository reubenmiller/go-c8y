package notification2

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ackServer is a websocket server which records what the client sends.
type ackServer struct {
	*httptest.Server
	mu       sync.Mutex
	received []string
	conns    chan *websocket.Conn
}

func newAckServer(t *testing.T) *ackServer {
	s := &ackServer{conns: make(chan *websocket.Conn, 100)}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		select {
		case s.conns <- conn:
		default:
		}
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.received = append(s.received, string(data))
			s.mu.Unlock()
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *ackServer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.received)
}

func (s *ackServer) connect(t *testing.T) *Client {
	c, err := NewClient(s.URL, nil, Subscription{Token: "t"}, ConnectionOptions{})
	require.NoError(t, err)
	require.NoError(t, c.Connect())
	return c
}

// An acknowledgement is written before SendMessageAck returns, so a Close
// straight after it does not lose it.
func TestSendMessageAck_ThenClose(t *testing.T) {
	s := newAckServer(t)
	for range 20 {
		c := s.connect(t)
		require.NoError(t, c.SendMessageAck("1"))
		require.NoError(t, c.Close())
	}
	require.Eventually(t, func() bool { return s.count() == 20 }, 3*time.Second, 10*time.Millisecond,
		"the server received %d of 20 acknowledgements", s.count())
}

// Acknowledgements while the connection drops and comes back (run with -race).
// One which cannot be written returns an error.
func TestSendMessageAck_WhileReconnecting(t *testing.T) {
	s := newAckServer(t)
	c := s.connect(t)
	defer c.Close()

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				case <-time.After(time.Millisecond):
					_ = c.SendMessageAck("1")
				}
			}
		}()
	}

	conn := <-s.conns
	require.NoError(t, conn.Close())
	require.Eventually(t, func() bool { return !c.IsConnected() }, 3*time.Second, time.Millisecond)
	assert.ErrorIs(t, c.SendMessageAck("2"), ErrNotConnected)

	// the first retry waits MinimumRetryInterval seconds
	require.Eventually(t, c.IsConnected, 20*time.Second, 10*time.Millisecond)
	require.NoError(t, c.SendMessageAck("3"))
	close(stop)
	wg.Wait()
}

func TestParseMessage_LargeAndMultiLinePayload(t *testing.T) {
	header := "id-1\n/t1/alarms/2\nCREATE\n\n"
	for name, payload := range map[string][]byte{
		"70 KB":      append(append([]byte(`{"text":"`), bytes.Repeat([]byte("a"), 70_000)...), '"', '}'),
		"1 MB":       append(append([]byte(`{"text":"`), bytes.Repeat([]byte("a"), 1<<20)...), '"', '}'),
		"multi line": []byte("{\n  \"text\": \"a\"\n\n}"),
	} {
		t.Run(name, func(t *testing.T) {
			m := parseMessage(append([]byte(header), payload...))
			assert.Equal(t, "id-1", m.Identifier)
			assert.Equal(t, "/t1/alarms/2", m.Description)
			assert.Equal(t, "CREATE", m.Action)
			require.Equal(t, len(payload), len(m.Payload))
			assert.True(t, bytes.Equal(payload, m.Payload))
		})
	}

	t.Run("CRLF and a trailing line end", func(t *testing.T) {
		m := parseMessage([]byte(strings.ReplaceAll(header, "\n", "\r\n") + "{}\r\n"))
		assert.Equal(t, "CREATE", m.Action)
		assert.Equal(t, "{}", string(m.Payload))
	})

	t.Run("no payload", func(t *testing.T) {
		assert.Nil(t, parseMessage([]byte("id-1\n/t1/alarms/2\nDELETE\n\n")).Payload)
	})
}
