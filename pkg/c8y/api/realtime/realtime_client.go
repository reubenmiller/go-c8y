package realtime

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/logattr"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/matcher"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/wsurl"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/statequeue"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/wsdial"
	"golang.org/x/net/publicsuffix"
)

// The client logs through ClientOptions.Logger (SetLogger), or the default
// logger (read when a message is logged) when none was given. Every message has
// the attribute component=realtime. The frames and the protocol steps are logged
// at debug level, the connection state and failures at info level and above.

const (
	// VERSION preferred Bayeux version
	VERSION = "1.0"

	// MINIMUM_VERSION supported Bayeux version
	MINIMUM_VERSION = "1.0"

	// MinimumRetryDelay is the minimum retry delay in milliseconds to wait before sending another /meta/connect message
	MinimumRetryDelay int64 = 500
)

const (
	// MaximumRetryInterval is the maximum interval (in seconds) between reconnection attempts
	MaximumRetryInterval int64 = 30

	// MinimumRetryInterval is the minimum interval (in seconds) between reconnection attempts
	MinimumRetryInterval int64 = 5

	// RetryBackoffFactor is the backoff factor applied to the retry interval for every unsuccessful reconnection attempt.
	// i.e. the next retry interval is calculated as follows
	// interval = MinimumRetryInterval
	// interval = Min(MaximumRetryInterval, interval * RetryBackoffFactor)
	RetryBackoffFactor float64 = 1.5
)

const (
	writeWait = 10 * time.Second

	pongWait = 60 * time.Second

	pingPeriod = (pongWait * 9) / 10
)

// State is the state of the connection of the realtime client, see
// [ClientOptions.OnStateChange]. It is [stream.State], the type which the
// Notification 2.0 client uses too (an alias), so one handler serves both.
type State = stream.State

// The values of [State], the same as the ones of package stream.
const (
	// StateConnected means the websocket is open and the subscriptions are
	// active: after the handshake of the first connect, and after a reconnect
	// once the server answered the channels that were active.
	StateConnected = stream.StateConnected
	// StateReconnecting means the connection dropped and the client will try
	// again. The error of the callback is the cause.
	StateReconnecting = stream.StateReconnecting
	// StateRejected means the client stopped for good: the platform rejected
	// the handshake or the websocket upgrade of a reconnect ([ErrHandshakeFailed]),
	// or advised not to reconnect ([ErrServerNoReconnect]).
	StateRejected = stream.StateRejected
	// StateClosed means the caller closed the client.
	StateClosed = stream.StateClosed
)

// Client allows connecting to a Bayeux server and subscribing to channels.
//
// The client starts no goroutine until the first Connect. Close stops them all,
// including a reconnect which is waiting for its next try; a later Connect
// starts them again. Reconnects are automatic and one at a time. Messages which
// the server publishes while the client reconnects are not delivered: see
// [Client.SetOnStateChange] to catch up. A subscription which the platform
// rejects is reported as a *[SubscribeError].
type Client struct {
	mtx        sync.RWMutex
	url        *url.URL
	c8yURL     *url.URL
	clientID   string
	cancel     context.CancelFunc // stops the worker
	workerDone chan struct{}
	messages   chan *Message
	connected  bool
	dialer     *websocket.Dialer
	ws         *websocket.Conn
	extension  any
	// extMu guards extension and extensionExplicit (the handshake is built
	// while mtx is held, so it needs its own lock).
	extMu         sync.Mutex
	requestID     uint64
	requestHeader http.Header

	// connector, when set, opens the websocket (TLS, proxy, authorization and
	// dry run come from it) instead of dialer. See SetConnector.
	connector wsdial.Connector
	// extensionExplicit is set when the Bayeux authentication was set with
	// SetBearerToken or SetXSRFToken: the connector then no longer replaces it.
	extensionExplicit bool
	// reconnectCtx carries the values (not the cancellation) of the context
	// given to ConnectContext, for automatic reconnects.
	reconnectCtx context.Context
	ctxMu        sync.Mutex

	send chan *request

	hub *hub

	// lifeMu guards life, the goroutines started by the first connect (the hub,
	// the write handler and a reconnect loop) and stopped by Close.
	lifeMu sync.Mutex
	life   *lifecycle
	// connectSem lets one connect attempt run at a time.
	connectSem chan struct{}
	// reconnecting is set while a reconnect loop runs, so there is only one.
	reconnecting atomic.Bool
	// retryInterval is the first interval between reconnect attempts.
	retryInterval time.Duration
	// replyTimeout is how long a request waits for the answer of the platform.
	replyTimeout time.Duration

	// pendingRequests holds the *call of every request which waits for its
	// reply, by message id. The read loop completes and removes it.
	pendingRequests sync.Map

	// fatalErr is set when the client stopped permanently, see Err
	fatalErr error

	// logger is the logger of this client, see SetLogger. nil uses
	// slog.Default().
	logger atomic.Pointer[slog.Logger]

	// onState is the state callback, see SetOnStateChange; states delivers the
	// state changes to it.
	onState atomic.Pointer[stateHandler]
	states  statequeue.Queue
	// stateMu makes the check that a lifecycle is still running and the report
	// of its state one step, so Close cannot report StateClosed between them
	// (which would put a StateConnected after StateClosed), see emitLive.
	stateMu sync.Mutex
}

// stateHandler wraps the state callback so it can be stored atomically.
type stateHandler struct {
	fn func(State, error)
}

// lifecycle is one run of the goroutines of a client: from the first connect to
// Close.
type lifecycle struct {
	// done is closed by Close.
	done     chan struct{}
	wg       sync.WaitGroup
	stopOnce sync.Once
}

func (l *lifecycle) isDone() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

// stoppedLife is the lifecycle of a client which was not connected yet.
func stoppedLife() *lifecycle {
	l := &lifecycle{done: make(chan struct{})}
	close(l.done)
	l.stopOnce.Do(func() {})
	return l
}

// Message is the type delivered to subscribers.
type Message struct {
	Channel      string       `json:"channel"`
	Payload      RealtimeData `json:"data,omitempty"`
	ID           string       `json:"id,omitempty"`
	ClientID     string       `json:"clientId,omitempty"`
	Extension    any          `json:"ext,omitempty"`
	Advice       *advice      `json:"advice,omitempty"`
	Successful   bool         `json:"successful,omitempty"`
	Subscription string       `json:"subscription,omitempty"`
	// Error is the error text of a Bayeux reply (for example
	// "403::Handshake denied"). The platform sends none for a rejected
	// subscription to an id that does not exist.
	Error string `json:"error,omitempty"`
}

// RealtimeData contains the websocket frame data
type RealtimeData struct {
	RealtimeAction string          `json:"realtimeAction,omitempty"`
	Data           jsondoc.JSONDoc `json:"data,omitempty"`
}

// MarshalJSON writes the frame data. An empty frame is written as {}: the
// zero value of the JSON document of the data can not be encoded as it is.
func (d RealtimeData) MarshalJSON() ([]byte, error) {
	out := struct {
		RealtimeAction string          `json:"realtimeAction,omitempty"`
		Data           json.RawMessage `json:"data,omitempty"`
	}{RealtimeAction: d.RealtimeAction}
	if raw := d.Data.Raw(); len(raw) > 0 {
		out.Data = json.RawMessage(raw)
	}
	return json.Marshal(out)
}

