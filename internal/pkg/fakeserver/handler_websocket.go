package fakeserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Reuse a single upgrader.  We accept connections from any origin so that
// tests don't need to provide an Origin header.
var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// realtimeBayeuxMessage represents a single Bayeux protocol frame as used by
// the Cumulocity CEP realtime client.
type realtimeBayeuxMessage struct {
	ID                       string         `json:"id,omitempty"`
	Channel                  string         `json:"channel"`
	ClientID                 string         `json:"clientId,omitempty"`
	Data                     any            `json:"data,omitempty"`
	Extension                any            `json:"ext,omitempty"`
	Version                  string         `json:"version,omitempty"`
	MinimumVersion           string         `json:"minimumVersion,omitempty"`
	SupportedConnectionTypes []string       `json:"supportedConnectionTypes,omitempty"`
	ConnectionType           string         `json:"connectionType,omitempty"`
	Subscription             string         `json:"subscription,omitempty"`
	Advice                   map[string]any `json:"advice,omitempty"`
	Successful               *bool          `json:"successful,omitempty"`
	Error                    string         `json:"error,omitempty"`
}

// RealtimeConnection is a handle for an active realtime connection on the
// fake server.  Tests may use it to push messages back to the client.
type RealtimeConnection struct {
	mu       sync.Mutex
	ws       *websocket.Conn
	clientID string
	closed   bool

	subsMu sync.Mutex
	subs   map[string]struct{}
	// unsubscribed counts the /meta/unsubscribe messages per channel, so that
	// a delayed subscribe answer does not activate a channel that the client
	// unsubscribed while the answer was pending.
	unsubscribed map[string]int
}

// subscribeEpoch returns the number of unsubscribes of channel so far.
func (rc *RealtimeConnection) subscribeEpoch(channel string) int {
	rc.subsMu.Lock()
	defer rc.subsMu.Unlock()
	return rc.unsubscribed[channel]
}

// activate adds channel to the active subscriptions unless it was
// unsubscribed after epoch was taken.
func (rc *RealtimeConnection) activate(channel string, epoch int) {
	rc.subsMu.Lock()
	defer rc.subsMu.Unlock()
	if rc.unsubscribed[channel] == epoch {
		rc.subs[channel] = struct{}{}
	}
}

// PushData broadcasts a data frame on the given subscription channel to the
// connected client.  Returns an error if the write fails.
func (rc *RealtimeConnection) PushData(channel string, action string, payload any) error {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.closed {
		return fmt.Errorf("connection closed")
	}
	msg := map[string]any{
		"channel":  channel,
		"clientId": rc.clientID,
		"data": map[string]any{
			"realtimeAction": action,
			"data":           payload,
		},
	}
	return rc.ws.WriteJSON([]any{msg})
}

// Subscriptions returns the currently active subscription patterns.
func (rc *RealtimeConnection) Subscriptions() []string {
	rc.subsMu.Lock()
	defer rc.subsMu.Unlock()
	out := make([]string, 0, len(rc.subs))
	for k := range rc.subs {
		out = append(out, k)
	}
	return out
}

// Close terminates the fake realtime connection.
func (rc *RealtimeConnection) Close() {
	rc.mu.Lock()
	rc.closed = true
	rc.ws.Close()
	rc.mu.Unlock()
}

// realtimeState tracks active realtime connections by clientId so tests can
// push messages without needing direct access to the websocket connection.
type realtimeState struct {
	mu          sync.Mutex
	connections map[string]*RealtimeConnection
	idSeq       uint64

	handshakes       atomic.Int64
	rejectHandshakes atomic.Bool
	subscribeDelay   atomic.Int64 // nanoseconds, see SetSubscribeDelay
	acceptAll        atomic.Bool  // set by RejectSubscriptions(false)
	logMu            sync.Mutex
	unsubscribes     []string

	// upgradeStatus and upgradeCount are the injected upgrade failures of
	// FailUpgrades, guarded by mu.
	upgradeStatus, upgradeCount int
}

// FailUpgrades makes the next count websocket upgrades of /cep/realtime fail
// with the HTTP status (for example 403 for a user without access, or 503 for a
// restarting platform) and the platform error body
// {"error":"general/internalError","message":"injected upgrade failure"}. A
// count below 0 fails every upgrade; 0 clears the fault. Together with
// DropConnections it makes a client meet a refused upgrade on its reconnect.
func (r *realtimeState) FailUpgrades(status, count int) {
	r.mu.Lock()
	r.upgradeStatus, r.upgradeCount = status, count
	r.mu.Unlock()
}

