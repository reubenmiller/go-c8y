// Package wsdial holds the small contract shared by the websocket clients of
// the SDK (realtime, notification2 and remote access) and [api.Client].
//
// The websocket clients do not build their own TLS, proxy, authentication or
// dry-run handling. They take a [Connector], which api.Client implements, so a
// connection behaves like an HTTP call made with the same client and context.
package wsdial

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
)

// Connector opens websocket connections the way an SDK client sends HTTP
// requests: with the client's TLS and proxy settings, its current
// authorization and its request middleware.
//
// *api.Client implements Connector.
type Connector interface {
	// WebsocketHeader returns the request headers of a connection made with
	// ctx, in particular the current Authorization. Clients which keep a
	// connection for long read it again when they must authenticate again, so a
	// refreshed token is used.
	WebsocketHeader(ctx context.Context) (http.Header, error)

	// DialWebsocket opens the websocket at rawURL (ws, wss, http or https).
	// header holds additional request headers. On success the returned
	// response's Request is the upgrade request that was sent.
	//
	// When ctx has dry run enabled nothing is connected: it returns a
	// *DryRunError carrying the upgrade request (errors.Is(err, ErrDryRun)).
	DialWebsocket(ctx context.Context, rawURL string, header http.Header) (*websocket.Conn, *http.Response, error)
}

// ErrDryRun is matched by errors.Is for the error returned instead of a
// connection when the context has dry run enabled.
var ErrDryRun = errors.New("websocket not connected: dry run")

// DryRunError is returned by [Connector.DialWebsocket] under dry run. It
// carries the upgrade request that would have been sent, with the same headers
// as a real connection.
type DryRunError struct {
	// Request is the websocket upgrade request (GET with the Upgrade headers).
	// Its Authorization header is NOT redacted, like the request of an HTTP
	// dry run; redact it before printing it (the SDK's own output does).
	Request *http.Request
}

// Error returns the message of ErrDryRun.
func (e *DryRunError) Error() string { return ErrDryRun.Error() }

// Is reports whether target is [ErrDryRun].
func (e *DryRunError) Is(target error) bool { return target == ErrDryRun }

// DryRunRequest returns the upgrade request carried by err, or nil when err is
// not a dry-run error.
func DryRunRequest(err error) *http.Request {
	var d *DryRunError
	if errors.As(err, &d) {
		return d.Request
	}
	return nil
}

// IsDryRun reports whether err stands for a connection which was not made
// because of dry run.
func IsDryRun(err error) bool {
	return errors.Is(err, ErrDryRun)
}

// maxUpgradeMessage is how much of a body that is not JSON is kept as the
// message of a failed upgrade.
const maxUpgradeMessage = 200

// UpgradeFailure returns the HTTP status and the platform message of the answer
// to a websocket upgrade which failed (the response that a dial returns next to
// its error), so a client can say why the platform refused the connection. The
// message is the "message" of the platform error body, or the first 200 bytes of
// a body that is not JSON, and empty when there is none. It reads the body once
// and closes it. A nil response gives 0 and an empty message.
func UpgradeFailure(resp *http.Response) (status int, message string) {
	if resp == nil {
		return 0, ""
	}
	status = resp.StatusCode
	if resp.Body == nil {
		return status, ""
	}
	// gorilla keeps the start of the body of a refused upgrade (1024 bytes)
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	_ = resp.Body.Close()

	var platform struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &platform) == nil && platform.Message != "" {
		return status, platform.Message
	}
	text := strings.TrimSpace(string(body))
	if len(text) > maxUpgradeMessage {
		text = text[:maxUpgradeMessage]
	}
	return status, text
}
