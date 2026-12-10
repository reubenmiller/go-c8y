package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// swapDefaultLogger replaces the global slog logger for a test and returns the
// buffer which receives what is logged to it.
func swapDefaultLogger(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

// A client which has a Logger does not use the global logger for its HTTP
// layer, its websocket clients or its transport setup.
func TestClientLogsThroughOptionsLogger(t *testing.T) {
	global := swapDefaultLogger(t)

	var own bytes.Buffer
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)

	// a transport which is not an *http.Transport can not take TLS settings:
	// that is expected and not worth a message
	client := mustNewClient(ClientOptions{
		BaseURL:   srv.URL,
		Auth:      authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Logger:    slog.New(slog.NewTextHandler(&own, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Transport: RoundTripperFunc(http.DefaultTransport.RoundTrip),
		Retry:     &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: 2 * time.Millisecond},
	})
	assert.Same(t, client.logger, client.Logger())
	_ = client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})

	assert.NotContains(t, global.String(), "level=", "nothing goes to the global logger: %s", global.String())
	assert.NotContains(t, own.String(), "Could not set TLS config", "a transport without TLS settings is not worth a message")

	// the services log through the client too
	assert.Same(t, client.logger, client.common.Log())
}

// The warning about credentials over plain HTTP is about the client, not about
// every request: it is logged once, however many requests and retries are sent.
func TestClientWarnsOnceAboutPlainHTTPCredentials(t *testing.T) {
	var buf bytes.Buffer
	client := mustNewClient(ClientOptions{
		BaseURL:   "http://example.test",
		Transport: jsonTransport(http.StatusServiceUnavailable, `{}`),
		Auth:      authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Logger:    slog.New(slog.NewTextHandler(&buf, nil)),
		Retry:     &RetryOptions{Count: 2, WaitMin: time.Millisecond, WaitMax: 2 * time.Millisecond},
	})
	for range 2 {
		_ = client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	}
	assert.Equal(t, 1, strings.Count(buf.String(), "sensitive credentials"), "log: %s", buf.String())
}

// A DryRunTransport without a handler logs the request through the logger of
// the client.
func TestClientDryRunLogsThroughOptionsLogger(t *testing.T) {
	global := swapDefaultLogger(t)
	var own bytes.Buffer
	client := mustNewClient(ClientOptions{
		BaseURL: "https://example.invalid",
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Logger:  slog.New(slog.NewTextHandler(&own, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	result := client.ManagedObjects.List(WithDryRun(context.Background(), true), managedobjects.ListOptions{})
	require.NoError(t, result.Err)
	assert.Contains(t, own.String(), "DRY RUN")
	assert.Empty(t, global.String())
}

// The DRY RUN line of a request without a handler is short: method and URL at
// Debug. The redacted headers are a second Debug line. Nothing is logged at
// Info.
func TestDryRunLogLineHasNoHeadersAtInfo(t *testing.T) {
	newClient := func(level slog.Level) (*Client, *bytes.Buffer) {
		var buf bytes.Buffer
		return mustNewClient(ClientOptions{
			BaseURL: "https://example.invalid",
			Auth:    authentication.AuthOptions{Username: "u", Password: "secret", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
			Logger:  slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: level})),
		}), &buf
	}
	ctx := WithDryRun(context.Background(), true)
	body := alarms.CreateOptions{Body: map[string]any{"type": "t", "text": "x", "severity": "MINOR", "source": map[string]any{"id": "1"}, "time": "2024-01-01T00:00:00Z"}}

	client, buf := newClient(slog.LevelInfo)
	require.NoError(t, client.Alarms.Create(ctx, body).Err)
	assert.Empty(t, buf.String(), "a dry run logs nothing at Info")

	client, buf = newClient(slog.LevelDebug)
	require.NoError(t, client.Alarms.Create(ctx, body).Err)
	out := buf.String()
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 2, "log: %s", out)
	assert.Contains(t, lines[0], "level=DEBUG msg=\"DRY RUN\"")
	assert.Contains(t, lines[0], "method=POST")
	assert.Contains(t, lines[0], "url=")
	assert.NotContains(t, lines[0], "headers")
	assert.Contains(t, lines[1], "level=DEBUG msg=\"DRY RUN headers\"")
	assert.Contains(t, lines[1], "REDACTED")
}
