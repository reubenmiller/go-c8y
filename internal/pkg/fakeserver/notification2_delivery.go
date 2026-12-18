package fakeserver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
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
	if conn.Closed() {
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
	itemType, _ := doc["type"].(string)
	description := "/" + fakeTenant + "/" + api + "/" + sourceID
	for _, q := range queues {
		named, ok := subs[q.subscription]
		if !ok {
			// The subscription was deleted: its queue goes with it.
			fs.Notification2.delivery.drop(q)
			continue
		}
		if !slices.ContainsFunc(named, func(sub json.RawMessage) bool {
			return notification2Matches(sub, api, sourceID, itemType, fs.isDescendant)
		}) {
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

// notification2Subscription is the part of a subscription the delivery needs.
type notification2Subscription struct {
	Context string `json:"context"`
	Source  struct {
		ID string `json:"id"`
	} `json:"source"`
	SubscriptionFilter struct {
		APIs       []string `json:"apis"`
		TypeFilter string   `json:"typeFilter"`
	} `json:"subscriptionFilter"`
}

// notification2Matches reports whether the subscription covers the item: a
// subscription of the tenant context whose API filter holds the API or "*", or
// a subscription of the mo context for the source of the item whose API filter
// matches (an empty filter matches every API). With alarmsWithChildren or
// eventsWithChildren the mo context covers the alarms or events of the
// descendants of its source too; below tells whether id is the root or one of
// its descendants. A typeFilter limits the delivery to the items of those types.
func notification2Matches(sub json.RawMessage, api, sourceID, itemType string, below func(root, id string) bool) bool {
	var s notification2Subscription
	if json.Unmarshal(sub, &s) != nil {
		return false
	}
	if types, ok := parseTypeFilter(s.SubscriptionFilter.TypeFilter); !ok || (types != nil && !slices.Contains(types, itemType)) {
		return false
	}
	apis := s.SubscriptionFilter.APIs
	holds, withChildren := false, false
	for _, a := range apis {
		if a == "*" || strings.EqualFold(a, api) {
			holds = true
		}
		if (api == "alarms" || api == "events") && strings.EqualFold(a, api+"WithChildren") {
			withChildren = true
		}
	}
	switch s.Context {
	case "tenant":
		return holds
	case "mo":
		if s.Source.ID == sourceID && (len(apis) == 0 || holds || withChildren) {
			return true
		}
		return withChildren && below != nil && below(s.Source.ID, sourceID)
	}
	return false
}

// typeFilterTerm is one type of a typeFilter: single-quoted, double-quoted or
// bare. The platform accepts all three, also mixed (live check L1, fact 5).
const typeFilterTerm = `(?:'([^']+)'|"([^"]+)"|([^\s'"]+))`

// typeFilterOr is the "or" of a typeFilter, in either case.
const typeFilterOr = `\s+(?:or|OR)\s+`

var (
	typeFilterPattern = regexp.MustCompile(`^` + typeFilterTerm + `(?:` + typeFilterOr + typeFilterTerm + `)*$`)
	typeFilterItem    = regexp.MustCompile(typeFilterTerm)
	// typeFilterWithAnd is a typeFilter with "and" between terms, which the
	// platform refuses with its own message (live check L1, fact 5).
	typeFilterWithAnd = regexp.MustCompile(`^` + typeFilterTerm + `(?:(?:` + typeFilterOr + `|\s+(?:and|AND)\s+)` + typeFilterTerm + `)*$`)
)

// validTypeFilter reports whether parseTypeFilter accepts expr.
func validTypeFilter(expr string) bool {
	_, ok := parseTypeFilter(expr)
	return ok
}

// typeFilterRefusal returns the error type and the message of the 422 answer
// to a typeFilter which parseTypeFilter refuses: the platform's answer for
// "and", and a message of the fake for any other expression.
func typeFilterRefusal(expr string) (errorType, message string) {
	if typeFilterWithAnd.MatchString(strings.TrimSpace(expr)) {
		return "reliable-notification/Invalid Data", "Invalid typeFilter expression: Unsupported operator: and : Unsupported operator: and"
	}
	return "notification2/Invalid Data", "Unsupported typeFilter: use a type or types joined with or, for example 'a' or 'b'"
}

// parseTypeFilter returns the types of a typeFilter expression: a type or types
// joined with "or", each quoted with ' or " or bare. No expression gives a nil
// list. ok is false for an expression the platform refuses (for example one
// with "and") or the fake does not support.
func parseTypeFilter(expr string) (types []string, ok bool) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, true
	}
	if !typeFilterPattern.MatchString(expr) {
		return nil, false
	}
	// split on the "or" between terms: a term never holds a space unless quoted
	for _, m := range typeFilterItem.FindAllStringSubmatch(expr, -1) {
		if m[3] == "or" || m[3] == "OR" {
			// a bare "or" between the terms is the operator, not a type
			continue
		}
		types = append(types, m[1]+m[2]+m[3])
	}
	return types, true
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
	_, err = jwt.NewParser(jwt.WithValidMethods([]string{"HS256"}), jwt.WithoutClaimsValidation()).ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
		return s.delivery.key, nil
	})
	if err != nil {
		return "", "", err
	}
	// The platform allows no clock skew (live check L1, fact 4).
	if exp, expErr := claims.GetExpirationTime(); expErr == nil && exp != nil {
		if now := time.Now(); !now.Before(exp.Time) {
			keyHash := sha256.Sum256(s.delivery.key)
			return "", "", n2TokenExpired{
				keyHash: hex.EncodeToString(keyHash[:]),
				message: fmt.Sprintf("JWT expired at %s. Current time: %s, a difference of %d milliseconds. Allowed clock skew: 0 milliseconds.",
					exp.UTC().Format("2006-01-02T15:04:05Z"), now.UTC().Format("2006-01-02T15:04:05Z"), now.Sub(exp.Time).Milliseconds()),
			}
		}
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

// n2TokenExpired is the platform's reason for a token past its exp. The
// platform names the SHA256 of its public key in the message (live check L1,
// fact 4); the fake names the SHA256 of its signing key.
type n2TokenExpired struct {
	keyHash string
	message string
}

func (e n2TokenExpired) Error() string { return e.message }

// answerInvalidToken answers a refused token like the platform does: with the
// Jetty error page, 400 for an empty token and 401 for one the server cannot
// verify (a malformed or an expired one).
func answerInvalidToken(w http.ResponseWriter, r *http.Request, token string, err error) {
	if token == "" {
		writeJettyPage(w, r, http.StatusBadRequest, "Invalid query params: JWT String argument cannot be null or empty.")
		return
	}
	ending := token
	if len(ending) > 10 {
		ending = ending[len(ending)-10:]
	}
	prefix := "Failed to create producer/consumer: Exception when verifying claims of Notifications 2.0 token ending " + ending
	var expired n2TokenExpired
	if errors.As(err, &expired) {
		writeJettyPage(w, r, http.StatusUnauthorized, prefix+" (public key SHA256 signature: "+expired.keyHash+"): "+expired.message)
		return
	}
	cause := strings.NewReplacer("\n", " ", "\r", " ").Replace(err.Error())
	writeJettyPage(w, r, http.StatusUnauthorized, prefix+" : "+cause)
}

// writeJettyPage answers with the HTML error page of the platform's Jetty: the
// status and the message are in the title and in the h2 heading.
func writeJettyPage(w http.ResponseWriter, r *http.Request, status int, message string) {
	msg := html.EscapeString(message)
	page := fmt.Sprintf(`<html>
<head>
<meta http-equiv="Content-Type" content="text/html;charset=ISO-8859-1"/>
<title>Error %[1]d %[2]s</title>
</head>
<body><h2>HTTP ERROR %[1]d %[2]s</h2>
<table>
<tr><th>URI:</th><td>%[3]s</td></tr>
<tr><th>STATUS:</th><td>%[1]d</td></tr>
<tr><th>MESSAGE:</th><td>%[2]s</td></tr>
<tr><th>SERVLET:</th><td>-</td></tr>
</table>
<hr><a href="https://jetty.org/">Powered by Jetty://</a><hr/>

</body>
</html>
`, status, msg, html.EscapeString(r.URL.Path))
	w.Header().Set("Content-Type", "text/html;charset=iso-8859-1")
	w.Header().Set("Cache-Control", "must-revalidate,no-cache,no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(page))
}

// isDescendant reports whether id is root or below it: a child asset, child
// device or child addition, through every level.
func (fs *FakeServer) isDescendant(root, id string) bool {
	return fs.descendants(root, []map[string][]string{fs.ChildAssets, fs.ChildDevices, fs.ChildAdditions})[id]
}
