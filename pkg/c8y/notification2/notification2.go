package notification2

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/logattr"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/wsurl"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/statequeue"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/wsdial"
	"github.com/tidwall/gjson"
)

const (
	// MaximumRetryInterval is the maximum interval (in seconds) between reconnection attempts
	MaximumRetryInterval int64 = 300

	// MinimumRetryInterval is the minimum interval (in seconds) between reconnection attempts
	MinimumRetryInterval int64 = 5

	// RetryBackoffFactor is the backoff factor applied to the retry interval for every unsuccessful reconnection attempt.
	// i.e. the next retry interval is calculated as follows
	// interval = MinimumRetryInterval
	// interval = Min(MaximumRetryInterval, interval * RetryBackoffFactor)
	RetryBackoffFactor float64 = 2
)

// ConnectionOptions are the timings of the websocket connection of a
// notification client (ping interval, how long to wait for a pong and for a
// write) and whether to skip the certificate check. A zero value of a timing
// selects its default.
type ConnectionOptions struct {
	// Send pings to client with this interval. Must be less than pongWait.
	PingInterval time.Duration
	PongWait     time.Duration
	WriteWait    time.Duration

	// InsecureSkipVerify skips the verification of the certificate of the
	// server. It only applies to the client's own dialer (NewClient without a
	// dialer and without a connector): a connection made through a connector
	// follows the connector, see api.WebsocketOptions.
	InsecureSkipVerify bool

	// OnStateChange, when set, is called at each change of the state of the
	// connection: [StateConnected] after each successful upgrade,
	// [StateReconnecting] with the cause when the connection dropped and the
	// client will try again, [StateRejected] with the error that wraps
	// [ErrSubscriptionRejected] when the platform rejected the subscription, and
	// [StateClosed] after Close. StateRejected is reported before the client
	// stops, so it has been delivered when Done is closed (unless another
	// callback was still running then).
	//
	// The calls are serialized and in order, but may come from different
	// goroutines (the reader of the websocket, the reconnect loop, the goroutine
	// which calls Close). A callback which calls a method of the client, Close
	// included, does not deadlock: the call it triggers runs after the callback
	// returns. Return quickly. A slow callback delays the reconnect and the
	// following callbacks, not the messages which the client already read.
	OnStateChange func(state State, err error)
}

// State is the state of the connection of a notification client, see
// [ConnectionOptions.OnStateChange]. It is [stream.State], the type which the
// realtime client uses too (an alias).
type State = stream.State

// The values of [State], the same as the ones of package stream.
const (
	// StateConnected means the websocket is open (the first connect and each reconnect).
	StateConnected = stream.StateConnected
	// StateReconnecting means the connection dropped and the client will try again.
	// The error of the callback is the cause.
	StateReconnecting = stream.StateReconnecting
	// StateRejected means the platform rejected the subscription and the client
	// stopped. The error wraps [ErrSubscriptionRejected].
	StateRejected = stream.StateRejected
	// StateClosed means the caller closed the client.
	StateClosed = stream.StateClosed
)

// GetWriteDuration returns WriteWait, or 60 seconds when it is not set.
func (o *ConnectionOptions) GetWriteDuration() time.Duration {
	if o.WriteWait == 0 {
		return 60 * time.Second
	}
	return o.WriteWait
}

// GetPongDuration returns PongWait, or 120 seconds when it is not set.
func (o *ConnectionOptions) GetPongDuration() time.Duration {
	if o.PongWait == 0 {
		return 120 * time.Second
	}
	return o.PongWait
}

// GetPingDuration returns PingInterval, or 60 seconds when it is not set.
func (o *ConnectionOptions) GetPingDuration() time.Duration {
	if o.PingInterval == 0 {
		return 60 * time.Second
	}
	return o.PingInterval
}

