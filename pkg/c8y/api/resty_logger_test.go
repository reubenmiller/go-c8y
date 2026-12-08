package api

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// roundTripFunc is an http.RoundTripper that answers without a network.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// jsonTransport answers every request with status and body.
func jsonTransport(status int, body string) roundTripFunc {
	return func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	}
}

func Test_ClientOptions_Logger(t *testing.T) {
	// The host is not a loopback host: the warning is not hidden for it.
	transport := jsonTransport(http.StatusOK, `{"id":"1","type":"t","text":"x","source":{"id":"1"}}`)

	newClient := func(level slog.Level) (*Client, *bytes.Buffer) {
		var buf bytes.Buffer
		return mustNewClient(ClientOptions{
			BaseURL: "http://example.test",
			Auth: authentication.AuthOptions{
				Tenant: "t1", Username: "u", Password: "p",
				AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
			},
			Transport: transport,
			Logger:    slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: level})),
		}), &buf
	}

	// The plain HTTP warning is an info message of the HTTP layer.
	client, buf := newClient(slog.LevelInfo)
	require.NoError(t, client.Events.Get(context.Background(), "1", events.GetOptions{}).Err)
	assert.Contains(t, buf.String(), "Using sensitive credentials in HTTP mode")
	assert.Contains(t, buf.String(), "component=http")

	client, buf = newClient(slog.LevelWarn)
	require.NoError(t, client.Events.Get(context.Background(), "1", events.GetOptions{}).Err)
	assert.Empty(t, buf.String(), "a warn-level logger hides the HTTP layer's warnings")
}

// A test server on a loopback host gets no plain HTTP credentials message. Other
// plain HTTP hosts still do, once per client.
func Test_ClientOptions_Logger_LoopbackHosts(t *testing.T) {
	const message = "Using sensitive credentials in HTTP mode"
	run := func(t *testing.T, baseURL string) string {
		var buf bytes.Buffer
		client := mustNewClient(ClientOptions{
			BaseURL:   baseURL,
			Auth:      authentication.Basic("t1", "u", "p"),
			Transport: jsonTransport(http.StatusOK, `{"id":"1","type":"t","text":"x","source":{"id":"1"}}`),
			Logger:    slog.New(slog.NewTextHandler(&buf, nil)),
		})
		for range 2 {
			require.NoError(t, client.Events.Get(context.Background(), "1", events.GetOptions{}).Err)
		}
		return buf.String()
	}

	for _, host := range []string{"http://127.0.0.1:8080", "http://127.1.2.3", "http://[::1]:8080", "http://localhost:8080", "http://LOCALHOST"} {
		t.Run(host, func(t *testing.T) {
			assert.NotContains(t, run(t, host), message)
		})
	}
	t.Run("httptest server", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"1","type":"t","text":"x","source":{"id":"1"}}`))
		}))
		t.Cleanup(srv.Close)
		var buf bytes.Buffer
		client := mustNewClient(ClientOptions{
			BaseURL: srv.URL,
			Auth:    authentication.Basic("t1", "u", "p"),
			Logger:  slog.New(slog.NewTextHandler(&buf, nil)),
		})
		require.NoError(t, client.Events.Get(context.Background(), "1", events.GetOptions{}).Err)
		assert.NotContains(t, buf.String(), message)
	})
	t.Run("remote host", func(t *testing.T) {
		assert.Equal(t, 1, strings.Count(run(t, "http://example.test"), message))
	})
	t.Run("a host that only starts like a loopback address", func(t *testing.T) {
		assert.Equal(t, 1, strings.Count(run(t, "http://127.0.0.1.example.test"), message))
	})
}
