package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/wsdial"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ptr[T any](v T) *T { return &v }

func TestWebsocketOptionsInsecureSkipVerify(t *testing.T) {
	srv := newWSTestServer(t, true, nil)
	ctx := context.Background()
	dial := func(c *Client, opts WebsocketOptions) error {
		conn, resp, err := c.DialWebsocketWith(ctx, srv.URL+"/service/remoteaccess/x", nil, opts)
		if resp != nil {
			resp.Body.Close()
		}
		if err == nil {
			conn.Close()
		}
		return err
	}

	t.Run("per call", func(t *testing.T) {
		strict := wsTestClient(srv.URL, wsBasicAuth(), false)
		require.Error(t, dial(strict, WebsocketOptions{}))
		require.NoError(t, dial(strict, WebsocketOptions{InsecureSkipVerify: ptr(true)}))
	})

	t.Run("a client default for all connections", func(t *testing.T) {
		client := mustNewClient(ClientOptions{
			BaseURL:          srv.URL,
			Auth:             wsBasicAuth(),
			SkipTenantLookup: true,
			Websocket:        WebsocketOptions{InsecureSkipVerify: ptr(true)},
		})
		require.NoError(t, dial(client, WebsocketOptions{}))
		assert.True(t, client.WebsocketDialer().TLSClientConfig.InsecureSkipVerify)

		// the call can enforce the verification again
		require.Error(t, dial(client, WebsocketOptions{InsecureSkipVerify: ptr(false)}))

		// the realtime client follows the default too
		rt := client.Realtime()
		require.NoError(t, rt.ConnectContext(ctx))
		defer rt.Close()
	})

	t.Run("the HTTP client stays strict", func(t *testing.T) {
		client := mustNewClient(ClientOptions{
			BaseURL:          srv.URL,
			Auth:             wsBasicAuth(),
			SkipTenantLookup: true,
			Websocket:        WebsocketOptions{InsecureSkipVerify: ptr(true)},
		})
		assert.False(t, client.WebsocketDialerWith(WebsocketOptions{InsecureSkipVerify: ptr(false)}).TLSClientConfig.InsecureSkipVerify)
		_, err := client.Resty().R().Get("/inventory/managedObjects")
		require.Error(t, err, "ClientOptions.Websocket does not change the HTTP requests")
	})
}

func TestWebsocketOptionsProxyAndHandshakeTimeout(t *testing.T) {
	proxyURL, _ := url.Parse("http://proxy.example:3128")
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(*http.Request) (*url.URL, error) { return proxyURL, nil }
	client := mustNewClient(ClientOptions{BaseURL: "https://example.invalid", Transport: transport, SkipTenantLookup: true, Auth: wsBasicAuth()})
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.invalid"}}

	t.Run("the proxy of the HTTP transport is the default", func(t *testing.T) {
		got, err := client.WebsocketDialer().Proxy(req)
		require.NoError(t, err)
		assert.Equal(t, "proxy.example:3128", got.Host)
		assert.Equal(t, websocketHandshakeTimeout, client.WebsocketDialer().HandshakeTimeout)
	})

	t.Run("NoProxy connects directly", func(t *testing.T) {
		d := client.WebsocketDialerWith(WebsocketOptions{Proxy: NoProxy, HandshakeTimeout: 3 * time.Second})
		got, err := d.Proxy(req)
		require.NoError(t, err)
		assert.Nil(t, got)
		assert.Equal(t, 3*time.Second, d.HandshakeTimeout)
	})

	t.Run("the options of the client are the default of a call", func(t *testing.T) {
		c := mustNewClient(ClientOptions{
			BaseURL: "https://example.invalid", Transport: transport, SkipTenantLookup: true, Auth: wsBasicAuth(),
			Websocket: WebsocketOptions{Proxy: NoProxy, HandshakeTimeout: 7 * time.Second},
		})
		d := c.WebsocketDialer()
		got, _ := d.Proxy(req)
		assert.Nil(t, got)
		assert.Equal(t, 7*time.Second, d.HandshakeTimeout)

		// a call overrides one field and keeps the others
		d = c.WebsocketDialerWith(WebsocketOptions{HandshakeTimeout: time.Second})
		got, _ = d.Proxy(req)
		assert.Nil(t, got)
		assert.Equal(t, time.Second, d.HandshakeTimeout)
	})

	t.Run("the handshake timeout ends a connection which never answers", func(t *testing.T) {
		hang := wsHangingServer(t)
		c := wsTestClient(hang.URL, wsBasicAuth(), false)
		started := time.Now()
		_, resp, err := c.DialWebsocketWith(context.Background(), hang.URL+"/x", nil, WebsocketOptions{HandshakeTimeout: 200 * time.Millisecond})
		if resp != nil {
			resp.Body.Close()
		}
		require.Error(t, err)
		assert.Less(t, time.Since(started), 5*time.Second)
	})
}

func TestWebsocketOptionsIgnoreDryRun(t *testing.T) {
	srv := newWSTestServer(t, false, nil)
	client := wsTestClient(srv.URL, wsBasicAuth(), false)
	ctx := WithDryRun(context.Background(), true)
	url := srv.URL + "/service/remoteaccess/x"

	_, resp, err := client.DialWebsocketWith(ctx, url, nil, WebsocketOptions{})
	if resp != nil {
		resp.Body.Close()
	}
	require.True(t, errors.Is(err, wsdial.ErrDryRun))
	assert.Zero(t, srv.hits.Load())

	conn, resp, err := client.DialWebsocketWith(ctx, url, nil, WebsocketOptions{IgnoreDryRun: true})
	if resp != nil {
		resp.Body.Close()
	}
	require.NoError(t, err)
	conn.Close()
	assert.Equal(t, int64(1), srv.hits.Load())
}

