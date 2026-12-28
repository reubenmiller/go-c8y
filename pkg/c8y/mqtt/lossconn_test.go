package mqtt

import (
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// endedConn is a connection whose read ends, after a write which fails.
type endedConn struct {
	net.Conn
	writeErr error
	writing  chan struct{} // closed when a write began
	finish   chan struct{} // the write returns when it is closed
}

func (c *endedConn) Write([]byte) (int, error) {
	close(c.writing)
	<-c.finish
	return 0, c.writeErr
}

func (c *endedConn) Read([]byte) (int, error) { return 0, io.EOF }

func TestLossConnReportsTheFailedWrite(t *testing.T) {
	c := newConn(Service, "dev", nil)
	for name, tc := range map[string]struct {
		writeErr error
		restored bool
	}{
		"reset":           {os.NewSyscallError("write", syscall.ECONNRESET), true},
		"timeout":         {os.NewSyscallError("write", syscall.ETIMEDOUT), true},
		"orderly close":   {os.NewSyscallError("write", syscall.EPIPE), false},
		"our own close":   {net.ErrClosed, false},
		"no failed write": {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			raw := &endedConn{writeErr: &net.OpError{Op: "write", Err: tc.writeErr}, writing: make(chan struct{}), finish: make(chan struct{})}
			if tc.writeErr == nil {
				raw.writeErr = nil
			}
			conn := newLossConn(raw)
			go func() { _, _ = conn.Write([]byte("x")) }()
			<-raw.writing
			// the read ends while the write has not returned yet
			time.AfterFunc(10*time.Millisecond, func() { close(raw.finish) })
			_, err := conn.Read(make([]byte, 1))
			require.Error(t, err)
			assert.Equal(t, tc.restored, c.lossIsFinal(err) == nil, "%v", err)
		})
	}
}

// A write which blocks does not keep the end of the connection from the reader.
func TestLossConnDoesNotWaitForABlockedWrite(t *testing.T) {
	raw := &endedConn{writing: make(chan struct{}), finish: make(chan struct{})}
	defer close(raw.finish)
	conn := newLossConn(raw)
	go func() { _, _ = conn.Write([]byte("x")) }()
	<-raw.writing
	_, err := conn.Read(make([]byte, 1))
	assert.Equal(t, io.EOF, err)
}