// Client is a client used for the notification2 interface
type Client struct {
	mtx               sync.RWMutex
	host              string
	url               *url.URL
	ctx               context.Context
	cancel            context.CancelFunc
	workerDone        chan struct{}
	messages          chan *Message
	connected         bool
	dialer            *websocket.Dialer
	connector         wsdial.Connector
	reconnectCtx      context.Context
	ws                *websocket.Conn
	Subscription      Subscription
	ConnectionOptions ConnectionOptions

	hub *hub

	// logger receives the log messages of the client, see SetLogger.
	logger atomic.Pointer[slog.Logger]

	// writeMu serializes the writes to the websocket (the pings, the
	// acknowledgements and Unsubscribe)
	writeMu sync.Mutex

	// done is closed by Close and stops the hub, the pinger, the
	// worker and any reconnect loop.
	done      chan struct{}
	closeOnce sync.Once

	// rejected is the error which stopped the client (see Err), guarded by mtx.
	rejected error

	// states delivers the state changes, see emit.
	states statequeue.Queue
}

// emit reports a state change to ConnectionOptions.OnStateChange. Events are
// queued, and the goroutine which finds no emitter running delivers them in
// order, so the callback never runs concurrently with itself and a callback
// may call back into the client.
func (c *Client) emit(state State, err error) {
	c.states.Emit(c.ConnectionOptions.OnStateChange, state, err, false)
}

// ErrMissingDialer is returned by Connect when the client has no websocket dialer.
var ErrMissingDialer = errors.New("notification2: missing websocket dialer")

// ErrClientClosed is returned by a call on a client which was closed.
var ErrClientClosed = errors.New("notification2: client is closed")

// ErrNotConnected is returned by SendMessageAck while the client has no
// connection. The acknowledgement is not sent: the platform delivers the message
// again.
var ErrNotConnected = errors.New("notification2: not connected")

// ErrSubscriptionRejected is wrapped by the error of a client which the platform
// rejected: a websocket upgrade answered with a 4xx status other than 408 and
// 429, or a token renewal which failed because the subscription or the user is
// gone (the renewal of api/notification2 Service.CreateClient wraps it for a
// 4xx response other than 408 and 429).
//
// A client which met such an error while reconnecting stops: its Err returns
// the error and its Done channel is closed, and a stream built on it yields the
// error once. The client cannot recover, because retrying would be refused
// again. To go on, create the subscription again and use a new client. Network
// errors, timeouts, certificate errors and 5xx responses do not end a client:
// it retries them with a back-off.
var ErrSubscriptionRejected = errors.New("notification2: subscription rejected")

// Subscription is what a client connects with: the token, the name of the
// consumer, and an optional function which gets a new token when the old one
// expires.
type Subscription struct {
	Consumer string `json:"consumer,omitempty"`
	Token    string `json:"token,omitempty"`

	TokenRenewal func(string) (string, error)
}

// ClientSubscription is one registration for messages: a message whose
// Description contains Pattern and whose Action contains Action is sent to Out.
// An empty Pattern or Action, or "*", matches every message. The client does
// not read Disabled.
type ClientSubscription struct {
	Pattern  string
	Action   string
	Out      chan<- Message
	Disabled bool
}

// Message is the type delivered to subscribers. The platform sends a message
// as three header lines, an empty line and the payload; the fields are those
// parts.
type Message struct {
	// Identifier is the first header line: the id of the message. Pass it to
	// [Client.SendMessageAck] (or Stream.AcknowledgeMessage) when the message
	// is processed; the platform sends a message again when it is not
	// acknowledged.
	Identifier string `json:"identifier"`

	// Description is the second header line. It names the source of the
	// notification as "/<tenant>/<api>/<sourceId>", for example
	// /t12345/alarms/391020227 (checked live). Read it with
	// [DescriptionSource]. The live check recorded it for a subscription on a
	// device. For alarmsWithChildren and eventsWithChildren on a group it was
	// not checked whether the id is the group or the item's source (the
	// payload's source.id is the item's source).
	Description string `json:"description"`

	// Action is the third header line: the action of the change (CREATE,
	// UPDATE or DELETE, the constants stream.ActionCreate, ActionUpdate and
	// ActionDelete).
	Action string `json:"action"`

	// Payload is the JSON of the item as the REST API returns it, reduced to
	// the fragments of FragmentsToCopy when the subscription sets them. The
	// payload of a DELETE is not JSON: the platform sends a Java object
	// string such as "com.cumulocity.notification.service.RealtimeDeletedObject$1@7fa711a4".
	// Read the id from Description, and do not parse the payload of a DELETE.
	//
	// The payload of an alarm UPDATE has source.id and source.self but no
	// source.name. The CREATE of an alarm or an event and the UPDATE of an
	// event have source.name. Read the name from the CREATE or from the
	// inventory.
	Payload []byte `json:"data,omitempty"`
}

