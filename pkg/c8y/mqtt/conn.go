package mqtt

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/statequeue"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

const (
	// streamBuffer is how many messages a stream holds before it is too slow.
	streamBuffer = 1024
	// coreMaxPayload is the largest message of Core MQTT, which closes the
	// connection without a reason for a larger one.
	coreMaxPayload = 16184
	// disconnectTimeout is how long Close waits for the DISCONNECT.
	disconnectTimeout = 2 * time.Second
	// releaseTimeout is how long the end of a stream waits for UNSUBSCRIBE.
	releaseTimeout = 5 * time.Second
)

// coreTopics are the first levels of the topics which Core MQTT knows. It
// acknowledges a publish to another topic and drops it.
var coreTopics = []string{"s", "t", "q", "c", "error", "event", "alarm", "measurement", "inventory", "operation", "devicecontrol", "identity"}

// timing of the reconnects.
type timing struct {
	// delay before the first reconnect, doubled for each further one.
	delay, maxDelay time.Duration
	// stable is how long a restored connection has to live: a loss before that
	// ends the connection, so that two clients do not push each other out.
	stable time.Duration
}

var defaultTiming = timing{delay: time.Second, maxDelay: 30 * time.Second, stable: 30 * time.Second}

// session is one network connection to the broker.
type session struct {
	transport transport
	gone      chan struct{} // closed when the connection is lost
	err       error         // why, set before gone is closed
}

// subscription is one stream of Subscribe.
type subscription struct {
	filters []string
	ch      chan Message
	err     error // why ch was closed, guarded by Conn.mu
}

// Conn is a connection to an MQTT endpoint. Its methods are safe to use from
// several goroutines.
type Conn struct {
	endpoint Endpoint
	clientID string
	dry      bool
	log      *slog.Logger
	timing   timing
	onState  func(stream.State, error)
	states   statequeue.Queue

	// open dials the broker and logs in.
	open func(ctx context.Context, events events) (transport, error)

	ctx    context.Context // ends with Close
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// op serializes SUBSCRIBE and UNSUBSCRIBE: the holder has put a value in.
	op chan struct{}

	mu      sync.Mutex
	session *session // nil while there is no connection
	fatal   error    // why the connection ended for good
	closed  bool
	subs    map[*subscription]struct{}
	refs    map[string]int  // streams per topic filter
	broker  map[string]bool // topic filters subscribed at the broker
}

func newConn(endpoint Endpoint, clientID string, log *slog.Logger) *Conn {
	ctx, cancel := context.WithCancel(context.Background())
	return &Conn{
		endpoint: endpoint,
		clientID: clientID,
		log:      log,
		timing:   defaultTiming,
		ctx:      ctx,
		cancel:   cancel,
		op:       make(chan struct{}, 1),
		subs:     map[*subscription]struct{}{},
		refs:     map[string]int{},
		broker:   map[string]bool{},
	}
}