// WebsocketConnector gives one websocket client options of its own.
func TestWebsocketConnectorOptions(t *testing.T) {
	srv := newWSTestServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/notification2/token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"n2-token"}`))
			return
		}
		http.NotFound(w, r)
	})
	client := wsTestClient(srv.URL, wsBasicAuth(), false)
	ctx := context.Background()

	t.Run("realtime always insecure, the client stays strict", func(t *testing.T) {
		rt := client.Realtime()
		require.Error(t, rt.ConnectContext(ctx), "verification of the client")

		rt.SetConnector(client.WebsocketConnector(WebsocketOptions{InsecureSkipVerify: ptr(true), HandshakeTimeout: 10 * time.Second}))
		require.NoError(t, rt.ConnectContext(ctx))
		defer rt.Close()
		assert.True(t, rt.IsConnected())
	})

	t.Run("connects in a dry run and builds the header like a normal run", func(t *testing.T) {
		connector := client.WebsocketConnector(WebsocketOptions{InsecureSkipVerify: ptr(true), IgnoreDryRun: true})
		dryCtx := WithDryRun(ctx, true)
		header, err := connector.WebsocketHeader(dryCtx)
		require.NoError(t, err)
		assert.NotEmpty(t, header.Get("Authorization"))

		conn, resp, err := connector.DialWebsocket(dryCtx, srv.URL+"/service/remoteaccess/x", nil)
		if resp != nil {
			resp.Body.Close()
		}
		require.NoError(t, err)
		conn.Close()
	})

	t.Run("notification2 with its own connector", func(t *testing.T) {
		opt := notification2.ClientOptions{Consumer: "c", Options: notification2.CreateTokenOptions{Subscription: "sub"}}
		// the HTTP client skips the verification, the connector enforces it
		lax := wsTestClient(srv.URL, wsBasicAuth(), true)
		cl, err := lax.Notification2.CreateClient(ctx, opt)
		require.NoError(t, err)
		defer cl.Close()
		cl.SetConnector(lax.WebsocketConnector(WebsocketOptions{InsecureSkipVerify: ptr(false)}))
		require.Error(t, cl.ConnectContext(ctx))

		cl.SetConnector(lax.WebsocketConnector(WebsocketOptions{InsecureSkipVerify: ptr(true)}))
		require.NoError(t, cl.ConnectContext(ctx))
	})
}

// The realtime and notification2 clients of an API client log to the logger of
// the client; a message is read from the default logger when it is logged.
func TestWebsocketClientsLogThroughClientLogger(t *testing.T) {
	global := swapDefaultLogger(t)
	srv := newWSTestServer(t, false, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/notification2/token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"n2-token"}`))
			return
		}
		http.NotFound(w, r)
	})
	var mu sync.Mutex
	var buf bytes.Buffer
	handler := slog.NewTextHandler(lockedWriter{&mu, &buf}, &slog.HandlerOptions{Level: slog.LevelDebug})
	client := mustNewClient(ClientOptions{
		BaseURL: srv.URL, Auth: wsBasicAuth(), SkipTenantLookup: true,
		Logger: slog.New(handler),
	})
	ctx := context.Background()

	rt := client.Realtime()
	require.NoError(t, rt.ConnectContext(ctx))
	out := make(chan *realtime.Message, 10)
	require.NoError(t, <-rt.Subscribe(ctx, "/alarms/*", out))
	require.NoError(t, rt.Close())

	res := client.Notification2.SubscribeStream(ctx, notification2.ClientOptions{Consumer: "c", Options: notification2.CreateTokenOptions{Subscription: "sub"}})
	require.NoError(t, res.Err)
	require.NoError(t, res.Data.Close())

	mu.Lock()
	logged := buf.String()
	mu.Unlock()
	assert.Contains(t, logged, "component=realtime")
	assert.Contains(t, logged, "ws (send)")
	assert.Contains(t, logged, "Creating new notification2 token")
	// clients of other tests (which have no logger and may still be
	// reconnecting) log to the global logger: only what this client logged
	// matters
	host := strings.TrimPrefix(srv.URL, "http://")
	for _, line := range strings.Split(global.String(), "\n") {
		assert.NotContains(t, line, host, "the global logger is not used by this client")
		assert.NotContains(t, line, "ws (send)")
		assert.NotContains(t, line, "Creating new notification2 token")
	}
	assert.NotContains(t, logged, "level=INFO msg=\"ws (send)\"", "the frames are logged at debug level")
}

// Without a logger in the options the default logger is read when a message is
// logged, so a logger installed after the client was created is used.
func TestRealtimeUsesDefaultLoggerSetAfterCreation(t *testing.T) {
	srv := newWSTestServer(t, false, nil)
	client := wsTestClient(srv.URL, wsBasicAuth(), false)
	global := swapDefaultLogger(t)

	rt := client.Realtime()
	require.NoError(t, rt.ConnectContext(context.Background()))
	require.NoError(t, rt.Close())
	assert.Contains(t, global.String(), "component=realtime")
}

type lockedWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}