func (r *realtimeState) nextUpgradeFault() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return nextFault(r.upgradeStatus, &r.upgradeCount)
}

// Handshakes returns how many /meta/handshake messages the server received.
func (r *realtimeState) Handshakes() int { return int(r.handshakes.Load()) }

// RejectHandshakes makes the server answer every following /meta/handshake with
// successful=false (what a wrong tenant or password does), or accept them again.
func (r *realtimeState) RejectHandshakes(reject bool) { r.rejectHandshakes.Store(reject) }

// SetSubscribeDelay makes the server answer a /meta/subscribe after d, like the
// platform does (about 130 ms). The channel is activated when the answer is
// sent, so a publication during the delay is not delivered to that subscriber.
// A rejection (see RejectSubscriptions) is answered after d too, and an
// unsubscribe of the channel during the delay keeps it inactive. The default
// is 0 (answer and activation at once).
func (r *realtimeState) SetSubscribeDelay(d time.Duration) { r.subscribeDelay.Store(int64(d)) }

// RejectSubscriptions switches the platform rule for subscriptions (default
// true). When on, a subscribe to a standard channel (/alarms/, /alarmsWithChildren/,
// /events/, /managedobjects/, /measurements/, /operations/) whose id is not
// "*" and not the id of a stored managed object is answered with
// successful=false, no error text and empty data. Any other channel is
// accepted, as on the platform. Pass false to accept every subscription, for
// tests that subscribe before they create the object.
func (r *realtimeState) RejectSubscriptions(reject bool) { r.acceptAll.Store(!reject) }

// realtimeStandardChannels are the channels whose id must be a managed object.
var realtimeStandardChannels = []string{
	"/alarms/", "/alarmsWithChildren/", "/events/",
	"/managedobjects/", "/measurements/", "/operations/",
}

// rejectsSubscription reports whether the platform rule refuses the channel.
func (fs *FakeServer) rejectsSubscription(channel string) bool {
	if fs.Realtime.acceptAll.Load() {
		return false
	}
	for _, prefix := range realtimeStandardChannels {
		if id, ok := strings.CutPrefix(channel, prefix); ok {
			if id == "*" {
				return false
			}
			_, found := fs.ManagedObjects.Get(id)
			return !found
		}
	}
	return false
}

// Unsubscribes returns the patterns of the /meta/unsubscribe messages received,
// in order.
func (r *realtimeState) Unsubscribes() []string {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	return append([]string(nil), r.unsubscribes...)
}

// DropConnections closes the websocket of every active connection, as a lost
// network connection does. The server keeps listening for new connections.
func (r *realtimeState) DropConnections() {
	for _, c := range r.Connections() {
		c.Close()
	}
}

func newRealtimeState() *realtimeState {
	return &realtimeState{connections: make(map[string]*RealtimeConnection)}
}

func (r *realtimeState) nextID() string {
	return strconv.FormatUint(atomic.AddUint64(&r.idSeq, 1), 10)
}

func (r *realtimeState) register(conn *RealtimeConnection) {
	r.mu.Lock()
	r.connections[conn.clientID] = conn
	r.mu.Unlock()
}

func (r *realtimeState) unregister(clientID string) {
	r.mu.Lock()
	delete(r.connections, clientID)
	r.mu.Unlock()
}

// Connections returns a snapshot of the active connections.
func (r *realtimeState) Connections() []*RealtimeConnection {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*RealtimeConnection, 0, len(r.connections))
	for _, c := range r.connections {
		out = append(out, c)
	}
	return out
}