// Connect opens a connection to Core MQTT or to the MQTT Service, with the
// host, tenant, TLS, proxy and dial settings of the client. It tries once.
// Without a deadline in ctx, dialing and login together take at most 30 s. The
// end of ctx does not close the connection: call [Conn.Close].
//
// In a dry run (api.WithDryRun) nothing is connected and no credentials are
// needed.
func Connect(ctx context.Context, client *api.Client, opts Options) (*Conn, error) {
	fail := func(err error) (*Conn, error) {
		var e *Error
		if errors.As(err, &e) {
			return nil, err
		}
		e = &Error{Op: "connect", Endpoint: opts.Endpoint, ClientID: opts.ClientID, Err: err}
		var refused *reasonError
		switch {
		case errors.Is(err, ErrNoCredentials):
			e.Hint = hintToken
		case errors.As(err, &refused):
		default:
			e.Hint = networkHint(opts.Endpoint, err)
		}
		return nil, e
	}
	switch {
	case client == nil:
		return fail(errors.New("no API client"))
	case opts.ClientID == "":
		return fail(errors.New("Options.ClientID is required"))
	case opts.Endpoint != Core && opts.Endpoint != Service:
		return fail(fmt.Errorf("unknown endpoint %d", opts.Endpoint))
	}
	addr, err := resolveAddress(client.BaseURL(), opts.Endpoint, opts.URL)
	if err != nil {
		return fail(err)
	}
	c := newConn(opts.Endpoint, opts.ClientID, client.Logger())
	c.onState = opts.OnStateChange
	if api.IsDryRun(ctx) {
		c.dry = true
		return c, nil
	}

	l, err := resolveLogin(ctx, client, opts)
	if err != nil {
		return fail(err)
	}
	if l.certificate != nil && !addr.secure() {
		return fail(wrap(ErrNotSupported, errors.New("a certificate needs TLS (mqtts://)")))
	}
	if l.certificate != nil && addr.websocket() {
		return fail(wrap(ErrNotSupported, errors.New("a certificate does not work over a websocket")))
	}
	if !addr.secure() && l.password != "" && !loopback(addr.host) {
		c.log.Warn("mqtt: the password is sent without TLS", "address", addr.String())
	}
	log := libraryLog{log: c.log, secret: l.password}
	c.open = func(ctx context.Context, ev events) (transport, error) {
		conn, err := dial(ctx, client.WebsocketDialer(), addr, l.certificate)
		if err != nil {
			return nil, err
		}
		conn = newLossConn(conn)
		var t transport = &coreTransport{events: ev, log: log}
		if opts.Endpoint == Service {
			t = &serviceTransport{events: ev, log: log}
		}
		if err := t.connect(ctx, conn, l); err != nil {
			_ = conn.Close()
			return nil, err
		}
		return t, nil
	}
	if err := c.start(ctx); err != nil {
		var refused *reasonError
		if errors.As(err, &refused) {
			hint, sentinel := connectRefusal(c.endpoint, refused.code, l)
			if sentinel != nil {
				err = wrap(sentinel, err)
			}
			return fail(&Error{Op: "connect", Endpoint: c.endpoint, ClientID: c.clientID, Code: refused.code, Reason: reasonName(refused.code, refused.reason), Hint: hint, Err: err})
		}
		return fail(err)
	}
	return c, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// start makes the first connection and watches it.
func (c *Conn) start(ctx context.Context) error {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	s, err := c.newSession(ctx)
	if err != nil {
		c.cancel()
		// A proxy or a websocket reports only the connection it lost, and may do
		// so a moment before the timer of ctx.
		end := ctx.Err()
		if deadline, ok := ctx.Deadline(); end == nil && ok && !time.Now().Before(deadline) {
			end = context.DeadlineExceeded
		}
		if end != nil && !errors.Is(err, end) {
			err = wrap(end, err)
		}
		return err
	}
	c.mu.Lock()
	c.session = s
	c.mu.Unlock()
	c.emit(stream.StateConnected, nil)
	c.wg.Add(1)
	go c.supervise(s)
	return nil
}

func withDefaultTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, ackTimeout)
}

func (c *Conn) newSession(ctx context.Context) (*session, error) {
	s := &session{gone: make(chan struct{})}
	var once sync.Once
	t, err := c.open(ctx, events{
		message: c.dispatch,
		lost: func(err error) {
			once.Do(func() {
				s.err = err
				close(s.gone)
			})
		},
	})
	if err != nil {
		return nil, err
	}
	s.transport = t
	return s, nil
}

// lockOp waits for c.op until ctx or the connection ends. It reports whether it
// got it.
func (c *Conn) lockOp(ctx context.Context) bool {
	select {
	case c.op <- struct{}{}:
		return true
	case <-ctx.Done():
	case <-c.ctx.Done():
	}
	return false
}

func (c *Conn) unlockOp() { <-c.op }

// call runs one request of a transport until ctx or the network connection
// ends. The libraries do not watch ctx while they write, and a write blocks when
// the broker does not read, so the request has its own goroutine. It ends at the
// latest with the network connection, or after writeTimeout.
func call(ctx context.Context, s *session, request func(context.Context) error) error {
	_, err := startCall(ctx, s, request)
	return err
}