type request struct {
	Channel                  string          `json:"channel"`
	Data                     json.RawMessage `json:"data,omitempty"`
	ID                       string          `json:"id,omitempty"`
	ClientID                 string          `json:"clientId,omitempty"`
	Extension                any             `json:"ext,omitempty"`
	Version                  string          `json:"version,omitempty"`
	MinimumVersion           string          `json:"minimumVersion,omitempty"`
	SupportedConnectionTypes []string        `json:"supportedConnectionTypes,omitempty"`
	ConnectionType           string          `json:"connectionType,omitempty"`
	Subscription             string          `json:"subscription,omitempty"`
	Advice                   *advice         `json:"advice,omitempty"`
}

type advice struct {
	Reconnect string `json:"reconnect,omitempty"`
	Timeout   int64  `json:"timeout"` // don't use omitempty, otherwise timeout: 0 will be removed
	Interval  int64  `json:"interval,omitempty"`
}

// MetaMessage Bayeux message
type MetaMessage struct {
	Message
	Version                  string   `json:"version,omitempty"`
	MinimumVersion           string   `json:"minimumVersion,omitempty"`
	SupportedConnectionTypes []string `json:"supportedConnectionTypes,omitempty"`
	ConnectionType           string   `json:"connectionType,omitempty"`
	Timestamp                string   `json:"timestamp,omitempty"`
	Successful               bool     `json:"successful"`
	Subscription             string   `json:"subscription,omitempty"`
	Error                    string   `json:"error,omitempty"`
	Advice                   *advice  `json:"advice,omitempty"`
}

type c8yExtensionMessage struct {
	ComCumulocityAuthn comCumulocityAuthn `json:"com.cumulocity.authn"`
}

type comCumulocityAuthn struct {
	Token     string `json:"token,omitempty"`
	XSRFToken string `json:"xsrfToken,omitempty"`
}

func getC8yExtension(tenant, username, password string) c8yExtensionMessage {
	return c8yExtensionMessage{
		ComCumulocityAuthn: comCumulocityAuthn{
			// Always use the tenant name as prefix in the c8y username!!! This ensures you connect to the correct tenant!
			Token: base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s/%s:%s", tenant, username, password))),
		},
	}
}

func getC8yExtensionFromToken(token string) c8yExtensionMessage {
	return c8yExtensionMessage{
		ComCumulocityAuthn: comCumulocityAuthn{
			Token: token,
		},
	}
}

func getC8yExtensionFromXSRFToken(token string) c8yExtensionMessage {
	return c8yExtensionMessage{
		ComCumulocityAuthn: comCumulocityAuthn{
			// Always use the tenant name as prefix in the c8y username!!! This ensures you connect to the correct tenant!
			XSRFToken: token,
		},
	}
}

func getRealtimeURL(host string) (*url.URL, error) {
	c8yHost, err := wsurl.GetWebsocketURL(host, "cep/realtime")
	if err != nil {
		return nil, fmt.Errorf("invalid realtime host %q: %w", host, err)
	}
	return c8yHost, nil
}

// ErrMissingDialer is returned by Connect when the client has no websocket dialer.
var ErrMissingDialer = errors.New("realtime: missing websocket dialer")

// ErrHandshakeFailed is returned (and set as [Client.Err]) when the server rejects
// the handshake, usually because the tenant, username or password is wrong.
var ErrHandshakeFailed = errors.New("realtime: handshake failed (check the tenant, username and password)")

// ErrClientClosed is returned when a request is made on a client which was
// closed, and by the steps of a connect which Close interrupted.
var ErrClientClosed = errors.New("realtime: client is closed")

// ErrServerNoReconnect is set as [Client.Err] when the server advises that the
// client must neither retry nor handshake again.
var ErrServerNoReconnect = errors.New("realtime: server indicated that no retry or handshake should be done")

// ErrSubscriptionRejected is matched by errors.Is for the *[SubscribeError] of
// a subscription which the platform rejected: a /meta/subscribe reply without
// successful true, which the platform sends for the id of an object that does
// not exist or that the user may not read. The same request is rejected again,
// so retrying does not help.
var ErrSubscriptionRejected = errors.New("realtime: subscription rejected")

// SubscribeError is the error of a rejected subscription. Use errors.As to get
// it and errors.Is(err, [ErrSubscriptionRejected]) to recognize it:
//
//	var subErr *realtime.SubscribeError
//	if errors.As(err, &subErr) {
//		fmt.Println("the platform rejected", subErr.Channel)
//	}
type SubscribeError struct {
	// Channel is the channel (the pattern) the client subscribed to.
	Channel string
	// Message is the error text of the reply, empty when the platform sent none.
	Message string
}

// Error returns "realtime: subscription to <channel> rejected", followed by
// ": <message>" when the reply has a message.
func (e *SubscribeError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("realtime: subscription to %s rejected", e.Channel)
	}
	return fmt.Sprintf("realtime: subscription to %s rejected: %s", e.Channel, e.Message)
}

// Is matches [ErrSubscriptionRejected].
func (e *SubscribeError) Is(target error) bool { return target == ErrSubscriptionRejected }

// ConnectError is the error of a connect which could not open the websocket
// (connection refused, a rejected upgrade, a TLS failure, ...). Use
// errors.As to recognise it and errors.Unwrap (or the Err field) for the cause:
//
//	var connErr *realtime.ConnectError
//	if errors.As(err, &connErr) {
//		fmt.Println("could not open", connErr.URL, "because", connErr.Err)
//	}
//
// The errors which are not a connection failure (ErrMissingDialer, ErrDryRun)
// are not wrapped in it.
//
// The text of the error is for people, not for programs: do not match it, use
// errors.As and the fields.
type ConnectError struct {
	// URL is the websocket url which could not be opened.
	URL string
	// Err is the cause reported by the websocket dialer.
	Err error
	// StatusCode is the HTTP status of the answer to the websocket upgrade, or
	// 0 when the server did not answer (connection refused, a TLS failure, ...).
	StatusCode int
	// Message is the platform message of that answer (the "message" of its
	// error body, or the start of a body that is not JSON), or empty.
	Message string
}

// Error returns "realtime: failed to connect to <url>: <cause>". When the
// server answered the upgrade (StatusCode is not 0), it goes on with ": the
// websocket upgrade was answered with status <code>" and " (<message>)" when
// there is a message.
func (e *ConnectError) Error() string {
	text := fmt.Sprintf("realtime: failed to connect to %s: %v", e.URL, e.Err)
	if e.StatusCode == 0 {
		return text
	}
	text += ": the websocket upgrade was answered with status " + strconv.Itoa(e.StatusCode)
	if e.Message != "" {
		text += " (" + e.Message + ")"
	}
	return text
}

// Unwrap returns the cause, so errors.Is matches e.g. a context error.
func (e *ConnectError) Unwrap() error { return e.Err }