// JSON returns the payload of the message parsed as JSON.
func (m *Message) JSON() gjson.Result {
	return gjson.ParseBytes(m.Payload)
}

func getEndpoint(host string, subscription Subscription) (*url.URL, error) {
	c8yHost, err := wsurl.GetWebsocketURL(host, "notification2/consumer/")
	if err != nil {
		return nil, fmt.Errorf("invalid notification2 host %q: %w", host, err)
	}
	c8yHost.RawQuery = "token=" + subscription.Token

	if subscription.Consumer != "" {
		c8yHost.RawQuery += "&consumer=" + subscription.Consumer
	}
	return c8yHost, nil
}

// NewClient initializes a new notification2 client used to subscribe to
// realtime notifications from Cumulocity. It returns an error when host is invalid.
func NewClient(host string, wsDialer *websocket.Dialer, subscription Subscription, options ConnectionOptions) (*Client, error) {
	endpoint, err := getEndpoint(host, subscription)
	if err != nil {
		return nil, err
	}
	if wsDialer == nil {
		// Default client ignores self signed certificates (to enable compatibility to the edge which uses self signed certs)
		wsDialer = &websocket.Dialer{
			Proxy:             http.ProxyFromEnvironment,
			HandshakeTimeout:  45 * time.Second,
			EnableCompression: false,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: options.InsecureSkipVerify,
			},
		}
	}

	client := &Client{
		host:              host,
		url:               endpoint,
		dialer:            wsDialer,
		messages:          make(chan *Message, 100),
		Subscription:      subscription,
		ConnectionOptions: options,

		done: make(chan struct{}),

		hub: newHub(),
	}

	go client.hub.run(client.done)
	go client.pingHandler()
	return client, nil
}

// SetLogger sets the logger of the client. The notification2 clients created by
// api.Client.Notification2 use the logger of the API client
// (api.ClientOptions.Logger). nil, the default for a client made with
// NewClient, uses slog.Default() (read when a message is logged).
func (c *Client) SetLogger(l *slog.Logger) {
	c.logger.Store(l)
}

// log returns the logger of the client.
func (c *Client) log() *slog.Logger {
	if l := c.logger.Load(); l != nil {
		return l
	}
	return slog.Default()
}

// SetConnector sets the connector used to open the websocket, for example an
// *api.Client: the connection then uses the client's TLS and proxy settings,
// request middleware and extra headers, and respects dry run. The notification2
// token in the URL authenticates the connection, so the connector's
// Authorization header is not sent. nil goes back to the client's own dialer.
func (c *Client) SetConnector(connector wsdial.Connector) {
	c.mtx.Lock()
	c.connector = connector
	c.mtx.Unlock()
}

// Connect opens the websocket and will repeatedly initiate a websocket
// connection until `Close` is called on the client.
//
// Connect is ConnectContext with context.Background().
func (c *Client) Connect() error {
	return c.ConnectContext(context.Background())
}

// ConnectContext is like Connect, and cancelling ctx (or its deadline passing)
// aborts connecting. When the platform refuses the upgrade with a 4xx status
// other than 408 and 429, the error wraps [ErrSubscriptionRejected], names the
// status and the platform message, and errors.As finds the [*UpgradeError].
// Automatic reconnects use the values of ctx but not its cancellation, so a
// short-lived ctx can be used to connect.
//
// Dry run: when the connector is in dry run (api.WithDryRun) nothing is connected
// and ConnectContext returns an error for which errors.Is(err,
// wsdial.ErrDryRun) is true; wsdial.DryRunRequest(err) is the upgrade request.
func (c *Client) ConnectContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !c.IsConnected() {
		c.mtx.Lock()
		c.reconnectCtx = context.WithoutCancel(ctx)
		c.mtx.Unlock()
		if err := c.connect(ctx); err != nil {
			return rejectedError(err)
		}
	}
	return nil
}