// handleRealtime handles WebSocket upgrades on /cep/realtime and implements
// just enough of the Bayeux protocol used by Cumulocity for client tests to
// connect, subscribe, receive pushed frames and disconnect.
func (fs *FakeServer) handleRealtime(w http.ResponseWriter, r *http.Request) {
	if status := fs.Realtime.nextUpgradeFault(); status != 0 {
		writeError(w, status, "general/internalError", "injected upgrade failure")
		return
	}
	ws, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	conn := &RealtimeConnection{
		ws:           ws,
		subs:         make(map[string]struct{}),
		unsubscribed: make(map[string]int),
	}
	defer func() {
		conn.Close()
		if conn.clientID != "" {
			fs.Realtime.unregister(conn.clientID)
		}
	}()

	for {
		var batch []realtimeBayeuxMessage
		if err := ws.ReadJSON(&batch); err != nil {
			return
		}

		responses := make([]realtimeBayeuxMessage, 0, len(batch))
		for _, msg := range batch {
			resp := realtimeBayeuxMessage{
				ID:       msg.ID,
				Channel:  msg.Channel,
				ClientID: msg.ClientID,
			}
			ok := true
			switch msg.Channel {
			case "/meta/handshake":
				fs.Realtime.handshakes.Add(1)
				if fs.Realtime.rejectHandshakes.Load() {
					ok = false
					resp.Error = "401::Authentication failed"
					break
				}
				conn.clientID = "fake-client-" + fs.Realtime.nextID()
				resp.ClientID = conn.clientID
				resp.Version = "1.0"
				resp.SupportedConnectionTypes = []string{"websocket"}
				fs.Realtime.register(conn)
			case "/meta/connect":
				resp.Advice = map[string]any{
					"interval":  0,
					"timeout":   60000,
					"reconnect": "retry",
				}
			case "/meta/subscribe":
				resp.Subscription = msg.Subscription
				ok = !fs.rejectsSubscription(msg.Subscription)
				epoch := conn.subscribeEpoch(msg.Subscription)
				if d := time.Duration(fs.Realtime.subscribeDelay.Load()); d > 0 {
					// Answer (a rejection too) and activate later; the read
					// loop keeps running.
					resp.Successful = &ok
					time.AfterFunc(d, func() {
						conn.mu.Lock()
						defer conn.mu.Unlock()
						if conn.closed {
							return
						}
						if ok {
							conn.activate(msg.Subscription, epoch)
						}
						_ = ws.WriteJSON([]realtimeBayeuxMessage{resp})
					})
					continue
				}
				if ok {
					conn.activate(msg.Subscription, epoch)
				}
			case "/meta/unsubscribe":
				conn.subsMu.Lock()
				delete(conn.subs, msg.Subscription)
				conn.unsubscribed[msg.Subscription]++
				conn.subsMu.Unlock()
				fs.Realtime.logMu.Lock()
				fs.Realtime.unsubscribes = append(fs.Realtime.unsubscribes, msg.Subscription)
				fs.Realtime.logMu.Unlock()
				resp.Subscription = msg.Subscription
			case "/meta/disconnect":
				resp.ID = msg.ID
			default:
				// data publication from client -- not used in our tests
				ok = true
			}
			resp.Successful = &ok
			responses = append(responses, resp)
		}

		if len(responses) > 0 {
			conn.mu.Lock()
			err := ws.WriteJSON(responses)
			conn.mu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

// Notification2Connection represents an active notification2 websocket session
// on the fake server.  Tests can use it to push notification messages to the
// client.
type Notification2Connection struct {
	mu       sync.Mutex
	ws       *websocket.Conn
	consumer string
	token    string

	acksMu sync.Mutex
	acks   []string
	closed bool

	unsubscribed chan struct{}
}

// PushMessage sends a notification2 frame with the given headers and JSON
// payload to the connected client.
func (nc *Notification2Connection) PushMessage(identifier, description, action string, payload []byte) error {
	nc.mu.Lock()
	defer nc.mu.Unlock()
	if nc.closed {
		return fmt.Errorf("connection closed")
	}
	frame := fmt.Sprintf("%s\n%s\n%s\n\n%s", identifier, description, action, string(payload))
	return nc.ws.WriteMessage(websocket.TextMessage, []byte(frame))
}

func (nc *Notification2Connection) isClosed() bool {
	nc.mu.Lock()
	defer nc.mu.Unlock()
	return nc.closed
}

// Acks returns the message acknowledgements received from the client.
func (nc *Notification2Connection) Acks() []string {
	nc.acksMu.Lock()
	defer nc.acksMu.Unlock()
	out := make([]string, len(nc.acks))
	copy(out, nc.acks)
	return out
}

// Token returns the token query parameter the client used to connect.
func (nc *Notification2Connection) Token() string { return nc.token }

// Consumer returns the consumer query parameter the client used to connect.
func (nc *Notification2Connection) Consumer() string { return nc.consumer }

// Unsubscribed returns a channel that is closed once the client sends the
// "unsubscribe_subscriber" frame.
func (nc *Notification2Connection) Unsubscribed() <-chan struct{} { return nc.unsubscribed }

// Close terminates the connection.
func (nc *Notification2Connection) Close() {
	nc.mu.Lock()
	if !nc.closed {
		nc.closed = true
		nc.ws.Close()
	}
	nc.mu.Unlock()
}

// notification2State tracks active notification2 connections.
type notification2State struct {
	mu       sync.Mutex
	connect  chan *Notification2Connection
	connList []*Notification2Connection

	// faults make the next upgrades or token requests fail, see FailUpgrades
	// and FailTokens.
	upgradeStatus, upgradeCount int
	tokenStatus, tokenCount     int
	tokenLifetime               time.Duration

	delivery *notification2Delivery
}

// SetTokenLifetime sets how long the tokens of /notification2/token are valid
// (default 1 hour). A short lifetime makes the client renew the token on the
// next reconnect.
func (s *notification2State) SetTokenLifetime(d time.Duration) {
	s.mu.Lock()
	s.tokenLifetime = d
	s.mu.Unlock()
}

func (s *notification2State) lifetime() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tokenLifetime <= 0 {
		return time.Hour
	}
	return s.tokenLifetime
}

// FailUpgrades makes the next count websocket upgrades of the consumer
// endpoint fail with the HTTP status (for example 403 for a rejected
// subscription or 503 for a restarting platform). A count below 0 fails every
// upgrade; 0 clears the fault.
func (s *notification2State) FailUpgrades(status, count int) {
	s.mu.Lock()
	s.upgradeStatus, s.upgradeCount = status, count
	s.mu.Unlock()
}

// FailTokens makes the next count requests to /notification2/token fail with
// the HTTP status (404 for a deleted subscription). A count below 0 fails
// every request; 0 clears the fault.
func (s *notification2State) FailTokens(status, count int) {
	s.mu.Lock()
	s.tokenStatus, s.tokenCount = status, count
	s.mu.Unlock()
}

// nextFault returns the status of an injected failure and uses one of its count.
func nextFault(status int, count *int) int {
	if *count == 0 {
		return 0
	}
	if *count > 0 {
		*count--
	}
	return status
}

func (s *notification2State) nextUpgradeFault() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return nextFault(s.upgradeStatus, &s.upgradeCount)
}

func (s *notification2State) nextTokenFault() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return nextFault(s.tokenStatus, &s.tokenCount)
}

