package mqtt

import (
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"time"
)

// lossConn keeps the reason of a lost connection for the reader.
//
// Linux reports a network failure, such as a reset, only to the first call which
// meets it. When this is a write, the read gets io.EOF, which looks as if the
// platform had closed the connection on purpose, and that ends a [Conn] for
// good instead of restoring it.
type lossConn struct {
	net.Conn
	// write is held during a write. It guards failed.
	write  chan struct{}
	failed error
}

func newLossConn(conn net.Conn) *lossConn {
	return &lossConn{Conn: conn, write: make(chan struct{}, 1)}
}

// Write implements the method of the interface.
func (c *lossConn) Write(p []byte) (int, error) {
	c.write <- struct{}{}
	defer func() { <-c.write }()
	n, err := c.Conn.Write(p)
	// A closed pipe is what a write meets after an orderly close, and says
	// nothing about the reason. The other one is our own Close.
	if err != nil && c.failed == nil && !errors.Is(err, syscall.EPIPE) && !errors.Is(err, net.ErrClosed) {
		c.failed = err
	}
	return n, err
}

// Read implements the method of the interface.
func (c *lossConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if !errors.Is(err, io.EOF) {
		return n, err
	}
	// The write which met the failure may not have returned yet. One which
	// blocks has not met it.
	select {
	case c.write <- struct{}{}:
		defer func() { <-c.write }()
		if c.failed != nil {
			return n, fmt.Errorf("the connection ended after a failed write: %w", c.failed)
		}
	case <-time.After(100 * time.Millisecond):
	}
	return n, err
}
