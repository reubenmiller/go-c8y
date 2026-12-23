package mqtt_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/mqtt"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stallingBroker forwards to the fake broker until stall is called. Then it
// reads nothing more from the client, like a network which swallows packets.
type stallingBroker struct {
	url     string
	stalled atomic.Bool
	end     chan struct{}
}

func (b *stallingBroker) stall() { b.stalled.Store(true) }

func newStallingBroker(t *testing.T, target string) *stallingBroker {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	b := &stallingBroker{url: "mqtt://" + l.Addr().String(), end: make(chan struct{})}
	var wg sync.WaitGroup
	t.Cleanup(func() {
		close(b.end)
		_ = l.Close()
		wg.Wait()
	})
	serve := func(client net.Conn) {
		defer client.Close()
		broker, err := net.Dial("tcp", strings.TrimPrefix(target, "mqtt://"))
		if err != nil {
			return
		}
		defer broker.Close()
		go func() { _, _ = io.Copy(client, broker) }()
		buf := make([]byte, 1024)
		for {
			n, err := client.Read(buf)
			if b.stalled.Load() {
				<-b.end
				return
			}
			if err != nil {
				return
			}
			if _, err := broker.Write(buf[:n]); err != nil {
				return
			}
		}
	}
	wg.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { serve(conn) })
		}
	})
	return b
}

func eachEndpoint(t *testing.T, f func(t *testing.T, endpoint mqtt.Endpoint)) {
	t.Helper()
	for _, endpoint := range []mqtt.Endpoint{mqtt.Core, mqtt.Service} {
		t.Run(endpoint.String(), func(t *testing.T) {
			t.Parallel()
			f(t, endpoint)
		})
	}
}

// connectStalling connects through a stallingBroker.
func connectStalling(t *testing.T, endpoint mqtt.Endpoint, clientID string) (*mqtt.Conn, *stallingBroker) {
	t.Helper()
	fs, client := newFake(t)
	b := newStallingBroker(t, brokerURL(fs, endpoint))
	return connect(t, fs, client, endpoint, clientID, func(o *mqtt.Options) { o.URL = b.url }), b
}

// within fails when f takes longer than limit, which is well above what f needs
// and well below the time limits of the libraries (30 s).
func within(t *testing.T, limit time.Duration, f func()) {
	t.Helper()
	start := time.Now()
	f()
	assert.Less(t, time.Since(start), limit)
}

// large fills the buffers of the network after a few messages.
var large = mqtt.Message{Topic: "s/us", Payload: bytes.Repeat([]byte("a"), 16000)}

// A write blocks when the broker does not read. The end of the context still
// ends a Publish and a Subscribe, and Close does not hang.
func TestStalledBroker(t *testing.T) {
	eachEndpoint(t, func(t *testing.T, endpoint mqtt.Endpoint) {
		conn, broker := connectStalling(t, endpoint, "stall1")
		publish(t, conn, "s/us", "100")
		broker.stall()
		for range 100 {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
			within(t, 5*time.Second, func() { require.ErrorIs(t, conn.Publish(ctx, large), context.DeadlineExceeded) })
			cancel()
		}

		// This one holds the lock of the subscriptions
		go conn.Subscribe(context.Background(), "s/e")
		time.Sleep(50 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		within(t, 5*time.Second, func() { require.ErrorIs(t, conn.Subscribe(ctx, "s/ds").Err(), context.DeadlineExceeded) })
		within(t, 10*time.Second, func() { require.NoError(t, conn.Close()) })
	})
}

func TestCloseDuringPublish(t *testing.T) {
	eachEndpoint(t, func(t *testing.T, endpoint mqtt.Endpoint) {
		conn, broker := connectStalling(t, endpoint, "stall2")
		broker.stall()
		errs := make(chan error, 100)
		for range cap(errs) {
			go func() { errs <- conn.Publish(context.Background(), large) }()
		}
		time.Sleep(100 * time.Millisecond)
		within(t, 10*time.Second, func() {
			require.NoError(t, conn.Close())
			for range cap(errs) {
				require.ErrorIs(t, <-errs, mqtt.ErrClosed)
			}
		})
	})
}

func TestCanceledContext(t *testing.T) {
	eachEndpoint(t, func(t *testing.T, endpoint mqtt.Endpoint) {
		fs, client := newFake(t)
		conn := connect(t, fs, client, endpoint, "cancel1")
		publish(t, conn, "s/us", "100")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		require.ErrorIs(t, conn.Publish(ctx, mqtt.Message{Topic: "s/us", Payload: []byte("211,1")}), context.Canceled)
		require.ErrorIs(t, conn.Subscribe(ctx, "s/ds").Err(), context.Canceled)
		publish(t, conn, "s/us", "600")
		assert.Empty(t, fs.Measurements.List(), "nothing is sent")
		assert.Empty(t, fs.MQTT.Connections()[0].Topics)

		_, err := mqtt.Connect(ctx, client, mqtt.Options{Endpoint: endpoint, ClientID: "cancel2", URL: brokerURL(fs, endpoint)})
		require.ErrorIs(t, err, context.Canceled)
		assert.NotContains(t, err.Error(), "blocked", "the network is not the reason")
	})
}

// A subscribe which is canceled while the broker answers leaves no topic at the
// broker: it would get the operations of the device for nobody.
func TestCanceledSubscribeLeavesNoTopic(t *testing.T) {
	eachEndpoint(t, func(t *testing.T, endpoint mqtt.Endpoint) {
		fs, client := newFake(t)
		conn := connect(t, fs, client, endpoint, "cancel3")
		publish(t, conn, "s/us", "100")
		for i := range 50 {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(i)*20*time.Microsecond)
			_ = conn.Subscribe(ctx, "s/ds")
			cancel()
		}
		require.Eventually(t, func() bool { return len(fs.MQTT.Connections()[0].Topics) == 0 }, 10*time.Second, 10*time.Millisecond)

		replies := subscribe(t, conn, "s/ds")
		publish(t, conn, "s/us", "600")
		assert.Equal(t, "s/ds", replies.next(t).Topic)
	})
}

