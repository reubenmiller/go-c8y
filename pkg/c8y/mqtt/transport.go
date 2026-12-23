package mqtt

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"
)

const (
	// keepAlive is the interval of the pings.
	keepAlive = 30 * time.Second
	// ackTimeout is the longest wait for an acknowledgement, and for dialing
	// and login without a deadline.
	ackTimeout = 30 * time.Second
	// writeTimeout is how long a write to Core MQTT may block before the
	// connection is lost. A Publish which waits for it when Close is called
	// leaves one goroutine for this time.
	writeTimeout = 10 * time.Second
)

// login is what a transport sends in CONNECT, and the client certificate of
// the TLS connection.
type login struct {
	clientID    string
	username    string
	password    string
	certificate *tls.Certificate
	commonName  string
}

// transport is one MQTT library. A transport connects once. Its methods
// return a *reasonError for a refusal of the broker, or a network error.
type transport interface {
	connect(ctx context.Context, conn net.Conn, l login) error
	publish(ctx context.Context, msg Message) error
	subscribe(ctx context.Context, topics []string) error
	unsubscribe(ctx context.Context, topics []string) error
	disconnect(ctx context.Context) error
	// maxPacket is the largest packet the broker accepts, 0 when it did not say.
	maxPacket() int
}

// events are the callbacks of a transport.
type events struct {
	message func(Message)
	// lost is called once for each connect that succeeded.
	lost func(error)
}

// reasonError is a refusal of the broker.
type reasonError struct {
	code   int
	reason string
	// topic of a refused subscription, and the granted ones of the same request
	topic   string
	granted []string
}

func (e *reasonError) Error() string {
	return fmt.Sprintf("broker answered %s (code %d)", reasonName(e.code, e.reason), e.code)
}

// disconnectError is a DISCONNECT of the broker.
type disconnectError struct {
	code   int
	reason string
}

func (e *disconnectError) Error() string {
	return fmt.Sprintf("broker disconnected: %s (code %d)", reasonName(e.code, e.reason), e.code)
}

// libraryLog is the slog handler of the MQTT libraries: their records go to the
// logger of the client at Debug, with the password removed.
type libraryLog struct {
	log    *slog.Logger
	secret string
}

// Enabled implements the method of the interface.
func (h libraryLog) Enabled(ctx context.Context, _ slog.Level) bool {
	return h.log.Enabled(ctx, slog.LevelDebug)
}

func (h libraryLog) redact(s string) string {
	if h.secret == "" {
		return s
	}
	return strings.ReplaceAll(s, h.secret, "[REDACTED]")
}

// Handle implements the method of the interface.
func (h libraryLog) Handle(ctx context.Context, r slog.Record) error {
	attrs := []any{}
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a.Key, h.redact(fmt.Sprint(a.Value.Resolve().Any())))
		return true
	})
	h.log.DebugContext(ctx, "mqtt library: "+h.redact(r.Message), attrs...)
	return nil
}

// WithAttrs implements the method of the interface.
func (h libraryLog) WithAttrs([]slog.Attr) slog.Handler { return h }

// WithGroup implements the method of the interface.
func (h libraryLog) WithGroup(string) slog.Handler { return h }

// Println and Printf make libraryLog the logger of paho.golang.
func (h libraryLog) Println(v ...any) {
	h.log.Debug("mqtt library: " + h.redact(strings.TrimSpace(fmt.Sprintln(v...))))
}

// Printf implements the method of the interface.
func (h libraryLog) Printf(format string, v ...any) {
	h.log.Debug("mqtt library: " + h.redact(strings.TrimSpace(fmt.Sprintf(format, v...))))
}