func newNotification2State() *notification2State {
	return &notification2State{
		connect:  make(chan *Notification2Connection, 16),
		delivery: newNotification2Delivery(),
	}
}

func (s *notification2State) add(conn *Notification2Connection) {
	s.mu.Lock()
	s.connList = append(s.connList, conn)
	s.mu.Unlock()
	// Non-blocking notification.
	select {
	case s.connect <- conn:
	default:
	}
}

// Connections returns all notification2 connections that have been created on
// this server (including closed ones, in connection order).
func (s *notification2State) Connections() []*Notification2Connection {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Notification2Connection, len(s.connList))
	copy(out, s.connList)
	return out
}

// WaitForConnection waits for a new notification2 connection or until the
// timeout elapses.  Returns nil if the timeout is reached.
func (s *notification2State) WaitForConnection(timeout time.Duration) *Notification2Connection {
	select {
	case c := <-s.connect:
		return c
	case <-time.After(timeout):
		return nil
	}
}

// handleNotification2Stream handles WebSocket upgrades on
// /notification2/consumer/ and implements the minimal notification2 protocol
// used by the Cumulocity notification2 client.
func (fs *FakeServer) handleNotification2Stream(w http.ResponseWriter, r *http.Request) {
	if status := fs.Notification2.nextUpgradeFault(); status != 0 {
		writeError(w, status, "general/internalError", "injected upgrade failure")
		return
	}
	subscriber, subscription, err := fs.Notification2.parseToken(r.URL.Query().Get("token"))
	if err != nil {
		answerInvalidToken(w, err)
		return
	}
	ws, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	conn := &Notification2Connection{
		ws:           ws,
		token:        r.URL.Query().Get("token"),
		consumer:     r.URL.Query().Get("consumer"),
		unsubscribed: make(chan struct{}),
	}
	fs.Notification2.add(conn)

	defer conn.Close()

	// Send the messages the subscriber has not acknowledged yet, and the new
	// ones as they are created.
	queue := fs.Notification2.delivery.queue(subscription, subscriber)
	queue.attach(conn)
	defer queue.detach(conn)

	for {
		_, raw, err := ws.ReadMessage()
		if err != nil {
			return
		}
		text := strings.TrimSpace(string(raw))
		if text == "unsubscribe_subscriber" {
			select {
			case <-conn.unsubscribed:
			default:
				close(conn.unsubscribed)
			}
			continue
		}
		// Treat anything else as an acknowledgement frame.
		conn.acksMu.Lock()
		conn.acks = append(conn.acks, text)
		conn.acksMu.Unlock()
		queue.ack(text)
	}
}

// Reset the trivial JSON marshalling helper to avoid unused import warnings
// when the file is built without other helpers.
var _ = json.Unmarshal