// A mistyped URL with a login must not show the password.
func TestURLErrorHasNoSecret(t *testing.T) {
	_, client := newFake(t)
	for _, rawURL := range []string{
		"mqtts://user:secret@host", "mqtts://user:%ss-secret@host", "mqtts://user:secret/x@host",
		"mqtts://user:1/secret@host", "mqtts://u ser:secret@host", "other://user:secret@host",
	} {
		_, err := mqtt.Connect(testContext(t), client, mqtt.Options{ClientID: "a", URL: rawURL})
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "secret", rawURL)
		assert.NotContains(t, err.Error(), "blocked", "the network is not the reason")
	}
}

// The certificate of the server is checked by default, on every transport.
func TestServerCertificate(t *testing.T) {
	fs, err := fakeserver.NewTLSServer("")
	require.NoError(t, err)
	t.Cleanup(fs.Close)
	roots := x509.NewCertPool()
	roots.AddCert(fs.Server.Certificate())
	transport := &http.Transport{}
	trusting := newClient(t, fs.URL(), func(o *api.ClientOptions) { o.Transport = transport })
	// NewClient replaces the TLS settings of a transport, see ClientOptions.Transport
	transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	websocketURL := "wss" + strings.TrimPrefix(fs.URL(), "https") + "/mqtt"
	for name, opts := range map[string]mqtt.Options{
		"core":      {Endpoint: mqtt.Core, URL: fs.MQTTCoreURL()},
		"websocket": {Endpoint: mqtt.Core, URL: websocketURL},
		"service":   {Endpoint: mqtt.Service, URL: fs.MQTTServiceURL()},
	} {
		t.Run(name, func(t *testing.T) {
			opts.ClientID = "tls-" + name
			connects := fs.MQTT.Connects()
			_, err := mqtt.Connect(testContext(t), newClient(t, fs.URL()), opts)
			require.ErrorAs(t, err, new(x509.UnknownAuthorityError))

			otherName := opts
			otherName.URL = strings.Replace(opts.URL, "127.0.0.1", "localhost", 1)
			_, err = mqtt.Connect(testContext(t), trusting, otherName)
			require.ErrorAs(t, err, new(x509.HostnameError))
			assert.Equal(t, connects, fs.MQTT.Connects())

			conn, err := mqtt.Connect(testContext(t), trusting, opts)
			require.NoError(t, err)
			require.NoError(t, conn.Close())
		})
	}
}

// A callback may close the connection.
func TestCloseInStateCallback(t *testing.T) {
	eachEndpoint(t, func(t *testing.T, endpoint mqtt.Endpoint) {
		fs, client := newFake(t)
		var conn atomic.Pointer[mqtt.Conn]
		closed := make(chan struct{})
		conn.Store(connect(t, fs, client, endpoint, "callback1", func(o *mqtt.Options) {
			o.OnStateChange = func(state stream.State, _ error) {
				if state == stream.StateReconnecting {
					_ = conn.Load().Close()
					close(closed)
				}
			}
		}))
		fs.MQTT.Drop(endpoint.String(), "callback1", "reset")
		select {
		case <-closed:
		case <-time.After(10 * time.Second):
			t.Fatal("Close waits for the callback")
		}
	})
}

// A proxy or a broker which accepts the connection and says nothing ends with
// the context.
func TestConnectTimeout(t *testing.T) {
	fs, _ := newFake(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	silent := l.Addr().String()

	for _, proxyScheme := range []string{"", "http", "https", "socks5"} {
		client := newClient(t, fs.URL(), func(o *api.ClientOptions) {
			if proxyScheme != "" {
				proxy := &url.URL{Scheme: proxyScheme, Host: silent, User: url.UserPassword("user", "proxy-secret")}
				o.Transport = &http.Transport{Proxy: http.ProxyURL(proxy)}
			}
		})
		for _, scheme := range []string{"mqtt://", "mqtts://", "ws://"} {
			if proxyScheme == "https" && scheme == "ws://" {
				continue // not a feature of the websocket library
			}
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			within(t, 5*time.Second, func() {
				_, err := mqtt.Connect(ctx, client, mqtt.Options{ClientID: "a", URL: scheme + silent})
				require.ErrorIs(t, err, context.DeadlineExceeded, "%s by proxy %q", scheme, proxyScheme)
				assert.NotContains(t, err.Error(), "proxy-secret")
			})
			cancel()
		}
	}
}