// startCall is call for a caller which sends another request that must not
// overtake this one: when it returns early, the request may not be sent yet.
// The channel is closed when the request ended, and nothing of it is sent later.
func startCall(ctx context.Context, s *session, request func(context.Context) error) (<-chan struct{}, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	result := make(chan error, 1)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		result <- request(ctx)
	}()
	select {
	case err := <-result:
		return ended, err
	case <-ctx.Done():
	case <-s.gone:
	}
	select {
	case err := <-result: // an answer wins
		return ended, err
	default:
	}
	if err := ctx.Err(); err != nil {
		return ended, err
	}
	return ended, cmp.Or(s.err, io.ErrUnexpectedEOF)
}

func (c *Conn) emit(state stream.State, err error) {
	c.states.Emit(c.onState, state, err, true)
}

// lossIsFinal returns the error which ends the connection for good after a
// loss, or nil when the connection is restored.
func (c *Conn) lossIsFinal(err error) *Error {
	e := &Error{Op: "connection", Endpoint: c.endpoint, ClientID: c.clientID}
	var (
		disconnect *disconnectError
		closeErr   *websocket.CloseError
	)
	switch {
	case errors.As(err, &disconnect):
		e.Code, e.Reason = disconnect.code, reasonName(disconnect.code, disconnect.reason)
		switch {
		case disconnect.code == 0x98 || disconnect.code == 0x8E:
			e.Err, e.Hint = wrap(ErrReplaced, err), hintReplaced
		case disconnect.code == 0x88 || disconnect.code == 0x89 || disconnect.code == 0x8B:
			return nil
		case disconnect.code >= 0x80:
			e.Err = wrap(ErrConnectionLost, err)
		default:
			e.Err, e.Hint = wrap(ErrConnectionLost, err), hintOrderlyClose
		}
		return e
	case errors.As(err, &closeErr) && closeErr.Code == websocket.CloseNormalClosure,
		errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF):
		// An orderly close. Core MQTT closes the older connection of a client
		// ID like this, without a reason.
		e.Reason = "the platform closed the connection"
		e.Err, e.Hint = wrap(ErrConnectionLost, err), hintOrderlyClose
		return e
	}
	return nil
}

// supervise watches the connection and restores it after a network failure.
func (c *Conn) supervise(s *session) {
	defer c.wg.Done()
	var restored time.Time
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-s.gone:
		}
		if c.ctx.Err() != nil {
			return
		}
		final := c.lossIsFinal(s.err)
		if final == nil && !restored.IsZero() && time.Since(restored) < c.timing.stable {
			final = &Error{Op: "connection", Endpoint: c.endpoint, ClientID: c.clientID, Reason: "lost again shortly after a reconnect",
				Hint: hintOrderlyClose, Err: wrap(ErrConnectionLost, s.err)}
		}
		c.drop(s)
		if final != nil {
			c.fail(final)
			return
		}
		c.mu.Lock()
		c.session = nil
		clear(c.broker)
		c.mu.Unlock()
		c.emit(stream.StateReconnecting, wrap(ErrConnectionLost, s.err))
		if s = c.reconnect(); s == nil {
			return
		}
		restored = time.Now()
	}
}

// drop releases a connection.
func (c *Conn) drop(s *session) {
	ctx, cancel := context.WithTimeout(context.Background(), disconnectTimeout)
	defer cancel()
	_ = s.transport.disconnect(ctx)
}