func errChan(err error) chan error {
	ch := make(chan error, 1)
	ch <- err
	close(ch)
	return ch
}

// Err returns the error which permanently stopped the client (for example a
// rejected handshake), or nil. When this happens the client stops its worker,
// closes the channels of all subscribers and reports the error from Connect and
// from pending acknowledgements. It never terminates the process.
func (c *Client) Err() error {
	c.mtx.RLock()
	defer c.mtx.RUnlock()
	return c.fatalErr
}

// fail records a permanent error, disconnects, stops the worker and releases the
// subscribers: their streams end with this error.
func (c *Client) fail(err error) {
	c.log().Error("Realtime client stopped", "err", err)
	life := c.currentLife()
	// The error and the report of StateRejected are one step for Close, which
	// reports StateClosed only without an error: one of the two is reported.
	c.stateMu.Lock()
	c.mtx.Lock()
	c.fatalErr = err
	c.connected = false
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.mtx.Unlock()
	if !life.isDone() {
		c.emit(StateRejected, err)
	}
	c.stateMu.Unlock()

	// Release subscribers. Done in a goroutine as the hub may be waiting for a
	// slow consumer; it gives up when the client is closed.
	go func() {
		select {
		case c.hub.closeAll <- struct{}{}:
		case <-life.done:
		}
	}()
}

// ClientOptions are the options of NewClient: the host, the credentials (a
// token, or a tenant, username and password), the size of the message channel,
// and how the websocket is opened (a Connector) and logged.
type ClientOptions struct {
	Host     string
	Tenant   string
	Username string
	Password string
	Token    string

	ChannelSize        int
	InsecureSkipVerify bool

	// Connector opens the websocket, for example an *api.Client (see
	// api.Client.Realtime). With a connector the client uses the connector's
	// TLS, proxy, authorization (read again for every connect and reconnect, so
	// refreshed tokens are used), request middleware and dry run handling; the
	// credentials above and InsecureSkipVerify are only used without one.
	Connector wsdial.Connector

	// Logger receives the log messages of the client. nil uses slog.Default()
	// (read when a message is logged). See Client.SetLogger.
	Logger *slog.Logger

	// OnStateChange, when set, is called at each change of the state of the
	// connection, see Client.SetOnStateChange.
	OnStateChange func(state State, err error)
}

// NewClient initializes a new Bayeux client and returns an error when
// opt.Host is not a valid host URL. It starts no goroutine: the first Connect
// does, and Close stops them.
func NewClient(wsDialer *websocket.Dialer, opt ClientOptions) (*Client, error) {
	if wsDialer == nil {
		// Default client ignores self signed certificates (to enable compatibility to the edge which uses self signed certs)
		wsDialer = &websocket.Dialer{
			Proxy:             http.ProxyFromEnvironment,
			HandshakeTimeout:  10 * time.Second,
			EnableCompression: false,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: opt.InsecureSkipVerify,
			},
		}
	}

	if opt.ChannelSize < 0 {
		opt.ChannelSize = 100
	}

	// Convert url to a websocket
	websocketURL, urlErr := getRealtimeURL(opt.Host)
	if urlErr != nil {
		return nil, urlErr
	}
	c8yURL, _ := url.Parse(opt.Host)

	client := &Client{
		url:       websocketURL,
		dialer:    wsDialer,
		connector: opt.Connector,
		messages:  make(chan *Message, opt.ChannelSize),

		c8yURL: c8yURL,

		send: make(chan *request),

		hub:           newHub(),
		life:          stoppedLife(),
		connectSem:    make(chan struct{}, 1),
		retryInterval: time.Duration(MinimumRetryInterval) * time.Second,
		replyTimeout:  defaultReplyTimeout,
	}
	if opt.Token != "" {
		client.extension = getC8yExtensionFromToken(opt.Token)
	} else {
		client.extension = getC8yExtension(opt.Tenant, opt.Username, opt.Password)
	}

	if opt.Logger != nil {
		client.SetLogger(opt.Logger.With("component", "realtime"))
	}
	client.SetOnStateChange(opt.OnStateChange)

	return client, nil
}

// SetConnector sets the connector used to open the websocket (see
// ClientOptions.Connector). nil goes back to the client's own dialer.
func (c *Client) SetConnector(connector wsdial.Connector) {
	c.mtx.Lock()
	c.connector = connector
	c.mtx.Unlock()
}

// SetRequestHeader sets the header to use when establishing the realtime connection.
func (c *Client) SetRequestHeader(header http.Header) {
	c.requestHeader = header
}

// SetCookies sets the cookies used for outgoing requests
func (c *Client) SetCookies(cookies []*http.Cookie) error {
	if c.dialer == nil {
		return fmt.Errorf("dialer is nil")
	}

	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return fmt.Errorf("failed to create cookie jar: %w", err)
	}
	jar.SetCookies(c.c8yURL, cookies)
	c.dialer.Jar = jar
	return nil
}

// SetXSRFToken set the token required for authentication via OAUTH
func (c *Client) SetXSRFToken(token string) {
	c.extMu.Lock()
	c.extension = getC8yExtensionFromXSRFToken(token)
	c.extensionExplicit = true
	c.extMu.Unlock()
}

// SetBearerToken set the token required for authentication via OAUTH
func (c *Client) SetBearerToken(token string) {
	c.extMu.Lock()
	c.extension = getC8yExtensionFromToken(token)
	c.extensionExplicit = true
	c.extMu.Unlock()
}

// SetLogger configures a custom logger for this client instance.
// This allows users to:
// - Use a custom slog.Handler (e.g., to write to a file or change format)
// - Add additional context attributes to all realtime logs
// - Disable logging by passing slog.New(slog.NewTextHandler(io.Discard, nil))
//
// Example - Add custom attributes:
//
//	customLogger := slog.Default().With("service", "my-app", "client_id", "abc123")
//	rt.SetLogger(customLogger)
//
// Example - Disable logging:
//
//	rt.SetLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
//
// The api.Client sets the logger it was created with (api.ClientOptions.Logger)
// on its realtime client.
func (c *Client) SetLogger(l *slog.Logger) {
	c.logger.Store(l)
}

// SetOnStateChange sets the function which gets the state of the connection
// (see ClientOptions.OnStateChange); nil removes it. The client that
// api.Client.Realtime creates is set the same way as with SetLogger. Set it
// before the first connect: a function set later gets the next change.
//
// The function is called with:
//
//   - [StateConnected] after the handshake of the first connect, and after a
//     reconnect once the channels that were active have been answered again, so
//     a caller that lists what it missed on StateConnected does not miss an
//     event created after that list;
//   - [StateReconnecting] and the cause when the connection dropped and the
//     client will try again;
//   - [StateRejected] and the error when the client stopped for good: the
//     handshake was rejected ([ErrHandshakeFailed]), the platform rejected the
//     websocket upgrade of a reconnect (the error wraps [ErrHandshakeFailed] and
//     names the HTTP status and the message of the platform), or advised not to
//     reconnect ([ErrServerNoReconnect]);
//   - [StateClosed] after Close.
//
// The calls are serialized and in order, but run in a goroutine of their own,
// so a callback may call methods of the client, Close included. Return quickly:
// the next call waits for it. SubscribeStream reports no state: it returns its
// error.
//
// The client holds one function. A second call replaces the function of the
// first, and a nil fn removes it.
func (c *Client) SetOnStateChange(fn func(state State, err error)) {
	if fn == nil {
		c.onState.Store(nil)
		return
	}
	c.onState.Store(&stateHandler{fn: fn})
}

