package fakeserver

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// n2Message is a notification which waits for its acknowledgement.
type n2Message struct {
	identifier  string
	description string
	action      string
	payload     []byte
}

// n2Queue holds the unacknowledged messages of one subscriber of one
// subscription, and the connection that reads them (nil when it is not
// connected). A message stays until the consumer acknowledges its identifier and
// is sent again on the next connect.
type n2Queue struct {
	mu           sync.Mutex
	subscription string
	subscriber   string
	pending      []n2Message
	conn         *Notification2Connection
}

// notification2Delivery is the state behind the delivery of REST writes to
// Notification 2.0 consumers: the signing key of the tokens and the queues.
type notification2Delivery struct {
	key []byte
	seq atomic.Uint64

	mu     sync.Mutex
	queues map[string]*n2Queue // subscription + "\x00" + subscriber
}

func newNotification2Delivery() *notification2Delivery {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &notification2Delivery{key: key, queues: map[string]*n2Queue{}}
}

// SigningKey returns the HS256 key with which this server signs the tokens of
// /notification2/token.
func (s *notification2State) SigningKey() []byte { return s.delivery.key }

// queue returns the queue of the subscriber of the subscription, which it
// creates when it does not exist yet.
func (d *notification2Delivery) queue(subscription, subscriber string) *n2Queue {
	d.mu.Lock()
	defer d.mu.Unlock()
	k := subscription + "\x00" + subscriber
	q, ok := d.queues[k]
	if !ok {
		q = &n2Queue{subscription: subscription, subscriber: subscriber}
		d.queues[k] = q
	}
	return q
}

// snapshot returns the current queues.
func (d *notification2Delivery) snapshot() []*n2Queue {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]*n2Queue, 0, len(d.queues))
	for _, q := range d.queues {
		out = append(out, q)
	}
	return out
}

func (d *notification2Delivery) drop(q *n2Queue) {
	d.mu.Lock()
	delete(d.queues, q.subscription+"\x00"+q.subscriber)
	d.mu.Unlock()
}

// push appends the message to the queue and writes it when a consumer is connected.
func (q *n2Queue) push(m n2Message) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = append(q.pending, m)
	if q.conn != nil {
		_ = q.conn.PushMessage(m.identifier, m.description, m.action, m.payload)
	}
}

// attach connects the consumer to the queue (a connection which was attached
// before is replaced) and sends it the unacknowledged messages in order at
// once, like the platform does at connect. New messages wait behind them.
func (q *n2Queue) attach(conn *Notification2Connection) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if conn.isClosed() {
		q.conn = nil
		return
	}
	q.conn = conn
	for _, m := range q.pending {
		if conn.PushMessage(m.identifier, m.description, m.action, m.payload) != nil {
			return
		}
	}
}

// detach forgets the connection when it is still the current one.
func (q *n2Queue) detach(conn *Notification2Connection) {
	q.mu.Lock()
	if q.conn == conn {
		q.conn = nil
	}
	q.mu.Unlock()
}

// ack removes the message with the identifier from the queue.
func (q *n2Queue) ack(identifier string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, m := range q.pending {
		if m.identifier == identifier {
			q.pending = append(q.pending[:i:i], q.pending[i+1:]...)
			return
		}
	}
}

// Pending returns how many messages of the subscriber of the subscription wait
// for their acknowledgement.
func (s *notification2State) Pending(subscription, subscriber string) int {
	q := s.delivery.queue(subscription, subscriber)
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending)
}

// Enqueue adds an unacknowledged message to the queue of the subscriber of the
// subscription (the queue is created when it does not exist). The fake sends it
// as soon as the subscriber connects, like the platform does with a message
// which was not acknowledged.
func (s *notification2State) Enqueue(subscription, subscriber, identifier, description, action string, payload []byte) {
	s.delivery.queue(subscription, subscriber).push(n2Message{
		identifier:  identifier,
		description: description,
		action:      action,
		payload:     payload,
	})
}