// reconnect connects again with a growing pause and subscribes the topics of
// the streams. It returns nil when the connection was closed or refused.
func (c *Conn) reconnect() *session {
	delay := c.timing.delay
	for {
		pause := delay + time.Duration(rand.Int64N(int64(delay)/5+1))
		delay = min(delay*2, c.timing.maxDelay)
		select {
		case <-c.ctx.Done():
			return nil
		case <-time.After(pause):
		}
		ctx, cancel := context.WithTimeout(c.ctx, ackTimeout)
		s, err := c.newSession(ctx)
		if err == nil {
			err = c.resubscribe(ctx, s)
		}
		cancel()
		if c.ctx.Err() != nil {
			if s != nil {
				c.drop(s)
			}
			return nil
		}
		if err == nil {
			return s
		}
		if s != nil {
			c.drop(s)
		}
		var refused *reasonError
		if errors.As(err, &refused) && (refused.topic != "" || finalRefusal(refused.code)) {
			e := &Error{Op: "connection", Endpoint: c.endpoint, ClientID: c.clientID, Topic: refused.topic, Code: refused.code,
				Reason: reasonName(refused.code, refused.reason), Err: wrap(ErrNotAuthorized, err)}
			if refused.topic != "" {
				e.Err, e.Hint = wrap(ErrSubscriptionRefused, err), subscribeRefusal(c.endpoint, refused.topic)
			}
			c.fail(e)
			return nil
		}
		c.log.Debug("mqtt reconnect failed", "clientID", c.clientID, "endpoint", c.endpoint.String(), "err", err)
	}
}