func (c *Client) connectionContext() context.Context {
	c.mtx.RLock()
	defer c.mtx.RUnlock()
	if c.reconnectCtx != nil {
		return c.reconnectCtx
	}
	return context.Background()
}

// Endpoint returns the url of the notification2 service, without the token.
func (c *Client) Endpoint() string {
	return c.url.String()
}

// URL returns the url of the websocket, with the token (hidden when hideSensitive is set).
func (c *Client) URL(hideSensitive bool) string {
	endpoint, err := getEndpoint(c.url.String(), c.Subscription)
	if err != nil {
		return c.url.String()
	}
	wsURL := endpoint.String()
	if hideSensitive {
		if u, err := url.Parse(wsURL); err == nil {
			q := u.Query()
			if q.Has("token") {
				q.Set("token", "redacted")
				u.RawQuery = q.Encode()
				return u.String()
			}
		}
		return wsURL
	}
	return wsURL
}

// IsConnected returns true if the websocket is connected
func (c *Client) IsConnected() bool {
	c.mtx.RLock()
	isConnected := c.connected
	c.mtx.RUnlock()
	return isConnected
}

// Close closes the connection and stops all of the client's goroutines,
// including reconnect attempts. It is safe to call more than once.
func (c *Client) Close() error {
	first := false
	c.closeOnce.Do(func() {
		first = true
		close(c.done)
	})
	c.stopWorker()
	if first && c.Err() == nil {
		// not after a rejection, which reported StateRejected
		c.emit(StateClosed, nil)
	}
	return nil
}

// Err returns the error for which the client stopped on its own, which wraps
// [ErrSubscriptionRejected], or nil while the client runs and after a Close by
// the caller. It is set before Done is closed.
func (c *Client) Err() error {
	c.mtx.RLock()
	defer c.mtx.RUnlock()
	return c.rejected
}

// Done returns a channel which is closed when the client stops, after a Close
// or because the platform rejected the subscription (see Err).
func (c *Client) Done() <-chan struct{} {
	return c.done
}

// Logger returns the logger of the client (see SetLogger), or slog.Default()
// when none is set. A stream built on the client logs with it.
func (c *Client) Logger() *slog.Logger {
	return c.log()
}

// isRejection reports whether a failed connect ends the client.
func isRejection(err error) bool {
	return errors.Is(err, ErrSubscriptionRejected)
}

// rejectedStatus reports whether the status of a websocket handshake answer is
// a definite rejection: a 4xx status other than 408 and 429.
func rejectedStatus(code int) bool {
	return code >= 400 && code < 500 && code != http.StatusRequestTimeout && code != http.StatusTooManyRequests
}

// isClosed reports whether Close was called.
func (c *Client) isClosed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// stopWorker closes the websocket and stops the read worker, keeping the
// client usable for a reconnect.
func (c *Client) stopWorker() {
	if err := c.disconnect(); err != nil && !errors.Is(err, net.ErrClosed) {
		c.log().Warn("Failed to disconnect", "err", err)
	}
	c.mtx.Lock()
	if c.cancel != nil {
		c.log().Debug("Stopping worker")
		c.cancel()
		workerDone := c.workerDone
		c.mtx.Unlock()
		<-workerDone
		c.mtx.Lock()
		c.cancel = nil
		c.ctx = nil
		c.workerDone = nil
	}
	c.mtx.Unlock()
}

func (c *Client) disconnect() error {
	// Change to disconnected state, as the server will not send a reply upon receiving the /meta/disconnect command
	c.mtx.Lock()
	defer c.mtx.Unlock()
	c.connected = false
	if c.ws != nil {
		return c.ws.Close()
	}

	return nil
}