// emit reports a state change to the state callback, if any.
func (c *Client) emit(state State, err error) {
	if h := c.onState.Load(); h != nil {
		c.states.Emit(h.fn, state, err, true)
	}
}

// emitLive reports a state change of the lifecycle l unless l was closed. Close
// reports StateClosed under the same lock after it ended l, so no state of l
// follows StateClosed.
func (c *Client) emitLive(l *lifecycle, state State, err error) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if !l.isDone() {
		c.emit(state, err)
	}
}

// log returns the logger for this client instance. Without a configured logger
// it is the default logger with the attribute component=realtime.
func (c *Client) log() *slog.Logger {
	if c == nil {
		return slog.Default().With("component", "realtime")
	}
	if l := c.logger.Load(); l != nil {
		return l
	}
	return slog.Default().With("component", "realtime")
}

// Connect performs a handshake with the server and will repeatedly initiate a
// websocket connection until `Close` is called on the client.
//
// Connect is ConnectContext with context.Background().
func (c *Client) Connect() error {
	return c.ConnectContext(context.Background())
}

// ConnectContext is like Connect, and ctx also controls the connection: when it
// is cancelled (or its deadline passes) while connecting or waiting for the
// handshake, the attempt is aborted, the client is closed and ctx's error is
// returned.
//
// With a connector (see ClientOptions.Connector) ctx also selects the
// credentials and options of the connection, like for an HTTP call:
// api.WithTenant, api.WithAuth, api.WithExtraHeaders and so on. Automatic
// reconnects after a lost connection use the values of ctx but not its
// cancellation, so a short-lived ctx can be used to connect. They read the
// connector's authorization again, so a token refreshed since is used.
//
// Dry run: when the connector is in dry run (api.WithDryRun) nothing is connected
// and ConnectContext returns an error for which errors.Is(err,
// wsdial.ErrDryRun) is true; wsdial.DryRunRequest(err) is the upgrade request.
func (c *Client) ConnectContext(ctx context.Context) error {
	return c.connectContext(ctx, nil)
}

// connectContext is ConnectContext. The reconnect loop passes the lifecycle it
// belongs to as expect: it must not start a client which was closed meanwhile.
func (c *Client) connectContext(ctx context.Context, expect *lifecycle) error {
	if ctx == nil {
		ctx = context.Background()
	}
	// One connect attempt at a time: a second caller waits for the first one and
	// then finds the client connected.
	var gone <-chan struct{}
	if expect != nil {
		gone = expect.done
	}
	select {
	case c.connectSem <- struct{}{}:
		defer func() { <-c.connectSem }()
	case <-ctx.Done():
		return ctx.Err()
	case <-gone:
		return ErrClientClosed
	}

	if c.IsConnected() {
		return nil
	}
	if expect == nil {
		c.ctxMu.Lock()
		c.reconnectCtx = context.WithoutCancel(ctx)
		c.ctxMu.Unlock()
	}

	if err := c.waitConnect(ctx, c.connect(ctx, expect)); err != nil {
		return err
	}
	// The handshake is answered asynchronously. A rejected handshake
	// stops the client, so check before sending any further request.
	if err := c.Err(); err != nil {
		return err
	}

	if err := c.waitConnect(ctx, c.getAdvice()); err != nil {
		return err
	}
	if expect == nil {
		// The first connect. A reconnect reports the state when the channels
		// are active again, see reconnect.
		c.emitLive(c.currentLife(), StateConnected, nil)
	}
	return nil
}

// waitConnect waits for the result of a connect step. When ctx ends first the
// client is closed and the step's channel is drained so its goroutine can exit.
func (c *Client) waitConnect(ctx context.Context, ch chan error) error {
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		go func() { <-ch }()
		_ = c.Close()
		return ctx.Err()
	}
}

func (c *Client) connectionContext() context.Context {
	// own lock: the handshake is built while mtx is held
	c.ctxMu.Lock()
	defer c.ctxMu.Unlock()
	if c.reconnectCtx != nil {
		return c.reconnectCtx
	}
	return context.Background()
}

// dial opens the websocket with the connector, or with the client's dialer. On
// a refused upgrade the response (with the start of its body) is returned next
// to the error.
func (c *Client) dial(ctx context.Context) (*websocket.Conn, *http.Response, error) {
	c.mtx.RLock()
	connector := c.connector
	dialer := c.dialer
	c.mtx.RUnlock()

	if connector != nil {
		ws, resp, err := connector.DialWebsocket(ctx, c.url.String(), c.requestHeader)
		if err != nil {
			return nil, resp, err
		}
		c.useAuthorization(resp)
		return ws, resp, nil
	}
	if dialer == nil {
		return nil, nil, ErrMissingDialer
	}
	ws, resp, err := dialer.DialContext(ctx, c.url.String(), c.requestHeader)
	return ws, resp, err
}

// useAuthorization derives the Bayeux authentication of the handshake from the
// Authorization header the connection was opened with, so the handshake uses
// the credentials of that connection (a refreshed token, not a snapshot).
func (c *Client) useAuthorization(resp *http.Response) {
	if resp == nil || resp.Request == nil {
		return
	}
	c.useAuthorizationValue(resp.Request.Header.Get("Authorization"))
}

func (c *Client) useAuthorizationValue(authz string) {
	scheme, value, ok := strings.Cut(authz, " ")
	if !ok || value == "" {
		return
	}
	c.extMu.Lock()
	defer c.extMu.Unlock()
	if c.extensionExplicit {
		return
	}
	switch strings.ToLower(scheme) {
	case "bearer":
		c.extension = getC8yExtensionFromToken(value)
	case "basic":
		// The Bayeux token of basic auth is the base64 "tenant/user:password"
		c.extension = getC8yExtensionFromToken(value)
	}
}

func (c *Client) getClientID() string {
	c.mtx.RLock()
	defer c.mtx.RUnlock()
	return c.clientID
}

// IsConnected returns true if the websocket is connected
func (c *Client) IsConnected() bool {
	c.mtx.RLock()
	isConnected := c.connected
	c.mtx.RUnlock()
	return isConnected
}

// Close notifies the Bayeux server of the intent to disconnect, stops the
// goroutines of the client (the hub, the write handler, the worker and a
// reconnect loop, also one which is waiting for its next try) and waits for
// them. The streams of the client end. It is idempotent and safe to call from
// any goroutine; a later Connect starts the client again.
func (c *Client) Close() error {
	l := c.currentLife()
	l.stopOnce.Do(func() {
		c.shutdown(l)
		c.stateMu.Lock()
		if c.Err() == nil {
			// not after a rejection, which reported StateRejected
			c.emit(StateClosed, nil)
		}
		c.stateMu.Unlock()
	})
	l.wg.Wait()
	return nil
}

