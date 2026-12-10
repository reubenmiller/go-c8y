package api

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/logattr"
	resty "resty.dev/v3"
)

// debugLogger returns the logger of the debug records: the Logger of the
// client, or, when it has none, a text handler on standard error at debug
// level, so that Debug shows something without any other setting. A Logger
// given by the caller decides for itself which level it prints.
func (c *Client) debugLogger() *slog.Logger {
	if c.logger != nil {
		return c.logger
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// debugLogMiddleware returns a response middleware that logs the request and
// the response through the Logger at debug level, as the records "request" and
// "response". When sanitize is true, sensitive headers (Authorization, Cookie,
// etc.) are redacted.
func debugLogMiddleware(logger *slog.Logger, sanitize bool) func(*resty.Client, *resty.Response) error {
	return func(client *resty.Client, resp *resty.Response) error {
		ctx := resp.Request.Context()
		if !logger.Enabled(ctx, slog.LevelDebug) {
			return nil
		}
		req := resp.Request.RawRequest

		reqAttrs := []slog.Attr{
			slog.String("method", req.Method),
			slog.String("path", req.URL.RequestURI()),
			slog.String("host", req.URL.Host),
			slog.String("proto", req.Proto),
			slog.Int("attempt", resp.Request.Attempt),
		}
		if id := req.Header.Get("X-Request-ID"); id != "" {
			reqAttrs = append(reqAttrs, slog.String("request_id", id))
		}
		if certs := clientCertAttrs(client); len(certs) > 0 {
			reqAttrs = append(reqAttrs, slog.Any("client_certs", certs))
		}
		reqHeaders := req.Header
		if sanitize {
			reqHeaders = sanitiseHeaders(req.Header)
		}
		reqAttrs = append(reqAttrs,
			headerGroup("headers", reqHeaders),
			slog.String("body", debugRequestBody(resp, req)),
		)
		logger.LogAttrs(ctx, slog.LevelDebug, "request", reqAttrs...)

		respHeaders := resp.Header()
		if sanitize {
			respHeaders = sanitiseHeaders(respHeaders)
		}
		respAttrs := []slog.Attr{
			slog.String("method", req.Method),
			slog.String("path", req.URL.RequestURI()),
			slog.Int("status", resp.StatusCode()),
			logattr.Duration("duration", resp.Duration()),
			slog.Int("attempt", resp.Request.Attempt),
		}
		if id := resp.Header().Get("X-Request-ID"); id != "" {
			respAttrs = append(respAttrs, slog.String("request_id", id))
		}
		respAttrs = append(respAttrs,
			slog.String("proto", resp.Proto()),
			slog.Time("received_at", resp.ReceivedAt()),
			headerGroup("headers", respHeaders),
			slog.String("body", debugResponseBody(resp)),
		)
		logger.LogAttrs(ctx, slog.LevelDebug, "response", respAttrs...)
		return nil
	}
}

// logRetry logs the record "retry" of a request which is sent again: attempt
// is the number of the attempt which failed and wait the time before the next.
func (c *Client) logRetry(res *resty.Response, wait time.Duration) {
	if !c.debugEnabled.Load() || res == nil || res.Request == nil || res.Request.RawRequest == nil {
		return
	}
	logger := c.debugLogger()
	ctx := res.Request.Context()
	if !logger.Enabled(ctx, slog.LevelDebug) {
		return
	}
	logger.LogAttrs(ctx, slog.LevelDebug, "retry",
		slog.String("method", res.Request.RawRequest.Method),
		slog.String("path", res.Request.RawRequest.URL.RequestURI()),
		slog.Int("status", res.StatusCode()),
		slog.Int("attempt", res.Request.Attempt),
		logattr.Duration("wait", wait),
	)
}

// headerGroup returns the headers as a group with one attribute per header, in
// the alphabetical order of their names.
func headerGroup(name string, headers http.Header) slog.Attr {
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	attrs := make([]any, 0, len(keys))
	for _, key := range keys {
		attrs = append(attrs, slog.String(key, strings.Join(headers[key], ", ")))
	}
	return slog.Group(name, attrs...)
}

// clientCertAttrs describes the client certificates of an mTLS request.
func clientCertAttrs(client *resty.Client) []string {
	var out []string
	for _, cert := range clientTLSCerts(client) {
		if len(cert.Certificate) == 0 {
			continue
		}
		if x509Cert, err := x509.ParseCertificate(cert.Certificate[0]); err == nil {
			out = append(out, fmt.Sprintf("subject=%s issuer=%s valid_from=%s expires=%s",
				x509Cert.Subject.String(), x509Cert.Issuer.String(),
				x509Cert.NotBefore.Format(time.RFC3339), x509Cert.NotAfter.Format(time.RFC3339)))
		}
	}
	return out
}

// debugRequestBody describes the body of the request for the debug record.
func debugRequestBody(resp *resty.Response, req *http.Request) string {
	contentType := req.Header.Get("Content-Type")
	if strings.Contains(strings.ToLower(contentType), "multipart/form-data") {
		// resty serializes multipart into a *bytes.Buffer and passes it to
		// http.NewRequestWithContext, which sets GetBody automatically.
		// backToBufPool (unlike releaseBuffer) does NOT call Reset(), so the
		// captured byte slice remains valid after the transport has drained Body.
		if req.GetBody == nil {
			// Streaming multipart (io.Pipe) — GetBody is nil. Use pre-captured
			// content from the request middleware, falling back to metadata only.
			return describeMultipartCaptures(resp.Request)
		}
		rc, err := req.GetBody()
		if err != nil {
			return ""
		}
		defer rc.Close()
		partInfo, readErr := describeMultipartBody(rc, contentType)
		if readErr != nil {
			return fmt.Sprintf("***** MULTIPART/FORM-DATA (Content-Length: %s, parse error: %v) *****", req.Header.Get("Content-Length"), readErr)
		}
		return partInfo
	}
	if resp.Request.Body != nil {
		if isTextContent(contentType) {
			return debugTextRequestBody(resp.Request.Body, contentType)
		}
		// Binary body: extract bytes from resty's stored body. This is safe
		// because the middleware runs after the request is sent — we are not
		// consuming a live reader.
		var binBytes []byte
		switch v := resp.Request.Body.(type) {
		case []byte:
			binBytes = v
		case string:
			binBytes = []byte(v)
		}
		if binBytes != nil {
			return formatBinaryBody(contentType, binBytes)
		}
		// io.Reader or other stream — already consumed by the transport,
		// bytes are no longer available. Show size from Content-Length if set.
		if size := req.Header.Get("Content-Length"); size != "" {
			return fmt.Sprintf("***** BINARY STREAM (Content-Type: %s, Content-Length: %s) *****", contentType, size)
		}
		return fmt.Sprintf("***** BINARY STREAM (Content-Type: %s) *****", contentType)
	}
	if len(resp.Request.FormData) > 0 {
		// resty stores form-encoded fields in FormData, not Body
		return resp.Request.FormData.Encode()
	}
	return "***** NO CONTENT *****"
}

// debugTextRequestBody renders a text body, with JSON indented.
func debugTextRequestBody(body any, contentType string) string {
	var bodyBytes []byte
	switch v := body.(type) {
	case []byte:
		bodyBytes = v
	case string:
		bodyBytes = []byte(v)
	default:
		// For other types (structs, maps, etc.), marshal them
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		bodyBytes = b
	}
	if len(bodyBytes) == 0 {
		return ""
	}
	if strings.Contains(contentType, "application/json") || strings.Contains(contentType, "+json") {
		return indentJSON(bodyBytes)
	}
	return string(bodyBytes)
}

// debugResponseBody describes the body of the response for the debug record.
func debugResponseBody(resp *resty.Response) string {
	respBytes := resp.Bytes()
	// If resty auto-unmarshaled the body into Result/ResultError, bodyBytes is
	// consumed. Fall back to marshaling the parsed struct so the debug output
	// is still useful.
	if len(respBytes) == 0 && resp.IsRead {
		var data any
		if resp.IsStatusFailure() {
			data = resp.ResultError()
		} else {
			data = resp.Result()
		}
		if data != nil {
			if b, err := json.MarshalIndent(data, "", "   "); err == nil {
				respBytes = b
			}
		}
	}
	if len(respBytes) == 0 {
		return "***** NO CONTENT *****"
	}
	contentType := resp.Header().Get("Content-Type")
	if isTextContent(contentType) || json.Valid(respBytes) {
		// Pretty-print JSON, including vendor types like +json
		if strings.Contains(contentType, "application/json") || strings.Contains(contentType, "+json") || json.Valid(respBytes) {
			return indentJSON(respBytes)
		}
		return string(respBytes)
	}
	return formatBinaryBody(contentType, respBytes)
}

// indentJSON pretty-prints JSON, or returns it as it is when it is not valid.
func indentJSON(b []byte) string {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, b, "", "   "); err != nil {
		return string(b)
	}
	return pretty.String()
}