func (c *Client) createWebsocket(ctx context.Context) (*websocket.Conn, error) {

	if c.Subscription.TokenRenewal != nil {
		token, err := c.Subscription.TokenRenewal(c.Subscription.Token)
		if err != nil {
			return nil, err
		}
		c.Subscription.Token = token
	}

	c.log().Debug("Establishing connection", "url", c.URL(true))
	ws, err := c.dial(ctx)

	if err != nil {
		if !errors.Is(err, wsdial.ErrDryRun) {
			c.log().Warn("Failed to establish connection", "err", err)
		}
		return ws, err
	}
	c.log().Debug("Established websocket connection")
	return ws, nil
}

// dial opens the websocket with the connector, or with the client's dialer.
func (c *Client) dial(ctx context.Context) (*websocket.Conn, error) {
	c.mtx.RLock()
	connector := c.connector
	dialer := c.dialer
	c.mtx.RUnlock()

	if connector != nil {
		// The token in the URL is the credential of this endpoint
		ws, resp, err := connector.DialWebsocket(ctxhelpers.WithNoAuth(ctx, true), c.URL(false), nil) //nolint:bodyclose // a websocket handshake response has no body to close
		return ws, rejectedUpgrade(resp, err)
	}
	if dialer == nil {
		return nil, ErrMissingDialer
	}
	ws, resp, err := dialer.DialContext(ctx, c.URL(false), nil) //nolint:bodyclose // a websocket handshake response has no body to close
	return ws, rejectedUpgrade(resp, err)
}

// UpgradeError is the error of a websocket upgrade which the server answered
// with an HTTP status. Its text is the text of the dial error (so the log and
// the error of a first connect read as before), and errors.Is matches
// ErrSubscriptionRejected for a rejecting status. A reconnect which meets such
// an error stops the client and stores an error that names the status and the
// message of the platform; use errors.As to get the typed fields.
type UpgradeError struct {
	// Status is the HTTP status of the answer to the upgrade.
	Status int
	// Message is the platform message of the answer (the "message" of its error
	// body, or the start of a body that is not JSON), or empty.
	Message string
	// Err is the error of the dial.
	Err error
}

// Error is the text of the dial error.
func (e *UpgradeError) Error() string { return e.Err.Error() }

// Unwrap returns the dial error.
func (e *UpgradeError) Unwrap() error { return e.Err }

// Is matches ErrSubscriptionRejected for a rejecting status.
func (e *UpgradeError) Is(target error) bool {
	return target == ErrSubscriptionRejected && rejectedStatus(e.Status)
}

// rejectedUpgrade adds the status and the message of the handshake answer to a
// failed dial. It reads and closes the body of the answer.
func rejectedUpgrade(resp *http.Response, err error) error {
	if err != nil && resp != nil {
		status, message := wsdial.UpgradeFailure(resp)
		return &UpgradeError{Status: status, Message: message, Err: err}
	}
	return err
}

// rejectedError names the status and the message of a refused websocket upgrade
// in the error of a client: it wraps ErrSubscriptionRejected and the
// *UpgradeError, so errors.Is and errors.As find both. An error which is not an
// *UpgradeError with a rejecting status is returned as it is.
func rejectedError(err error) error {
	var ue *UpgradeError
	if !errors.As(err, &ue) || !rejectedStatus(ue.Status) {
		return err
	}
	reason := strconv.Itoa(ue.Status)
	if ue.Message != "" {
		reason += " (" + ue.Message + ")"
	}
	return fmt.Errorf("%w: the websocket upgrade was answered with status %s: %w", ErrSubscriptionRejected, reason, ue)
}