func (c *Client) currentLife() *lifecycle {
	c.lifeMu.Lock()
	defer c.lifeMu.Unlock()
	return c.life
}

// start starts the hub and the write handler if they are not running. A
// non-nil expect is the lifecycle the caller belongs to; when it is not the
// running one (the client was closed meanwhile) start returns ErrClientClosed.
func (c *Client) start(expect *lifecycle) (*lifecycle, error) {
	c.lifeMu.Lock()
	defer c.lifeMu.Unlock()
	if expect != nil && (c.life != expect || expect.isDone()) {
		return nil, ErrClientClosed
	}
	if !c.life.isDone() {
		return c.life, nil
	}
	l := &lifecycle{done: make(chan struct{})}
	c.life = l
	l.wg.Add(2)
	go func() {
		defer l.wg.Done()
		c.hub.run(l.done)
	}()
	go func() {
		defer l.wg.Done()
		c.writeHandler(l)
	}()
	return l, nil
}

// shutdown stops the goroutines of the lifecycle l.
func (c *Client) shutdown(l *lifecycle) {
	// The connection is closed on purpose: the worker must not reconnect.
	c.mtx.Lock()
	c.connected = false
	hasConnection := c.ws != nil
	c.mtx.Unlock()

	if hasConnection {
		// Tell the server, through the write handler, which is still running.
		select {
		case c.send <- &request{ID: c.nextMessageID(), Channel: "/meta/disconnect", ClientID: c.getClientID()}:
		case <-time.After(2 * time.Second):
		}
	}

	c.lifeMu.Lock()
	close(l.done)
	c.lifeMu.Unlock()

	// The write handler finishes the message it writes, then returns; the hub
	// closes the channels of the streams of the SDK; the reconnect loop returns.
	l.wg.Wait()
	c.stopWorker()
}

// stopWorker stops the worker and waits for it, which closes the websocket.
func (c *Client) stopWorker() {
	c.mtx.Lock()
	cancel, done := c.cancel, c.workerDone
	c.cancel, c.workerDone = nil, nil
	c.mtx.Unlock()
	if cancel != nil {
		c.log().Debug("Stopping worker")
		cancel()
	}
	if done != nil {
		<-done
	}
}

// conn returns the current websocket, or nil.
func (c *Client) conn() *websocket.Conn {
	c.mtx.RLock()
	defer c.mtx.RUnlock()
	return c.ws
}

// call is a request which waits for its reply. The read loop completes it.
type call struct {
	req *request
	// done is closed when the reply was read; err is set before that.
	done chan struct{}
	err  error
}

// sendRequest hands a message to the write handler. It returns ErrClientClosed
// when the client is closed (or was never connected) instead of waiting.
func (c *Client) sendRequest(r *request) error {
	_, err := c.sendCall(r)
	return err
}

// sendCall is sendRequest and returns the call which the reply of the server
// completes. The call is registered before the message is sent, so a reply
// which is read at once is not missed.
func (c *Client) sendCall(r *request) (*call, error) {
	cl := &call{req: r, done: make(chan struct{})}
	if r.ID != "" {
		c.pendingRequests.Store(r.ID, cl)
	}
	l := c.currentLife()
	select {
	case c.send <- r:
		return cl, nil
	case <-l.done:
		c.pendingRequests.Delete(r.ID)
		return nil, ErrClientClosed
	}
}

// completeCall completes the call of the message id with err, and removes it.
func (c *Client) completeCall(id string, err error) {
	if v, ok := c.pendingRequests.LoadAndDelete(id); ok {
		cl := v.(*call)
		cl.err = err
		close(cl.done)
	}
}

// completeAllCalls completes every pending call with err.
func (c *Client) completeAllCalls(err error) {
	c.pendingRequests.Range(func(key, _ any) bool {
		c.completeCall(key.(string), err)
		return true
	})
}

// Disconnect sends a disconnect signal to the server and closes the websocket
func (c *Client) Disconnect() error {
	return c.disconnect()
}

func (c *Client) disconnect() error {
	message := &request{
		ID:       c.nextMessageID(),
		Channel:  "/meta/disconnect",
		ClientID: c.getClientID(),
	}

	// Change to disconnected state, as the server will not send a reply upon receiving the /meta/disconnect command
	c.mtx.Lock()
	c.connected = false
	c.mtx.Unlock()
	return c.sendRequest(message)
}

// startReconnect starts the loop which restores a lost connection. There is one
// at a time: a second request while one runs returns at once. Close stops the
// loop, also while it waits for its next try.
func (c *Client) startReconnect(l *lifecycle, cause error) {
	if !c.reconnecting.CompareAndSwap(false, true) {
		return
	}
	c.lifeMu.Lock()
	if c.life != l || l.isDone() {
		c.lifeMu.Unlock()
		c.reconnecting.Store(false)
		return
	}
	l.wg.Add(1)
	c.lifeMu.Unlock()

	go func() {
		defer l.wg.Done()
		defer c.reconnecting.Store(false)
		c.reconnect(l, cause)
	}()
}

func (c *Client) reconnect(l *lifecycle, cause error) {
	// Stop the worker of the lost connection.
	c.stopWorker()
	c.emitLive(l, StateReconnecting, cause)

	c.mtx.Lock()
	c.connected = false
	connector := c.connector
	c.mtx.Unlock()

	// The connection was lost: do not reconnect with a cached token the server
	// may have revoked or expired.
	if connector != nil {
		invalidateAuthorization(connector)
	}

	// The replies of the lost connection will not come: end the wait of the
	// pending requests (a subscription is sent again after the reconnect).
	c.completeAllCalls(nil)

	interval := c.retryInterval
	for {
		c.log().LogAttrs(context.Background(), slog.LevelInfo, "Retrying", logattr.Duration("retryIn", interval))
		timer := time.NewTimer(interval)
		select {
		case <-timer.C:
		case <-l.done:
			timer.Stop()
			return
		}

		err := c.connectContext(c.connectionContext(), l)
		if err == nil {
			break
		}
		if errors.Is(err, ErrClientClosed) || c.Err() != nil {
			// closed, or stopped for good (for example a rejected handshake):
			// the subscribers were released with the error
			return
		}
		if rejection := rejectedUpgrade(err); rejection != nil {
			// Retrying would be refused again: stop and tell why.
			c.fail(rejection)
			return
		}
		c.log().Info("Failed to get advice from server", "err", err)
		interval = min(time.Duration(MaximumRetryInterval)*time.Second, time.Duration(RetryBackoffFactor*float64(interval)))
	}

	c.log().Info("Established connection, any subscriptions will be also be resubmitted")

	c.reactivateSubscriptions()
	c.emitLive(l, StateConnected, nil)
}