// notification2APIs maps a REST collection to the API name of the
// subscriptionFilter.
var notification2APIs = map[string]string{
	"/alarm/alarms":             "alarms",
	"/event/events":             "events",
	"/measurement/measurements": "measurements",
	"/devicecontrol/operations": "operations",
	"/inventory/managedObjects": "managedobjects",
}

// publishNotification2 queues a created, updated or deleted item for every
// subscriber whose subscription matches it, and sends it to the connected ones.
func (fs *FakeServer) publishNotification2(api, sourceID, action string, doc map[string]any) {
	queues := fs.Notification2.delivery.snapshot()
	if len(queues) == 0 {
		return
	}
	// One name can have several subscriptions (one per source in the mo
	// context): a token of that name consumes all of them.
	subs := map[string][]json.RawMessage{}
	for _, sub := range fs.Notification2Subscriptions.List() {
		name := getJSONString(sub, "subscription")
		subs[name] = append(subs[name], sub)
	}
	payload, err := json.Marshal(doc)
	if err != nil {
		return
	}
	description := "/" + fakeTenant + "/" + api + "/" + sourceID
	for _, q := range queues {
		named, ok := subs[q.subscription]
		if !ok {
			// The subscription was deleted: its queue goes with it.
			fs.Notification2.delivery.drop(q)
			continue
		}
		if !slices.ContainsFunc(named, func(sub json.RawMessage) bool { return notification2Matches(sub, api, sourceID) }) {
			continue
		}
		q.push(n2Message{
			identifier:  strconv.FormatUint(fs.Notification2.delivery.seq.Add(1), 10),
			description: description,
			action:      action,
			payload:     payload,
		})
	}
}

// fakeTenant is the tenant of the fake server.
const fakeTenant = "t12345"

// notification2Matches reports whether the subscription covers the item: a
// subscription of the tenant context whose API filter holds the API or "*", or
// a subscription of the mo context for the source of the item whose API filter
// matches (an empty filter matches every API).
func notification2Matches(sub json.RawMessage, api, sourceID string) bool {
	var s struct {
		Context string `json:"context"`
		Source  struct {
			ID string `json:"id"`
		} `json:"source"`
		SubscriptionFilter struct {
			APIs []string `json:"apis"`
		} `json:"subscriptionFilter"`
	}
	if json.Unmarshal(sub, &s) != nil {
		return false
	}
	apis := s.SubscriptionFilter.APIs
	holds := false
	for _, a := range apis {
		if a == "*" || strings.EqualFold(a, api) {
			holds = true
		}
	}
	switch s.Context {
	case "tenant":
		return holds
	case "mo":
		return s.Source.ID == sourceID && (len(apis) == 0 || holds)
	}
	return false
}

// signNotification2Token signs the claims with the key of the server (HS256).
func (s *notification2State) signToken(claims jwt.MapClaims) string {
	signed, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.delivery.key)
	return signed
}

// parseToken checks the signature and the expiry of a token of this server and
// returns the subscriber and the subscription name of its claims.
func (s *notification2State) parseToken(raw string) (subscriber, subscription string, err error) {
	claims := jwt.MapClaims{}
	_, err = jwt.NewParser(jwt.WithValidMethods([]string{"HS256"}), jwt.WithLeeway(notification2TokenLeeway)).ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
		return s.delivery.key, nil
	})
	if err != nil {
		return "", "", err
	}
	subscriber, _ = claims["sub"].(string)
	topic, _ := claims["topic"].(string)
	if i := strings.Index(topic, "/"); i >= 0 {
		subscription = topic[i+1:]
	} else {
		subscription = topic
	}
	if subscriber == "" || subscription == "" {
		return "", "", fmt.Errorf("token without subscriber or subscription")
	}
	return subscriber, subscription, nil
}

// answerInvalidToken answers 401 to a token this server did not sign.
func answerInvalidToken(w http.ResponseWriter, err error) {
	writeError(w, http.StatusUnauthorized, "security/Unauthorized", "Token is invalid: "+err.Error()) //nolint:misspell
}

// notification2TokenLeeway is the time a token may be past its expiry for the
// upgrade. It is the leeway of the SDK, which keeps using a token that expired
// less than five seconds ago.
const notification2TokenLeeway = 5 * time.Second
