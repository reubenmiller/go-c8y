package mqtt

import (
	"errors"
	"fmt"
	"strings"
)

// The errors which an [*Error] matches with errors.Is.
var (
	// ErrNoCredentials means that there is nothing to log in with. MQTT takes a
	// password or a certificate, not a token.
	ErrNoCredentials = errors.New("no username and password or certificate")
	// ErrNotAuthorized means that the broker refused the login.
	ErrNotAuthorized = errors.New("not authorized")
	// ErrNotSupported means that the endpoint cannot do this. Nothing was sent.
	ErrNotSupported = errors.New("not supported by the endpoint")
	// ErrSubscriptionRefused means that the broker refused a topic.
	ErrSubscriptionRefused = errors.New("subscription refused")
	// ErrPublishRefused means that the broker refused a message.
	ErrPublishRefused = errors.New("publish refused")
	// ErrReplaced means that the broker said that another client took over the
	// client ID.
	ErrReplaced = errors.New("replaced by another client with the same client id")
	// ErrConnectionLost means that the connection ended and the platform did
	// not say why.
	ErrConnectionLost = errors.New("connection lost")
	// ErrClosed means that Close was called.
	ErrClosed = errors.New("connection closed")
	// ErrSlowConsumer means that a stream was not read fast enough.
	ErrSlowConsumer = errors.New("stream not read fast enough")
)

// Error is a failure of a connection. No password, token or key is part of it.
type Error struct {
	// Op is connect, publish, subscribe or connection.
	Op       string
	Endpoint Endpoint
	ClientID string
	// Topic of a publish or a subscribe.
	Topic string
	// Code is the reason code of the broker, 0 when there is none.
	Code   int
	Reason string
	// Hint says what to do.
	Hint string
	// Err is the cause. It matches one of the sentinel errors where one applies.
	Err error
}

// Error returns the text, with the reason code and the hint.
func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "mqtt %s %s as %q", e.Op, e.Endpoint, e.ClientID)
	if e.Topic != "" {
		fmt.Fprintf(&b, " (topic %q)", e.Topic)
	}
	reason := e.Reason
	if reason == "" && e.Err != nil {
		reason = e.Err.Error()
	}
	b.WriteString(": " + reason)
	if e.Code != 0 {
		fmt.Fprintf(&b, " (code %d)", e.Code)
	}
	if e.Hint != "" {
		b.WriteString(". " + e.Hint)
	}
	return b.String()
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error { return e.Err }

// wrap matches both the sentinel and the cause with errors.Is and errors.As.
func wrap(sentinel, cause error) error {
	if cause == nil {
		return sentinel
	}
	return fmt.Errorf("%w: %w", sentinel, cause)
}