// rejectedUpgrade returns the error which ends the client when err is a
// websocket upgrade which the platform refused for good (401, 403 or 404), and
// nil for any other failure, which the reconnect loop retries (a dropped
// connection, a timeout, a 5xx). The error wraps ErrHandshakeFailed and the
// *ConnectError, and its text has the HTTP status and the message of the
// platform (the text of the *ConnectError, once).
func rejectedUpgrade(err error) error {
	var connErr *ConnectError
	if !errors.As(err, &connErr) {
		return nil
	}
	switch connErr.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
	default:
		return nil
	}
	return fmt.Errorf("%w: %w", ErrHandshakeFailed, connErr)
}

// connect opens a websocket to cumulocity and sends the handshake.
func (c *Client) connect(ctx context.Context, expect *lifecycle) chan error {
	c.log().Debug("Establishing connection", "url", c.url.String())
	ws, resp, err := c.dial(ctx) //nolint:bodyclose // wsdial.UpgradeFailure reads and closes the body of a refused upgrade

	if err != nil {
		if errors.Is(err, ErrMissingDialer) || errors.Is(err, wsdial.ErrDryRun) {
			return errChan(err)
		}
		connErr := &ConnectError{URL: c.url.String(), Err: err}
		connErr.StatusCode, connErr.Message = wsdial.UpgradeFailure(resp)
		return errChan(connErr)
	}

	// The first connect starts the hub and the write handler.
	life, err := c.start(expect)
	if err != nil {
		_ = ws.Close()
		return errChan(err)
	}

	// A worker of an earlier attempt which was not finished is replaced.
	c.stopWorker()

	workerCtx, cancel := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	c.mtx.Lock()
	c.fatalErr = nil
	c.ws = ws
	c.cancel = cancel
	c.workerDone = workerDone
	c.mtx.Unlock()
	go c.worker(workerCtx, ws, workerDone, life)

	return c.handshake(false)
}

