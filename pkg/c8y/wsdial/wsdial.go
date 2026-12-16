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
	"html"
	"io"
	"net/http"
	"strconv"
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
// message of a failed upgrade (the message of the platform in a refused
// Notification 2.0 upgrade has 272 bytes).
const maxUpgradeMessage = 300

// UpgradeFailure returns the HTTP status and the platform message of the answer
// to a websocket upgrade which failed (the response that a dial returns next to
// its error), so a client can say why the platform refused the connection. The
// message is the "message" of the JSON error body; for an HTML error page (the
// Content-Type is text/html, or the body starts with "<") the text of its
// <title>, else of its first <h2>, without a leading "Error <status> " or "HTTP
// ERROR <status> "; for any other body its first bytes. It has at most 300
// bytes and is empty when there is no body. UpgradeFailure reads the body once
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
		return status, truncateMessage(platform.Message)
	}
	text := strings.TrimSpace(string(body))
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") || strings.HasPrefix(text, "<") {
		if page := htmlMessage(text, status); page != "" {
			return status, truncateMessage(page)
		}
	}
	return status, truncateMessage(text)
}

// truncateMessage cuts the message at maxUpgradeMessage bytes.
func truncateMessage(message string) string {
	if len(message) > maxUpgradeMessage {
		return message[:maxUpgradeMessage]
	}
	return message
}

// htmlMessage returns the text of the <title> of an HTML page, else of its first
// <h2>, with the entities decoded, the spaces collapsed and a leading "Error
// <status> " or "HTTP ERROR <status> " removed. It is empty when the page has
// neither. A small scan is enough for the error page of the platform's Jetty,
// so there is no HTML parser. The text of a tag which the (cut) body does not
// close is kept up to the end of the body.
func htmlMessage(page string, status int) string {
	text := tagText(page, "title")
	if text == "" {
		text = tagText(page, "h2")
	}
	text = strings.Join(strings.Fields(html.UnescapeString(text)), " ")
	for _, prefix := range []string{"Error ", "HTTP ERROR "} {
		if rest, ok := strings.CutPrefix(text, prefix+strconv.Itoa(status)); ok {
			return strings.TrimSpace(rest)
		}
	}
	return text
}

// tagText returns the text between the first <tag> (with or without
// attributes) and its closing tag, or the end of page.
func tagText(page, tag string) string {
	lower := asciiLower(page)
	for from := 0; ; {
		i := strings.Index(lower[from:], "<"+tag)
		if i < 0 {
			return ""
		}
		start := from + i + len(tag) + 1
		if start < len(lower) && lower[start] != '>' && lower[start] != ' ' {
			from = start // another tag with the same prefix, such as <titlex>
			continue
		}
		open := strings.IndexByte(lower[start:], '>')
		if open < 0 {
			return ""
		}
		start += open + 1
		end := strings.Index(lower[start:], "</"+tag)
		if end < 0 {
			return page[start:]
		}
		return page[start : start+end]
	}
}

// asciiLower lowers the ASCII letters only, so the byte offsets of the result are
// those of s (strings.ToLower can change the length of a text with other
// letters).
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
