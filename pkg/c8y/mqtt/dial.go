package mqtt

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/net/proxy"
)

// address is where the broker listens.
type address struct {
	scheme string // mqtts, mqtt, wss or ws
	host   string
	port   string
	path   string // of a websocket
}

func (a address) secure() bool    { return a.scheme == "mqtts" || a.scheme == "wss" }
func (a address) websocket() bool { return a.scheme == "ws" || a.scheme == "wss" }

func (a address) String() string {
	return a.scheme + "://" + net.JoinHostPort(a.host, a.port) + a.path
}

// defaultPort of a scheme on an endpoint.
func defaultPort(endpoint Endpoint, scheme string) string {
	switch {
	case scheme == "wss":
		return "443"
	case scheme == "ws":
		return "80"
	case endpoint == Service && scheme == "mqtts":
		return "9883"
	case endpoint == Service:
		return "2883"
	case scheme == "mqtts":
		return "8883"
	}
	return "1883"
}

// resolveAddress returns the address of rawURL, or the one of the endpoint on
// the host of the base URL of the client. The port of the base URL belongs to
// HTTP and is not used. The errors do not show rawURL, which may have a password.
func resolveAddress(base *url.URL, endpoint Endpoint, rawURL string) (address, error) {
	var a address
	if rawURL == "" {
		if base == nil || base.Hostname() == "" {
			return a, fmt.Errorf("the client has no host: set Options.URL")
		}
		a = address{scheme: "mqtts", host: base.Hostname()}
		if base.Scheme == "http" {
			a.scheme = "mqtt"
		}
		a.port = defaultPort(endpoint, a.scheme)
		return a, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return a, errors.New("invalid Options.URL: not a URL, use mqtts://<host>:<port>")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return a, fmt.Errorf("invalid Options.URL: user information, a query and a fragment are not allowed")
	}
	switch s := strings.ToLower(u.Scheme); s {
	case "mqtts", "tls":
		a.scheme = "mqtts"
	case "mqtt", "tcp":
		a.scheme = "mqtt"
	case "ws", "wss":
		a.scheme = s
	default:
		return a, errors.New("invalid Options.URL: use mqtts://, mqtt:// or wss://")
	}
	if a.host = u.Hostname(); a.host == "" {
		return a, errors.New("invalid Options.URL: no host")
	}
	if a.port = u.Port(); a.port == "" {
		a.port = defaultPort(endpoint, a.scheme)
	}
	if a.websocket() {
		if endpoint == Service {
			return a, wrap(ErrNotSupported, fmt.Errorf("the MQTT Service has no websocket"))
		}
		if a.path = u.Path; a.path == "" || a.path == "/" {
			a.path = "/mqtt"
		}
	} else if u.Path != "" && u.Path != "/" {
		return a, errors.New("invalid Options.URL: only a websocket has a path")
	}
	return a, nil
}

// tlsConfig is the TLS configuration of the API client for the host, with the
// client certificate of the login, or none.
func tlsConfig(base *tls.Config, host string, cert *tls.Certificate) *tls.Config {
	cfg := &tls.Config{}
	if base != nil {
		cfg = base.Clone()
	}
	cfg.ServerName = host
	cfg.NextProtos = nil
	cfg.GetClientCertificate = nil
	cfg.Certificates = nil
	if cert != nil {
		cfg.Certificates = []tls.Certificate{*cert}
	}
	return cfg
}

// dial opens the network connection to the broker with the TLS, proxy and dial
// settings of the websockets of the API client.
func dial(ctx context.Context, settings *websocket.Dialer, a address, cert *tls.Certificate) (net.Conn, error) {
	cfg := tlsConfig(settings.TLSClientConfig, a.host, cert)
	if a.websocket() {
		d := *settings
		d.TLSClientConfig = cfg
		d.Subprotocols = []string{"mqtt"}
		ws, resp, err := d.DialContext(ctx, a.String(), nil)
		if resp != nil && resp.Body != nil {
			defer func() { _ = resp.Body.Close() }()
		}
		if err != nil {
			if resp != nil {
				return nil, fmt.Errorf("websocket refused with status %s: %w", resp.Status, err)
			}
			return nil, err
		}
		return &wsConn{ws: ws}, nil
	}

	netDial := settings.NetDialContext
	if netDial == nil {
		netDial = (&net.Dialer{}).DialContext
	}
	target := net.JoinHostPort(a.host, a.port)
	var proxyURL *url.URL
	if settings.Proxy != nil {
		var err error
		proxyURL, err = settings.Proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: target}, Header: http.Header{}})
		if err != nil {
			return nil, fmt.Errorf("proxy: %w", err)
		}
	}
	var conn net.Conn
	var err error
	if proxyURL == nil {
		conn, err = netDial(ctx, "tcp", target)
	} else {
		conn, err = dialProxy(ctx, netDial, proxyURL, target, settings.TLSClientConfig)
	}
	if err != nil || !a.secure() {
		return conn, err
	}
	tlsConn := tls.Client(conn, cfg)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return tlsConn, nil
}