// worker reads the websocket until ctx ends, then closes it.
func (c *Client) worker(ctx context.Context, ws *websocket.Conn, workerDone chan struct{}, life *lifecycle) {
	defer close(workerDone)

	ws.SetPongHandler(func(string) error {
		ws.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		c.readLoop(ctx, ws, life)
	}()

	<-ctx.Done()
	_ = ws.Close()
	<-readerDone
}

// readLoop handles the frames of the websocket until it fails.
func (c *Client) readLoop(ctx context.Context, ws *websocket.Conn, life *lifecycle) {
	for {
		messages := []Message{}

		err := ws.ReadJSON(&messages)

		if err != nil {
			if ctx.Err() != nil || !c.IsConnected() {
				// A close that was asked for is not worth an Info record.
				c.log().Debug("ws ReadJSON", "err", err, "message", messages)
				c.log().Debug("Connection has been closed by the client")
				return
			}
			c.log().Info("ws ReadJSON", "err", err, "message", messages)
			c.log().Info("Handling connection error. You need to reconnect")

			c.startReconnect(life, err)
			return
		}

		for _, message := range messages {
			// result is what the caller waiting for this reply gets
			var rejected error
			if strings.HasPrefix(message.Channel, "/meta") {
				if messageText, err := json.Marshal(message); err == nil {
					c.log().Debug("ws (recv)", "channel", message.Channel, "text", messageText)
				}
			}

			switch channelType := message.Channel; channelType {
			case "/meta/handshake":
				if message.Successful {
					c.mtx.Lock()
					c.clientID = message.ClientID
					c.connected = true
					c.mtx.Unlock()
				} else {
					c.log().Error("No clientID present in handshake. Check that the tenant, username and password is correct", "message", message)
					c.fail(ErrHandshakeFailed)
				}

			case "/meta/subscribe":
				if message.Successful {
					c.log().Debug("Successfully subscribed to channel", "value", message.Subscription)
				} else {
					c.log().Debug("Failed to subscribe to channel", "value", message.Subscription)
					rejected = &SubscribeError{Channel: c.subscribedChannel(message), Message: message.Error}
				}

			case "/meta/unsubscribe":
				if message.Successful {
					c.log().Debug("Successfully unsubscribed to channel", "value", message.Subscription)
				}

			case "/meta/connect":
				c.handleConnectMeta(message)

			case "/meta/disconnect":
				if message.Successful {
					c.log().Debug("Successfully disconnected with server")
				}

			default:
				// Data package received
				message.Payload.Data = jsondoc.New(message.Payload.Data.Bytes())
				select {
				case c.hub.broadcast <- &message:
				case <-ctx.Done():
					return
				case <-life.done:
					return
				}
			}

			// remove the message from the queue and end the wait for its reply
			if message.ID != "" {
				c.log().Debug("Removing message from pending requests", "id", message.ID)
				if rejected == nil {
					rejected = c.Err()
				}
				c.completeCall(message.ID, rejected)
				c.logRemainingResponses()
			}
		}
	}
}

// subscribedChannel returns the channel a /meta/subscribe reply is for: the one
// of the reply, or else the one of the request it answers.
func (c *Client) subscribedChannel(reply Message) string {
	if reply.Subscription != "" {
		return reply.Subscription
	}
	if v, ok := c.pendingRequests.Load(reply.ID); ok {
		return v.(*call).req.Subscription
	}
	return ""
}

// handleConnectMeta handles a /meta/connect reply.
// https://docs.cometd.org/current/reference/
func (c *Client) handleConnectMeta(message Message) {
	wasConnected := c.IsConnected()
	connected := message.Successful

	if message.Advice != nil {
		retryDelay := message.Advice.Interval
		if retryDelay <= 0 {
			// Minimum retry delay
			retryDelay = MinimumRetryDelay
		}
		switch message.Advice.Reconnect {
		case "handshake":
			c.log().Debug("Scheduling sending of new handshake to server with a small delay", "delay_ms", retryDelay)
			time.AfterFunc(time.Duration(retryDelay)*time.Millisecond, func() {
				c.handshake(true)
			})
		case "retry":
			c.log().Debug("Resending /meta/connect heartbeat after a small delay", "delay_ms", retryDelay)
			time.AfterFunc(time.Duration(retryDelay)*time.Millisecond, func() {
				c.sendMeta()
			})
		case "none":
			// Do not attempt to retry or send a handshake as it must respect the servers response
			c.fail(ErrServerNoReconnect)
		}
		// Server indicated that a handshake should be sent again
		return
	}

	if !wasConnected && connected {
		// Reconnected
	} else if wasConnected && !connected {
		// Disconnected
		c.disconnect()
	} else if connected {
		// New connection
		c.mtx.Lock()
		c.connected = true
		c.mtx.Unlock()

		go c.sendMeta()
	}
}

// handshake sends /meta/handshake. When renew is set (the server asked for a new
// handshake on a connection which is kept) the authorization is read again from
// the connector first: the token of the connection may have expired since.
func (c *Client) handshake(renew bool) chan error {
	if renew {
		c.renewExtension()
	}
	message := &request{
		ID:                       c.nextMessageID(),
		Channel:                  "/meta/handshake",
		Version:                  VERSION,
		MinimumVersion:           MINIMUM_VERSION,
		SupportedConnectionTypes: []string{"websocket", "long-polling"},
		Extension:                c.currentExtension(),
		Advice: &advice{
			Interval:  0,
			Timeout:   60000,
			Reconnect: "retry",
		},
	}

	cl, err := c.sendCall(message)
	if err != nil {
		return errChan(err)
	}
	return c.waitCall(cl)
}

// invalidateAuthorization asks the connector to drop a cached token, so the
// next connection does not reuse a token which the server may have revoked or
// expired.
func invalidateAuthorization(connector wsdial.Connector) {
	if inv, ok := connector.(interface{ InvalidateToken() }); ok {
		inv.InvalidateToken()
	}
}

// renewExtension reads the current authorization from the connector.
func (c *Client) renewExtension() {
	c.mtx.RLock()
	connector := c.connector
	c.mtx.RUnlock()
	if connector == nil {
		return
	}
	invalidateAuthorization(connector)
	header, err := connector.WebsocketHeader(c.connectionContext())
	if err != nil {
		c.log().Warn("Could not renew the authorization for the handshake", "err", err)
		return
	}
	c.useAuthorizationValue(header.Get("Authorization"))
}

func (c *Client) currentExtension() any {
	c.extMu.Lock()
	defer c.extMu.Unlock()
	return c.extension
}

func (c *Client) sendMeta() error {
	if c.conn() == nil {
		return fmt.Errorf("websocket is nil")
	}
	message := &request{
		ID:             c.nextMessageID(),
		Channel:        "/meta/connect",
		ConnectionType: "websocket",
		ClientID:       c.getClientID(),
	}

	return c.sendRequest(message)
}

func (c *Client) getAdvice() chan error {
	clientID := c.getClientID()
	message := &request{
		ID:             c.nextMessageID(),
		Channel:        "/meta/connect",
		ConnectionType: "websocket",
		ClientID:       clientID,
		Advice: &advice{
			Timeout: 0,
		},
	}

	cl, err := c.sendCall(message)
	if err != nil {
		return errChan(err)
	}
	return c.waitCall(cl)
}

func getRealtimeID(id ...string) string {
	if len(id) > 0 {
		return id[0]
	}
	return "*"
}

// Alarms subscribes to events on alarms objects from the CEP realtime engine
func Alarms(id ...string) string {
	return "/alarms/" + getRealtimeID(id...)
}

// AlarmsWithChildren subscribes to events on alarms (including children) objects from the CEP realtime engine
func AlarmsWithChildren(id ...string) string {
	return "/alarmsWithChildren/" + getRealtimeID(id...)
}

// Events subscribes to events on event objects from the CEP realtime engine
func Events(id ...string) string {
	return "/events/" + getRealtimeID(id...)
}

// ManagedObjects subscribes to events on managed objects from the CEP realtime engine
func ManagedObjects(id ...string) string {
	return "/managedobjects/" + getRealtimeID(id...)
}

// Measurements subscribes to events on measurement objects from the CEP realtime engine
func Measurements(id ...string) string {
	return "/measurements/" + getRealtimeID(id...)
}

// Operations subscribes to events on operations objects from the CEP realtime engine
func Operations(id ...string) string {
	return "/operations/" + getRealtimeID(id...)
}

// Subscribe setup a subscription to the given element
// The subscription will be automatically cancelled when the context is cancelled or times out
//
// The client must be connected. Messages are delivered to out in order; the
// hub waits for out when it is full, so read it or cancel ctx. The client
// closes out when it fails for good; Close of the client leaves it open.
func (c *Client) Subscribe(ctx context.Context, pattern string, out chan<- *Message) chan error {
	_, errCh := c.subscribe(ctx, pattern, out, false)
	return errCh
}

// subscribe is Subscribe, and returns the subscription so the caller can
// remove just this one (nil when the pattern is invalid). internal marks a
// channel of the SDK, which the hub closes when the client is closed. The returned channel
// delivers the acknowledgement of the server once, then closes.
func (c *Client) subscribe(ctx context.Context, pattern string, out chan<- *Message, internal bool) (*subscription, chan error) {
	c.log().Debug("Subscribing to pattern", "value", pattern)

	glob, err := matcher.Compile(pattern)
	if err != nil {
		close(out)
		return nil, errChan(fmt.Errorf("invalid pattern: %w", err))
	}

	message := &request{
		ID:             c.nextMessageID(),
		Channel:        "/meta/subscribe",
		Subscription:   pattern,
		ConnectionType: "websocket",
		ClientID:       c.getClientID(),
	}

	sub := c.hub.add(glob, out, internal)
	cl, err := c.sendCall(message)
	if err != nil {
		c.hub.remove(sub)
		return sub, errChan(err)
	}

	life := c.currentLife()
	pending := c.waitCall(cl)
	ack := make(chan error, 1)

	// Monitor the context for the lifetime of the subscription. A stream which
	// is closed releases its subscription and unsubscribes itself.
	go func() {
		select {
		case err, ok := <-pending:
			rejected := errors.Is(err, ErrSubscriptionRejected)
			if rejected {
				// The platform will reject it again: do not send it again
				// after a reconnect. It is removed before the caller knows.
				c.hub.remove(sub)
			}
			if ok {
				ack <- err
			}
			close(ack)
			if !ok || err != nil {
				// Subscription failed or channel closed with error. The caller
				// gets a rejection, it is not logged as a warning.
				if err != nil && !rejected {
					c.log().Warn("Subscription failed", "pattern", pattern, "err", err)
				}
				return
			}
			// Subscription succeeded - continue to monitor context below
			c.log().Debug("Subscription acknowledged successfully", "pattern", pattern)
		case <-ctx.Done():
			// Context canceled before subscription completes
			close(ack)
			c.log().Debug("Context cancelled before subscription completed", "pattern", pattern, "err", ctx.Err()) //nolint:misspell // log text kept as it is
			c.unsubscribeAndWait(sub, life)
			return
		case <-sub.done:
			close(ack)
			return
		case <-life.done:
			close(ack)
			return
		}

		// Subscription is now active - monitor context for the lifetime of the subscription
		select {
		case <-ctx.Done():
			c.log().Debug("Context cancelled, unsubscribing", "pattern", pattern, "err", ctx.Err()) //nolint:misspell // log text kept as it is
			c.unsubscribeAndWait(sub, life)
		case <-sub.done:
		case <-life.done:
		}
	}()

	return sub, ack
}

// unsubscribeAndWait removes the subscription and waits (a few seconds at
// most) for the server to answer.
func (c *Client) unsubscribeAndWait(sub *subscription, life *lifecycle) {
	select {
	case <-c.unsubscribe(sub):
		c.log().Debug("Successfully unsubscribed", "pattern", sub.glob.String())
	case <-time.After(5 * time.Second):
		c.log().Warn("Unsubscribe timed out", "pattern", sub.glob.String())
	case <-life.done:
	}
}

// reactivateSubscriptions sends subscription messages to the Bayeux server for
// each active subscription currently set in the client and waits for the
// answers. A channel which the platform rejects now ends the streams of its
// pattern with the *[SubscribeError].
func (c *Client) reactivateSubscriptions() {
	type resubscribe struct {
		pattern string
		answer  chan error
	}
	sent := []resubscribe{}

	for _, subscription := range c.hub.activeChannels() {
		message := &request{
			ID:             c.nextMessageID(),
			Channel:        "/meta/subscribe",
			Subscription:   subscription,
			ConnectionType: "websocket",
			ClientID:       c.getClientID(),
		}

		cl, err := c.sendCall(message)
		if err != nil {
			return
		}
		// the timeouts of the answers run side by side: a platform which does
		// not answer delays the reconnect by one timeout, not one per channel
		sent = append(sent, resubscribe{pattern: subscription, answer: c.waitCall(cl)})
	}

	life := c.currentLife()
	for _, r := range sent {
		err := <-r.answer
		if errors.Is(err, ErrSubscriptionRejected) {
			c.log().Debug("Subscription rejected after the reconnect", "pattern", r.pattern, "err", err)
			c.hub.reject(r.pattern, err, life.done)
		}
	}
}

// UnsubscribeAll unsubscribes to all of the subscribed channels.
// The channel related to the subscription is left open, and will be
// reused if another call with the same pattern is made to Subscribe()
func (c *Client) UnsubscribeAll() chan error {
	ids := []string{}

	subs := c.hub.activeChannels()
	for _, pattern := range subs {
		message := &request{
			ID:           c.nextMessageID(),
			Channel:      "/meta/unsubscribe",
			Subscription: pattern,
			ClientID:     c.getClientID(),
		}

		if err := c.sendRequest(message); err != nil {
			break
		}
		ids = append(ids, message.ID)
	}

	// Wait for the server to response to the unsubscribe messages
	// only when all of them have been received (or a timeout has occurred) then return
	return c.WaitForMessages(ids...)
}

// Unsubscribe unsubscribes every subscription to a given pattern and tells the
// server. A stream removes only itself, see NewPatternStream.
func (c *Client) Unsubscribe(pattern string) chan error {
	c.log().Debug("Unsubscribing to pattern", "value", pattern)

	c.hub.removePattern(pattern)
	return c.sendUnsubscribe(pattern)
}

// unsubscribe removes one subscription. The server is told only when no other
// subscription uses the pattern.
func (c *Client) unsubscribe(sub *subscription) chan error {
	c.log().Debug("Unsubscribing to pattern", "value", sub.glob.String())

	if !c.hub.remove(sub) {
		return errChan(nil)
	}
	return c.sendUnsubscribe(sub.glob.String())
}

func (c *Client) sendUnsubscribe(pattern string) chan error {
	message := &request{
		ID:           c.nextMessageID(),
		Channel:      "/meta/unsubscribe",
		Subscription: pattern,
		ClientID:     c.getClientID(),
	}
	cl, err := c.sendCall(message)
	if err != nil {
		return errChan(err)
	}
	return c.waitCall(cl)
}

func (c *Client) nextMessageID() string {
	return strconv.FormatUint(atomic.AddUint64(&c.requestID, 1), 10)
}

func (c *Client) logMessage(r *request) {
	if text, err := json.Marshal(r); err == nil {
		c.log().Debug("ws (send)", "channel", r.Channel, "text", text)
	} else {
		c.log().Info("Could not marshal message for sending", "err", err)
	}
}

func (c *Client) logRemainingResponses() {
	ids := []string{}
	c.pendingRequests.Range(func(key, value any) bool {
		ids = append(ids, key.(string))
		return true
	})
	c.log().Debug("Pending messages", "id", ids)
}

// WaitForMessages waits for a server response related to the list of message ids
func (c *Client) WaitForMessages(ids ...string) chan error {
	calls := make([]*call, len(ids))
	for i, id := range ids {
		calls[i] = c.lookupCall(id)
	}
	return c.waitCalls(calls...)
}

// WaitForMessage waits for a message with the corresponding id to be sent by the server.
// The channel delivers the result once (nil, an error of the client, a rejected
// subscription as a *[SubscribeError], a timeout, or ErrClientClosed when the
// client is closed meanwhile), then closes. The wait ends when the reply is
// read; it does not poll.
func (c *Client) WaitForMessage(id string) chan error {
	return c.waitCall(c.lookupCall(id))
}

// lookupCall returns the pending call of the message id. A message which is
// not pending was answered already: its call is completed with the error of the
// client, if any.
func (c *Client) lookupCall(id string) *call {
	if v, ok := c.pendingRequests.Load(id); ok {
		return v.(*call)
	}
	cl := &call{done: make(chan struct{}), err: c.Err()}
	close(cl.done)
	return cl
}

// waitCalls waits for the replies of the calls and returns the channel of
// their errors, closed when all of them were answered (or timed out).
func (c *Client) waitCalls(calls ...*call) chan error {
	wg := new(sync.WaitGroup)
	wg.Add(len(calls))

	errorChannel := make(chan error, len(calls))
	defer close(errorChannel)

	for _, cl := range calls {
		go func(cl *call) {
			defer wg.Done()
			if err := <-c.waitCall(cl); err != nil {
				errorChannel <- err
			}
		}(cl)
	}
	wg.Wait()
	return errorChannel
}

// errReplyTimeout is the error of a request which the platform did not answer
// within the reply timeout.
var errReplyTimeout = errors.New("Timeout")

// defaultReplyTimeout is how long to wait for the answer of the server to a request.
const defaultReplyTimeout = 10 * time.Second

// waitCall delivers the result of a call once, then closes the channel.
func (c *Client) waitCall(cl *call) chan error {
	out := make(chan error, 1)
	life := c.currentLife()
	id := ""
	if cl.req != nil {
		id = cl.req.ID
	}

	c.log().Debug("Waiting for message", "id", id)

	go func() {
		defer close(out)
		timer := time.NewTimer(c.replyTimeout)
		defer timer.Stop()

		select {
		case <-cl.done:
			c.log().Debug("Received message", "id", id)
			out <- cl.err
		case <-timer.C:
			if id != "" {
				c.pendingRequests.Delete(id)
			}
			out <- errReplyTimeout
		case <-life.done:
			out <- ErrClientClosed
		}
	}()

	return out
}

// writeHandler writes the messages of the client to the websocket until the
// lifecycle ends.
func (c *Client) writeHandler(l *lifecycle) {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-l.done:
			return

		case message := <-c.send:
			if message.ID == "" {
				message.ID = c.nextMessageID()
			}

			c.logMessage(message)
			c.logRemainingResponses()

			if ws := c.conn(); ws != nil {
				_ = ws.SetWriteDeadline(time.Now().Add(writeWait))
				if err := ws.WriteJSON([]request{*message}); err != nil {
					c.log().Info("Failed to send JSON message", "err", err)
				}
			}

		case <-ticker.C:
			// Regularly check if the Websocket is alive by sending a PingMessage to the server
			if ws := c.conn(); ws != nil {
				// A websocket ping should initiate a websocket pong response from the server
				// If the pong is not received in the minimum time, then the connection will be reset
				_ = ws.SetWriteDeadline(time.Now().Add(writeWait))
				if err := ws.WriteMessage(websocket.PingMessage, nil); err != nil {
					c.log().Info("Failed to send ping message to server")
					c.startReconnect(l, err)
					break
				}
				c.log().Debug("Sent ping successfully")
			}
		}
	}
}