// resubscribe subscribes the topics of the streams on a new connection and
// makes it the current one.
func (c *Conn) resubscribe(ctx context.Context, s *session) error {
	if !c.lockOp(ctx) {
		return ErrClosed
	}
	defer c.unlockOp()
	c.mu.Lock()
	var topics []string
	for topic, n := range c.refs {
		if n > 0 {
			topics = append(topics, topic)
		}
	}
	c.mu.Unlock()
	slices.Sort(topics)
	if len(topics) > 0 {
		err := call(ctx, s, func(ctx context.Context) error { return s.transport.subscribe(ctx, topics) })
		if err != nil {
			return err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	for _, topic := range topics {
		c.broker[topic] = true
	}
	c.session = s
	c.emit(stream.StateConnected, nil)
	return nil
}

// fail ends the connection for good.
func (c *Conn) fail(err *Error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.fatal, c.session = err, nil
	for s := range c.subs {
		c.endLocked(s, err)
	}
	c.emit(stream.StateRejected, err)
}

// endLocked removes a stream and closes its channel.
func (c *Conn) endLocked(s *subscription, err error) {
	if c.removeLocked(s) {
		s.err = err
		close(s.ch)
	}
}

// removeLocked removes a stream from the topics. It reports whether it was
// there.
func (c *Conn) removeLocked(s *subscription) bool {
	if _, ok := c.subs[s]; !ok {
		return false
	}
	delete(c.subs, s)
	for _, filter := range s.filters {
		if c.refs[filter]--; c.refs[filter] <= 0 {
			delete(c.refs, filter)
		}
	}
	return true
}

// dispatch gives a received message to the streams with a matching filter. It
// runs in the reading goroutine and never blocks.
func (c *Conn) dispatch(m Message) {
	m.Time = time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	for s := range c.subs {
		if !slices.ContainsFunc(s.filters, func(f string) bool { return topicMatches(f, m.Topic) }) {
			continue
		}
		msg := m
		msg.Payload = slices.Clone(m.Payload)
		select {
		case s.ch <- msg:
		default:
			c.endLocked(s, &Error{Op: "subscribe", Endpoint: c.endpoint, ClientID: c.clientID, Topic: strings.Join(s.filters, " "),
				Err: ErrSlowConsumer})
			c.goLocked(func() { c.release(s.filters) })
		}
	}
}

// goLocked runs f in a goroutine which Close waits for, unless the connection
// is closed. It reports whether it did. The caller holds c.mu.
func (c *Conn) goLocked(f func()) bool {
	if c.closed {
		return false
	}
	c.wg.Go(f)
	return true
}

// release unsubscribes the filters which no stream uses any more.
func (c *Conn) release(filters []string) {
	if !c.lockOp(c.ctx) {
		return
	}
	defer c.unlockOp()
	c.releaseLocked(filters)
}

// releaseLocked is release with c.op held.
func (c *Conn) releaseLocked(filters []string) {
	c.mu.Lock()
	var unused []string
	for _, f := range filters {
		if c.refs[f] == 0 && c.broker[f] {
			unused = append(unused, f)
			delete(c.broker, f)
		}
	}
	s := c.session
	c.mu.Unlock()
	if s == nil || len(unused) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(c.ctx, releaseTimeout)
	defer cancel()
	err := call(ctx, s, func(ctx context.Context) error { return s.transport.unsubscribe(ctx, unused) })
	if err != nil {
		c.log.Debug("mqtt unsubscribe failed", "clientID", c.clientID, "topics", unused, "err", err)
	}
}

// wireQoS is the QoS of Message.QoS on the wire: 0 is the default, which is 1.
func wireQoS(qos int) byte {
	switch {
	case qos < 0:
		return 0
	case qos == 0:
		return 1
	}
	return byte(qos)
}

// checkPublish checks a message before it is sent.
func (c *Conn) checkPublish(msg Message) error {
	e := &Error{Op: "publish", Endpoint: c.endpoint, ClientID: c.clientID, Topic: msg.Topic}
	unsupported := func(reason, hint string) error {
		e.Reason, e.Hint, e.Err = reason, hint, ErrNotSupported
		return e
	}
	switch {
	case msg.Topic == "" || strings.ContainsAny(msg.Topic, "+#\x00"):
		e.Err = errors.New("the topic must not be empty or have +, # or NUL")
		return e
	case msg.QoS < AtMostOnce || msg.QoS > 2:
		e.Err = fmt.Errorf("invalid QoS %d", msg.QoS)
		return e
	}
	if c.endpoint == Service {
		switch {
		case msg.QoS == 2:
			return unsupported("the MQTT Service has no QoS 2", "")
		case msg.Retain:
			return unsupported("the MQTT Service has no retained messages", "")
		}
		return nil
	}
	first, _, _ := strings.Cut(msg.Topic, "/")
	switch {
	case !slices.Contains(coreTopics, first):
		return unsupported("Core MQTT does not know the topic and would drop the message", hintCoreTopics)
	case len(msg.Payload) > coreMaxPayload:
		return unsupported(fmt.Sprintf("the payload has %d bytes, Core MQTT accepts %d", len(msg.Payload), coreMaxPayload), "")
	}
	return nil
}

// stateError is why a request can not be sent now, or nil. The caller holds
// c.mu.
func (c *Conn) stateError(op, topic string) (*session, error) {
	e := &Error{Op: op, Endpoint: c.endpoint, ClientID: c.clientID, Topic: topic}
	switch {
	case c.closed:
		e.Err = ErrClosed
	case c.fatal != nil:
		var fatal *Error
		if errors.As(c.fatal, &fatal) {
			e.Code, e.Reason, e.Hint = fatal.Code, fatal.Reason, fatal.Hint
		}
		e.Err = c.fatal
	case c.session == nil:
		e.Err, e.Hint = ErrConnectionLost, hintNothingSent
	default:
		return c.session, nil
	}
	return nil, e
}

// Publish sends a message and returns after the acknowledgement of the broker
// (QoS 1, the default, or 2) or after writing it (QoS 0). Without a deadline
// in ctx it waits at most 30 s. A message is never sent a second time: after
// [ErrConnectionLost] the hint of the error says whether it may have arrived.
func (c *Conn) Publish(ctx context.Context, msg Message) error {
	if err := c.checkPublish(msg); err != nil {
		return err
	}
	if c.dry || api.IsDryRun(ctx) {
		c.log.Debug("DRY RUN", "mqtt", "publish", "endpoint", c.endpoint.String(), "clientID", c.clientID,
			"topic", msg.Topic, "qos", wireQoS(msg.QoS), "bytes", len(msg.Payload))
		return nil
	}
	c.mu.Lock()
	s, err := c.stateError("publish", msg.Topic)
	c.mu.Unlock()
	if err != nil {
		return err
	}
	e := &Error{Op: "publish", Endpoint: c.endpoint, ClientID: c.clientID, Topic: msg.Topic}
	if e.Err = ctx.Err(); e.Err != nil {
		return e // nothing was sent
	}
	// 16 bytes are more than the header and the properties of a PUBLISH
	if limit := s.transport.maxPacket(); limit > 0 && len(msg.Payload)+len(msg.Topic)+16 > limit {
		e.Reason, e.Err = fmt.Sprintf("the message is larger than the %d bytes which the broker accepts", limit), ErrNotSupported
		return e
	}

	pctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	defer context.AfterFunc(c.ctx, cancel)()
	// The write may still wait when ctx ended and the caller reuses the payload
	msg.Payload = slices.Clone(msg.Payload)
	err = call(pctx, s, func(ctx context.Context) error { return s.transport.publish(ctx, msg) })
	if err == nil {
		return nil
	}
	var refused *reasonError
	switch {
	case errors.As(err, &refused):
		e.Code, e.Reason, e.Err = refused.code, reasonName(refused.code, refused.reason), wrap(ErrPublishRefused, err)
		if c.endpoint == Service && refused.code == 0x87 {
			e.Hint = hintServiceTopics
		}
	case c.ctx.Err() != nil:
		e.Err, e.Hint = ErrClosed, hintMayHaveArrived
	case ctx.Err() != nil:
		e.Err, e.Hint = ctx.Err(), hintMayHaveArrived
	case errors.Is(pctx.Err(), context.DeadlineExceeded):
		e.Err, e.Hint = context.DeadlineExceeded, "The broker did not acknowledge the message. "+hintMayHaveArrived
	default:
		e.Reason, e.Err, e.Hint = "connection lost", wrap(ErrConnectionLost, err), hintMayHaveArrived
	}
	return e
}

// validFilter reports whether a topic filter is valid: # only as the last
// level, + only as a whole level.
func validFilter(filter string) bool {
	if filter == "" || strings.ContainsRune(filter, 0) {
		return false
	}
	levels := strings.Split(filter, "/")
	for i, level := range levels {
		if level == "#" && i == len(levels)-1 || level == "+" {
			continue
		}
		if strings.ContainsAny(level, "+#") {
			return false
		}
	}
	return true
}

// topicMatches reports whether a topic matches a filter.
func topicMatches(filter, topic string) bool {
	if strings.HasPrefix(topic, "$") && (strings.HasPrefix(filter, "#") || strings.HasPrefix(filter, "+")) {
		return false
	}
	f, t := strings.Split(filter, "/"), strings.Split(topic, "/")
	for i, level := range f {
		if level == "#" {
			return true
		}
		if i >= len(t) || level != "+" && level != t[i] {
			return false
		}
	}
	return len(f) == len(t)
}

// Subscribe subscribes to the topic filters with QoS 1 and returns the stream
// of their messages, after the broker acknowledged them. It never returns nil:
// when it fails, Err of the stream has the error at once and Items yields it
// once.
//
// Close the stream, or end ctx, to leave the topics. Without a deadline in ctx
// the acknowledgement may take 30 s. The last stream of a
// topic unsubscribes it. A second stream of a topic does not subscribe again,
// so it sees only the messages which arrive from then on. A stream which is not
// read ends with [ErrSlowConsumer] when 1024 messages wait.
//
// On Core MQTT two clients with one client ID can both stay connected, and only
// the newer one gets operations.
func (c *Conn) Subscribe(ctx context.Context, topics ...string) *stream.Stream[Message] {
	if ctx == nil {
		ctx = context.Background()
	}
	s, err := c.subscribe(ctx, topics)
	if err != nil {
		return stream.New(stream.Config[Message]{Ctx: ctx, Err: err})
	}
	stop := context.AfterFunc(ctx, func() { c.leave(s) })
	return stream.New(stream.Config[Message]{
		Ctx:    ctx,
		Source: stream.Chan(s.ch, func(m Message) Message { return m }),
		Cause: func() error {
			c.mu.Lock()
			defer c.mu.Unlock()
			return s.err
		},
		Cleanup: func() {
			stop()
			c.leave(s)
		},
	})
}

// leave removes a stream which the caller ended.
func (c *Conn) leave(s *subscription) {
	c.mu.Lock()
	released := make(chan struct{})
	started := c.removeLocked(s) && c.goLocked(func() {
		defer close(released)
		c.release(s.filters)
	})
	c.mu.Unlock()
	if !started {
		return
	}
	select {
	case <-released:
	case <-time.After(releaseTimeout): // the broker does not answer
	}
}

func (c *Conn) subscribe(ctx context.Context, topics []string) (*subscription, error) {
	e := &Error{Op: "subscribe", Endpoint: c.endpoint, ClientID: c.clientID, Topic: strings.Join(topics, " ")}
	if len(topics) == 0 {
		e.Err = errors.New("no topic")
		return nil, e
	}
	sub := &subscription{ch: make(chan Message, streamBuffer)}
	for _, topic := range topics {
		if !validFilter(topic) {
			e.Err = fmt.Errorf("invalid topic filter %q", topic)
			return nil, e
		}
		if !slices.Contains(sub.filters, topic) {
			sub.filters = append(sub.filters, topic)
		}
	}
	if c.dry || api.IsDryRun(ctx) {
		close(sub.ch)
		return sub, nil
	}

	sctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	defer context.AfterFunc(c.ctx, cancel)()
	if ctx.Err() != nil || !c.lockOp(sctx) {
		e.Err = c.endError(ctx, sctx.Err())
		return nil, e
	}
	unlock := true
	defer func() {
		if unlock {
			c.unlockOp()
		}
	}()
	c.mu.Lock()
	s, err := c.stateError("subscribe", e.Topic)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	// The stream is there before SUBSCRIBE is sent, so that a message which
	// comes with the acknowledgement is not lost.
	c.subs[sub] = struct{}{}
	var missing []string
	for _, f := range sub.filters {
		c.refs[f]++
		if !c.broker[f] {
			missing = append(missing, f)
		}
	}
	c.mu.Unlock()
	if len(missing) == 0 {
		return sub, nil
	}

	ended, err := startCall(sctx, s, func(ctx context.Context) error { return s.transport.subscribe(ctx, missing) })

	c.mu.Lock()
	if err == nil {
		for _, f := range missing {
			c.broker[f] = true
		}
		c.mu.Unlock()
		return sub, nil
	}
	c.removeLocked(sub)
	var refused *reasonError
	if errors.As(err, &refused) {
		for _, f := range refused.granted {
			c.broker[f] = true
		}
		e.Topic, e.Code, e.Reason = refused.topic, refused.code, reasonName(refused.code, refused.reason)
		e.Hint, e.Err = subscribeRefusal(c.endpoint, refused.topic), wrap(ErrSubscriptionRefused, err)
	} else {
		// The broker may still subscribe the topics, and would then send the
		// operations of a device to nobody.
		for _, f := range missing {
			c.broker[f] = true
		}
		e.Err = c.endError(ctx, err)
	}
	// Give up the topics, without letting the caller wait. The goroutine takes
	// over c.op, so that no other stream counts on them.
	unlock = !c.goLocked(func() {
		defer c.unlockOp()
		select { // an UNSUBSCRIBE before the SUBSCRIBE would leave the topics
		case <-ended:
		case <-s.gone:
		case <-c.ctx.Done():
		case <-time.After(releaseTimeout): // the broker does not read
		}
		c.releaseLocked(missing)
	})
	c.mu.Unlock()
	return nil, e
}

// endError is why a subscribe ended without an answer of the broker.
func (c *Conn) endError(ctx context.Context, err error) error {
	switch {
	case c.ctx.Err() != nil:
		return ErrClosed
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("the broker did not acknowledge the topics: %w", err)
	}
	return wrap(ErrConnectionLost, err)
}

// Close sends DISCONNECT and ends every stream without an error. A waiting
// Publish returns [ErrClosed]. A second call does nothing.
func (c *Conn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	s := c.session
	c.session = nil
	for sub := range c.subs {
		c.endLocked(sub, nil)
	}
	c.mu.Unlock()
	c.cancel()
	if s != nil {
		c.drop(s)
	}
	c.wg.Wait()
	if !c.dry {
		c.emit(stream.StateClosed, nil)
	}
	return nil
}