type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// Dial and DialContext make a dialFunc the forward dialer of a SOCKS proxy.
func (f dialFunc) Dial(network, addr string) (net.Conn, error) {
	return f(context.Background(), network, addr)
}

// DialContext implements the method of the interface.
func (f dialFunc) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return f(ctx, network, addr)
}

// dialProxy opens a tunnel to target through a SOCKS5 or an HTTP proxy.
func dialProxy(ctx context.Context, netDial dialFunc, proxyURL *url.URL, target string, base *tls.Config) (net.Conn, error) {
	switch proxyURL.Scheme {
	case "socks5", "socks5h":
		var auth *proxy.Auth
		if proxyURL.User != nil {
			password, _ := proxyURL.User.Password()
			auth = &proxy.Auth{User: proxyURL.User.Username(), Password: password}
		}
		host := proxyURL.Host
		if proxyURL.Port() == "" {
			host = net.JoinHostPort(proxyURL.Hostname(), "1080")
		}
		d, err := proxy.SOCKS5("tcp", host, auth, netDial)
		if err != nil {
			return nil, fmt.Errorf("proxy: %w", err)
		}
		return d.(proxy.ContextDialer).DialContext(ctx, "tcp", target)
	case "http", "https":
	default:
		return nil, fmt.Errorf("proxy: unsupported scheme %q", proxyURL.Scheme)
	}
	host := proxyURL.Host
	if proxyURL.Port() == "" {
		port := "80"
		if proxyURL.Scheme == "https" {
			port = "443"
		}
		host = net.JoinHostPort(proxyURL.Hostname(), port)
	}
	conn, err := netDial(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("proxy: %w", err)
	}
	if proxyURL.Scheme == "https" {
		conn = tls.Client(conn, tlsConfig(base, proxyURL.Hostname(), nil))
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	err = connectTunnel(conn, proxyURL, target)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("proxy: %w", err)
	}
	return conn, nil
}

// connectTunnel sends the CONNECT request of an HTTP proxy.
func connectTunnel(conn net.Conn, proxyURL *url.URL, target string) error {
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: http.Header{}}
	if proxyURL.User != nil {
		password, _ := proxyURL.User.Password()
		login := proxyURL.User.Username() + ":" + password
		req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(login)))
	}
	if err := req.Write(conn); err != nil {
		return err
	}
	// The broker does not speak first, so the reader has nothing left over.
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("CONNECT %s: %s", target, resp.Status)
	}
	return nil
}

// wsConn is a websocket as a net.Conn: MQTT packets in binary messages.
type wsConn struct {
	ws      *websocket.Conn
	readMu  sync.Mutex
	writeMu sync.Mutex
	reader  io.Reader
}

// Read implements the method of the interface.
func (c *wsConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	for {
		if c.reader == nil {
			_, r, err := c.ws.NextReader()
			if err != nil {
				return 0, err
			}
			c.reader = r
		}
		n, err := c.reader.Read(p)
		if err == io.EOF {
			// the end of one message, not of the connection
			c.reader, err = nil, nil
			if n == 0 {
				continue
			}
		}
		return n, err
	}
}

// Write implements the method of the interface.
func (c *wsConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Close implements the method of the interface.
func (c *wsConn) Close() error { return c.ws.Close() }

// LocalAddr implements the method of the interface.
func (c *wsConn) LocalAddr() net.Addr { return c.ws.LocalAddr() }

// RemoteAddr implements the method of the interface.
func (c *wsConn) RemoteAddr() net.Addr { return c.ws.RemoteAddr() }

// SetDeadline implements the method of the interface.
func (c *wsConn) SetDeadline(t time.Time) error {
	if err := c.ws.SetReadDeadline(t); err != nil {
		return err
	}
	return c.ws.SetWriteDeadline(t)
}

// SetReadDeadline implements the method of the interface.
func (c *wsConn) SetReadDeadline(t time.Time) error { return c.ws.SetReadDeadline(t) }

// SetWriteDeadline implements the method of the interface.
func (c *wsConn) SetWriteDeadline(t time.Time) error { return c.ws.SetWriteDeadline(t) }