// reconnect connects again until it succeeds, the client is closed or the
// platform rejects the subscription. cause is why the connection dropped.
func (c *Client) reconnect(cause error) error {
	c.stopWorker()
	if !c.isClosed() {
		c.emit(StateReconnecting, cause)
	}

	connected := false
	interval := MinimumRetryInterval

	for !connected {
		c.log().LogAttrs(context.Background(), slog.LevelWarn, "Retrying", logattr.Duration("retryIn", time.Duration(interval)*time.Second))
		select {
		case <-c.done:
			return ErrClientClosed
		case <-time.After(time.Duration(interval) * time.Second):
		}
		err := c.connect(c.connectionContext())

		if err != nil {
			if isRejection(err) {
				// Retrying would be refused again: stop the client and tell why.
				err = rejectedError(err)
				c.log().Warn("Subscription rejected, giving up", "err", err)
				c.mtx.Lock()
				rejected := !c.isClosed()
				if rejected {
					c.rejected = err
				}
				c.mtx.Unlock()
				if rejected {
					// Report before Close, so the callback has run when Done
					// is closed and a stream on the client ends.
					c.emit(StateRejected, err)
				}
				_ = c.Close()
				return err
			}
			c.log().Warn("Failed to connect", "err", err)
			interval = int64(math.Min(float64(MaximumRetryInterval), RetryBackoffFactor*float64(interval)))
			continue
		}

		connected = true
	}

	c.log().Warn("Reestablished connection")
	return nil
}

// StartWebsocket opens a websocket to cumulocity
func (c *Client) connect(ctx context.Context) error {
	c.mtx.RLock()
	hasDialer := c.dialer != nil || c.connector != nil
	c.mtx.RUnlock()
	if !hasDialer {
		return ErrMissingDialer
	}

	// This may be overkill, but is in place to prevent unexpected errors
	if previous := c.connection(); previous != nil {
		if err := previous.Close(); err != nil {
			c.log().Debug("Error whilst closing connection before connecting", "err", err)
		}
	}
	ws, err := c.createWebsocket(ctx)

	if err != nil {
		return err
	}

	c.mtx.Lock()
	if c.isClosed() {
		// Close ran while this connection was opened
		c.mtx.Unlock()
		_ = ws.Close()
		return ErrClientClosed
	}
	c.ws = ws
	if c.ctx == nil {
		c.ctx, c.cancel = context.WithCancel(context.Background())
		c.workerDone = make(chan struct{})
		go c.worker()
	}
	c.connected = true
	c.mtx.Unlock()

	c.emit(StateConnected, nil)
	return nil
}

// parseMessage splits a message of the platform into its header lines and the
// payload, which is everything after the empty line. The payload has no size
// limit.
func parseMessage(raw []byte) *Message {
	message := &Message{}

	for i := 0; len(raw) > 0; i++ {
		var line []byte
		line, raw, _ = bytes.Cut(raw, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) == 0 {
			// empty line is the border between the header and body
			// TODO: Check if a single websocket message can contain multiple messages
			if payload := bytes.TrimRight(bytes.TrimLeft(raw, "\r\n"), "\r\n"); len(payload) > 0 {
				message.Payload = bytes.Clone(payload)
			}
			break
		}
		switch i {
		case 0:
			message.Identifier = string(line)
		case 1:
			message.Description = string(line)
		case 2:
			message.Action = string(line)
		}
		// Ignore unknown header indexes
	}
	return message
}

// connection returns the current websocket, nil before the first connect.
func (c *Client) connection() *websocket.Conn {
	c.mtx.RLock()
	defer c.mtx.RUnlock()
	return c.ws
}

// write sends one frame on the current connection, before it returns.
func (c *Client) write(messageType int, data []byte) error {
	c.mtx.RLock()
	ws, connected := c.ws, c.connected
	c.mtx.RUnlock()
	if ws == nil || !connected {
		return ErrNotConnected
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := ws.SetWriteDeadline(time.Now().Add(c.ConnectionOptions.GetWriteDuration())); err != nil {
		return err
	}
	return ws.WriteMessage(messageType, data)
}

// pingHandler checks that the websocket is alive by sending a ping at each
// interval. The server answers with a pong: when none arrives in time the
// connection is reset.
func (c *Client) pingHandler() {
	ticker := time.NewTicker(c.ConnectionOptions.GetPingDuration())
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			if err := c.write(websocket.PingMessage, nil); err != nil {
				if !errors.Is(err, ErrNotConnected) && !c.isClosed() {
					c.log().Warn("Failed to send ping message to server", "err", err)
				}
				continue
			}
			c.log().Debug("Sent ping successfully")
		}
	}
}

// Register delivers the messages which match the pattern to out.
func (c *Client) Register(pattern string, out chan<- Message) {
	c.log().Debug("Subscribing", "subscription", pattern)

	select {
	case c.hub.register <- &ClientSubscription{
		Pattern:  pattern,
		Out:      out,
		Disabled: false,
	}:
	case <-c.done:
	}
}

// SendMessageAck acknowledges the message with the identifier. The
// acknowledgement is written before SendMessageAck returns, so that closing the
// client afterwards does not drop it. It returns [ErrNotConnected] while the
// client has no connection, [ErrClientClosed] after Close, and the error of a
// failed write. The platform delivers a message again when its acknowledgement
// did not arrive.
func (c *Client) SendMessageAck(messageIdentifier string) error {
	c.log().Debug("Sending message ack", "identifier", messageIdentifier)
	if c.isClosed() {
		return ErrClientClosed
	}
	return c.write(websocket.TextMessage, []byte(messageIdentifier))
}

func (c *Client) worker() {
	defer close(c.workerDone)
	done := make(chan struct{})

	// The connection and the context of this worker: a reconnect replaces them
	// in the client, and starts a new worker.
	c.mtx.RLock()
	ws, ctx := c.ws, c.ctx
	c.mtx.RUnlock()

	ws.SetReadDeadline(time.Now().Add(c.ConnectionOptions.GetPongDuration()))
	ws.SetPongHandler(func(string) error {
		c.log().Debug("Received pong message")
		ws.SetReadDeadline(time.Now().Add(c.ConnectionOptions.GetPongDuration()))
		return nil
	})

	go func() {
		defer close(done)
		for {
			messageType, rawMessage, err := ws.ReadMessage()

			if err == nil {
				c.log().Debug("Received websocket message", "type", messageType, "len", len(rawMessage))
			}

			if err != nil {
				// Taken from https://github.com/gorilla/websocket/blob/main/examples/chat/client.go
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					c.log().Warn("unexpected websocket error", "err", err)
				} else if c.isClosed() {
					// the read failed because the client was closed
					c.log().Debug("websocket error", "err", err)
				} else {
					c.log().Debug("websocket error", "err", err)
				}
				if !c.isClosed() {
					go c.reconnect(err)
				}
				break
			}

			switch messageType {
			case websocket.TextMessage:
				c.log().Debug("Raw notification2 message", "len", len(rawMessage), "message", rawMessage)
				message := parseMessage(rawMessage)
				c.log().Debug("message", "id", message.Identifier)
				c.log().Debug("message", "description", message.Description)
				c.log().Debug("message", "action", message.Action)
				c.log().Debug("message", "payload", message.Payload)
				select {
				case c.hub.broadcast <- *message:
				case <-c.done:
					return
				}

			case websocket.CloseMessage:
				c.log().Warn("Received close", "message", rawMessage)
			case websocket.PingMessage:
				c.log().Debug("Received ping", "message", rawMessage)

			case websocket.PongMessage:
				c.log().Debug("Received pong", "message", rawMessage)
			}
		}
	}()

	defer ws.Close()
	<-ctx.Done()
	c.log().Debug("Worker is shutting down")
}

// Unsubscribe tells the server that the subscriber is done. The message is
// written before Unsubscribe returns, so that closing the client afterwards
// does not drop it (a message queued for the write handler could be written to
// the connection which Close has closed).
func (c *Client) Unsubscribe() error {
	c.log().Debug("unsubscribing")
	if c.isClosed() {
		return ErrClientClosed
	}
	c.mtx.RLock()
	ws := c.ws
	c.mtx.RUnlock()
	if ws == nil {
		return ErrClientClosed
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	ws.SetWriteDeadline(time.Now().Add(c.ConnectionOptions.GetWriteDuration()))
	return ws.WriteMessage(websocket.TextMessage, []byte("unsubscribe_subscriber"))
}
