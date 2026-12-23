package fakeserver

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// The fake MQTT broker answers Core MQTT and the MQTT Service like the
// platform. The rules and where they differ from the platform are in
// docs/maintainers/FAKESERVER_COVERAGE.md.

// The names of the two endpoints.
const (
	MQTTCore    = "core"
	MQTTService = "service"
)

const (
	coreMaxPayload   = 16184
	serviceMaxPacket = 133120
	// How long the older connection of a client ID lives after a second one.
	coreReplaceDelay    = 500 * time.Millisecond
	serviceReplaceDelay = 300 * time.Millisecond
	// mqttServiceRole is the role of the permission "Mqtt service" ADMIN. Its
	// ID was not checked on the platform.
	mqttServiceRole = "ROLE_MQTT_SERVICE_ADMIN"
)

var (
	coreTopicLevels      = []string{"s", "t", "q", "c", "error", "event", "alarm", "measurement", "inventory", "operation", "devicecontrol", "identity"}
	smartrestTopicLevels = []string{"s", "t", "q", "c"}
)

// MQTTConnection describes an open connection to the fake broker.
type MQTTConnection struct {
	Endpoint string   `json:"endpoint"`
	ClientID string   `json:"clientId"`
	Protocol int      `json:"protocolVersion"`
	Username string   `json:"username"`
	Topics   []string `json:"subscriptions"`
}

// MQTTBroker is the fake broker of a FakeServer. Its methods inject faults.
type MQTTBroker struct {
	fs *FakeServer

	mu        sync.Mutex
	clients   []*mqttClient // in the order they connected
	listeners []net.Listener
	urls      map[string]string
	handler   http.Handler
	keepOlder int
	refuse    map[string]*mqttRefusal
	connects  int
	delivered map[string]bool // operation ids sent to a device
	closed    bool

	// devices serializes the creation of devices.
	devices sync.Mutex
	wg      sync.WaitGroup
}

type mqttRefusal struct {
	code  byte
	count int
}

// mqttClient is one connection.
type mqttClient struct {
	broker   *MQTTBroker
	endpoint string
	conn     net.Conn

	version    byte
	clientID   string
	device     string // the external ID of the device of the client ID
	username   string
	certDevice bool

	writeMu sync.Mutex
	nextID  uint16

	mu   sync.Mutex
	subs map[string]byte // filter -> granted QoS
}

func newMQTTBroker(fs *FakeServer) *MQTTBroker {
	return &MQTTBroker{fs: fs, urls: map[string]string{}, refuse: map[string]*mqttRefusal{}, delivered: map[string]bool{}}
}

// StartMQTT starts the MQTT broker on free loopback ports, with TLS when the
// server uses TLS. It does nothing when the broker runs already.
func (fs *FakeServer) StartMQTT() error {
	return fs.StartMQTTOn("", "")
}

// StartMQTTOn is StartMQTT on the given addresses (empty picks a free port).
func (fs *FakeServer) StartMQTTOn(coreAddr, serviceAddr string) error {
	b := fs.MQTT
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.listeners) > 0 || b.closed {
		return nil
	}
	for _, l := range []struct{ endpoint, addr string }{{MQTTCore, coreAddr}, {MQTTService, serviceAddr}} {
		if l.addr == "" {
			l.addr = "127.0.0.1:0"
		}
		listener, err := net.Listen("tcp", l.addr)
		if err != nil {
			return err
		}
		scheme := "mqtt"
		if fs.Server.TLS != nil {
			scheme = "mqtts"
			cfg := fs.Server.TLS.Clone()
			cfg.ClientAuth = tls.RequestClientCert
			cfg.NextProtos = nil
			listener = tls.NewListener(listener, cfg)
		}
		b.listeners = append(b.listeners, listener)
		b.urls[l.endpoint] = scheme + "://" + listener.Addr().String()
		b.wg.Add(1)
		go b.accept(l.endpoint, listener)
	}
	return nil
}

func (fs *FakeServer) mqttURL(endpoint string) string {
	if err := fs.StartMQTT(); err != nil {
		slog.Error("fake MQTT broker", "err", err)
		return ""
	}
	fs.MQTT.mu.Lock()
	defer fs.MQTT.mu.Unlock()
	return fs.MQTT.urls[endpoint]
}

// MQTTCoreURL returns the address of Core MQTT and starts the broker.
func (fs *FakeServer) MQTTCoreURL() string { return fs.mqttURL(MQTTCore) }

// MQTTServiceURL returns the address of the MQTT Service and starts the broker.
func (fs *FakeServer) MQTTServiceURL() string { return fs.mqttURL(MQTTService) }

// Close stops the MQTT broker and the HTTP server.
func (fs *FakeServer) Close() {
	fs.MQTT.shutdown()
	fs.Server.Close()
}

func (b *MQTTBroker) shutdown() {
	b.mu.Lock()
	b.closed = true
	listeners, clients := b.listeners, slices.Clone(b.clients)
	b.mu.Unlock()
	for _, l := range listeners {
		_ = l.Close()
	}
	for _, c := range clients {
		_ = c.conn.Close()
	}
	b.wg.Wait()
}

func (b *MQTTBroker) accept(endpoint string, l net.Listener) {
	defer b.wg.Done()
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		b.wg.Add(1)
		go func() {
			defer b.wg.Done()
			b.serve(endpoint, conn)
		}()
	}
}

// wsServerConn is the server side of a websocket as a stream of bytes.
type wsServerConn struct {
	net.Conn // the addresses, the deadlines and Close
	ws       *websocket.Conn
	message  io.Reader
}

func (c *wsServerConn) Read(p []byte) (n int, err error) {
	for n == 0 && err == nil {
		if c.message == nil {
			if _, c.message, err = c.ws.NextReader(); err != nil {
				return 0, err
			}
		}
		if n, err = c.message.Read(p); errors.Is(err, io.EOF) {
			c.message, err = nil, nil
		}
	}
	return n, err
}

func (c *wsServerConn) Write(p []byte) (int, error) {
	return len(p), c.ws.WriteMessage(websocket.BinaryMessage, p)
}

// serveWebsocket is Core MQTT over a websocket at /mqtt of the HTTP server.
func (b *MQTTBroker) serveWebsocket(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{Subprotocols: []string{"mqtt"}, CheckOrigin: func(*http.Request) bool { return true }}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	b.mu.Lock()
	closed := b.closed
	if !closed {
		b.wg.Add(1)
	}
	b.mu.Unlock()
	if closed {
		_ = ws.Close()
		return
	}
	defer b.wg.Done()
	b.serve(MQTTCore, &wsServerConn{Conn: ws.NetConn(), ws: ws})
}

// close ends a connection the way the platform does, without a reason.
func (c *mqttClient) close() {
	if w, ok := c.conn.(*wsServerConn); ok {
		_ = w.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "Bye"), time.Now().Add(time.Second))
	}
	_ = c.conn.Close()
}

// reset ends a connection like a network failure.
func (c *mqttClient) reset() {
	raw := c.conn
	switch conn := raw.(type) {
	case *tls.Conn:
		raw = conn.NetConn()
	case *wsServerConn:
		raw = conn.Conn
		if t, ok := raw.(*tls.Conn); ok {
			raw = t.NetConn()
		}
	}
	if tcp, ok := raw.(*net.TCPConn); ok {
		_ = tcp.SetLinger(0)
	}
	_ = raw.Close()
}

// disconnect ends a connection with a reason, which only MQTT 5 can say.
func (c *mqttClient) disconnect(reason byte, text string) {
	if c.version == protocolV5 {
		_ = c.write(disconnectPacket(reason, text))
	}
	c.close()
}

func (c *mqttClient) write(packet []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := c.conn.Write(packet)
	return err
}

// subscribedQoS returns the QoS of the subscription which matches the topic.
func (c *mqttClient) subscribedQoS(topic string) (byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for filter, qos := range c.subs {
		if mqttTopicMatches(filter, topic) {
			return qos, true
		}
	}
	return 0, false
}

// deliver sends a message of the platform to the client, when it subscribed to
// the topic.
func (c *mqttClient) deliver(topic, payload string) bool {
	granted, ok := c.subscribedQoS(topic)
	if !ok {
		return false
	}
	qos := byte(1)
	if topic == "s/e" && c.endpoint == MQTTCore {
		qos = 0
	}
	qos = min(qos, granted)
	c.writeMu.Lock()
	var id uint16
	if qos > 0 {
		if c.nextID++; c.nextID == 0 {
			c.nextID = 1
		}
		id = c.nextID
	}
	c.writeMu.Unlock()
	return c.write(publishPacket(c.version, id, topic, []byte(payload), qos)) == nil
}

func mqttTopicMatches(filter, topic string) bool {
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

// deviceOfClientID is the external ID of a client ID: "d:<id>" and
// "d:<id>:<template>" are the device <id>.
func deviceOfClientID(clientID string) string {
	if rest, ok := strings.CutPrefix(clientID, "d:"); ok {
		rest, _, _ = strings.Cut(rest, ":")
		return rest
	}
	return clientID
}

func (b *MQTTBroker) serve(endpoint string, conn net.Conn) {
	defer conn.Close()
	var peer *x509.Certificate
	_, overWebsocket := conn.(*wsServerConn)
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	reader := bufio.NewReader(conn)
	frame, err := readFrame(reader, serviceMaxPacket)
	if err != nil {
		return
	}
	switch t := conn.(type) {
	case *tls.Conn:
		if certs := t.ConnectionState().PeerCertificates; len(certs) > 0 {
			peer = certs[0]
		}
	case *wsServerConn:
		if tc, ok := t.Conn.(*tls.Conn); ok {
			if certs := tc.ConnectionState().PeerCertificates; len(certs) > 0 {
				peer = certs[0]
			}
		}
	}
	level, ok := connectVersion(frame)
	if !ok {
		return
	}
	if level == protocolV5 && endpoint == MQTTCore {
		// Core MQTT answers like MQTT 3.1.1: "unacceptable protocol version"
		_ = (&mqttClient{conn: conn}).write(connackPacket(4, 0x01))
		return
	}
	p, err := decodePacket(frame, level)
	if err != nil || p.kind != kindConnect {
		return
	}
	c := &mqttClient{broker: b, endpoint: endpoint, conn: conn, version: level, clientID: p.clientID,
		device: deviceOfClientID(p.clientID), username: p.username, subs: map[string]byte{}}

	if code := b.checkConnect(c, p, peer, overWebsocket); code != 0 {
		_ = c.write(connackPacket(c.version, code))
		return
	}
	if !p.clean && endpoint == MQTTService {
		if c.version == protocolV5 {
			_ = c.write(connackPacket(c.version, 0x83))
		}
		return
	}
	_ = conn.SetDeadline(time.Time{})
	if !b.add(c) {
		return
	}
	defer b.remove(c)
	if c.write(connackPacket(c.version, 0)) != nil {
		return
	}

	limit := coreMaxPayload + 1024
	if endpoint == MQTTService {
		limit = serviceMaxPacket
	}
	for {
		frame, err := readFrame(reader, limit)
		if err != nil {
			if errors.Is(err, errPacketTooLarge) {
				c.tooLarge()
			}
			return
		}
		p, err := decodePacket(frame, c.version)
		if err != nil || !b.handle(c, p) {
			return
		}
	}
}

// tooLarge closes the connection of a client whose message is too large.
func (c *mqttClient) tooLarge() {
	if c.endpoint == MQTTService {
		c.disconnect(0x95, "Size of the message sent was too large.")
		return
	}
	c.close()
}

// handle answers one packet. It returns false when the connection has to end.
func (b *MQTTBroker) handle(c *mqttClient, p mqttPacket) bool {
	switch p.kind {
	case kindPublish:
		return b.publish(c, p)
	case kindPubrel:
		return c.write(pubcompPacket(c.version, p.id)) == nil
	case kindSubscribe:
		return b.subscribe(c, p)
	case kindUnsubscribe:
		c.mu.Lock()
		for _, f := range p.filters {
			delete(c.subs, f)
		}
		c.mu.Unlock()
		return c.write(unsubackPacket(c.version, p.id, len(p.filters))) == nil
	case kindPing:
		return c.write(pingrespPacket(c.version)) == nil
	case kindDisconnect:
		return false
	}
	return true
}

// allowed reports whether the client may use the topic or filter.
func (c *mqttClient) allowed(topic string) bool {
	first, _, _ := strings.Cut(topic, "/")
	switch {
	case c.endpoint == MQTTCore:
		return slices.Contains(coreTopicLevels, first)
	case c.certDevice:
		return true
	}
	return slices.Contains(smartrestTopicLevels, first)
}

const notPermitted = "Topic not permitted by the client's MQTT Service roles."

func (b *MQTTBroker) publish(c *mqttClient, p mqttPacket) bool {
	if c.endpoint == MQTTCore && len(p.payload) > coreMaxPayload {
		c.tooLarge()
		return false
	}
	if c.endpoint == MQTTService {
		switch {
		case p.qos == 2:
			c.disconnect(0x9B, "QoS not supported")
			return false
		case p.retain:
			c.disconnect(0x9A, "Retain not supported")
			return false
		}
	}
	ack := func(reason byte, text string) bool {
		if p.qos == 0 {
			return true
		}
		return c.write(ackPacket(c.version, p.qos, p.id, reason, text)) == nil
	}
	if !c.allowed(p.topic) {
		if c.endpoint == MQTTCore {
			slog.Info("fake MQTT: ignored like the platform", "reason", "Core MQTT drops an unknown topic", "topic", p.topic)
			return ack(0, "")
		}
		if c.version != protocolV5 {
			return false
		}
		return ack(0x87, notPermitted)
	}
	b.process(c, p.topic, p.payload)
	reason := byte(0)
	if c.endpoint == MQTTService {
		reason = 0x10 // nobody is subscribed: the platform says so for SmartREST too
	}
	return ack(reason, "")
}

// needsDevice reports whether Core MQTT refuses the filter until a device
// exists for the client ID.
func needsDevice(filter string) bool {
	return filter == "s/ds" || filter == "s/dt" || strings.HasPrefix(filter, "s/dc/")
}

func (b *MQTTBroker) subscribe(c *mqttClient, p mqttPacket) bool {
	codes := make([]byte, len(p.filters))
	operations := false
	for i, f := range p.filters {
		refused := !c.allowed(f)
		if !refused && c.endpoint == MQTTCore && needsDevice(f) {
			_, exists := b.fs.mqttDevice(c.device)
			refused = !exists
		}
		if refused {
			codes[i] = 0x80
			if c.version == protocolV5 {
				codes[i] = 0x87
			}
			continue
		}
		codes[i] = p.qoss[i]
		if c.endpoint == MQTTService {
			codes[i] = min(codes[i], 1)
		}
		c.mu.Lock()
		c.subs[f] = codes[i]
		c.mu.Unlock()
		operations = operations || mqttTopicMatches(f, "s/ds")
	}
	if c.write(subackPacket(c.version, p.id, codes)) != nil {
		return false
	}
	if operations {
		b.sendPending(c)
	}
	return true
}

// checkConnect returns the reason code which refuses the CONNECT, or 0, and
// sets what the login says about the client.
func (b *MQTTBroker) checkConnect(c *mqttClient, p mqttPacket, peer *x509.Certificate, overWebsocket bool) byte {
	notAuthorized, identifier := byte(5), byte(2)
	if c.version == protocolV5 {
		notAuthorized, identifier = 0x87, 0x85
	}
	b.mu.Lock()
	if r := b.refuse[c.endpoint]; r != nil && r.count != 0 {
		if r.count > 0 {
			r.count--
		}
		code := r.code
		b.mu.Unlock()
		return code
	}
	b.mu.Unlock()

	switch {
	case c.version == 3 && len(p.clientID) > 23:
		return 5
	case p.clientID == "":
		return identifier
	}
	passwordOK := p.username != "" && b.fs.mqttPassword(p.username, p.password)
	if peer != nil {
		if overWebsocket || !b.fs.trustedDeviceCertificate(peer) {
			return notAuthorized
		}
		// The MQTT Service ignores a password; Core MQTT refuses a wrong one.
		if c.endpoint == MQTTCore && p.password != "" && !passwordOK {
			return notAuthorized
		}
		if peer.Subject.CommonName != c.device {
			if c.endpoint == MQTTService {
				return identifier
			}
			return notAuthorized
		}
		c.certDevice = true
		return 0
	}
	if !passwordOK {
		return notAuthorized
	}
	_, user, _ := strings.Cut(p.username, "/")
	if c.endpoint == MQTTService && user != "admin" && !strings.HasPrefix(user, "device_") && !b.fs.hasRole(user, mqttServiceRole) {
		return notAuthorized
	}
	return 0
}

// add registers a connection and ends the older one of its client ID, unless
// KeepOlder was asked for.
func (b *MQTTBroker) add(c *mqttClient) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	b.connects++
	var older []*mqttClient
	for _, o := range b.clients {
		if o.endpoint == c.endpoint && o.device == c.device {
			older = append(older, o)
		}
	}
	b.clients = append(b.clients, c)
	if len(older) == 0 {
		return true
	}
	if c.endpoint == MQTTCore && b.keepOlder != 0 {
		if b.keepOlder > 0 {
			b.keepOlder--
		}
		return true
	}
	delay := coreReplaceDelay
	if c.endpoint == MQTTService {
		delay = serviceReplaceDelay
	}
	time.AfterFunc(delay, func() {
		for _, o := range older {
			o.disconnect(0x98, "SESSION_TAKEN_OVER")
		}
	})
	return true
}

func (b *MQTTBroker) remove(c *mqttClient) {
	b.mu.Lock()
	b.clients = slices.DeleteFunc(b.clients, func(o *mqttClient) bool { return o == c })
	last := !b.closed && !slices.ContainsFunc(b.clients, func(o *mqttClient) bool { return o.endpoint == MQTTCore && o.device == c.device })
	b.mu.Unlock()
	if c.endpoint == MQTTCore && last {
		b.setDisconnected(c.device)
	}
}

// KeepOlder keeps the older connection when a second one uses its client ID
// on Core MQTT, for the next n times (-1 for always, 0 for never), as the
// platform often does.
func (b *MQTTBroker) KeepOlder(n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.keepOlder = n
}

// Drop ends the connections of a client ID on an endpoint: mode "close" like a
// replaced client, "reset" like a network failure. It returns how many it
// ended.
func (b *MQTTBroker) Drop(endpoint, clientID, mode string) int {
	b.mu.Lock()
	clients := slices.Clone(b.clients)
	b.mu.Unlock()
	n := 0
	for _, c := range clients {
		if c.endpoint != endpoint || (clientID != "" && c.clientID != clientID) {
			continue
		}
		if mode == "reset" {
			c.reset()
		} else {
			c.close()
		}
		n++
	}
	return n
}

// Refuse answers the next count connects of an endpoint with the reason code
// (-1 for every one, 0 to clear).
func (b *MQTTBroker) Refuse(endpoint string, code byte, count int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refuse[endpoint] = &mqttRefusal{code: code, count: count}
}

// Connects returns how many connections were accepted since the start.
func (b *MQTTBroker) Connects() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.connects
}

// Connections lists the open connections.
func (b *MQTTBroker) Connections() []MQTTConnection {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []MQTTConnection{}
	for _, c := range b.clients {
		c.mu.Lock()
		topics := make([]string, 0, len(c.subs))
		for f := range c.subs {
			topics = append(topics, f)
		}
		c.mu.Unlock()
		slices.Sort(topics)
		out = append(out, MQTTConnection{Endpoint: c.endpoint, ClientID: c.clientID, Protocol: int(c.version), Username: c.username, Topics: topics})
	}
	return out
}

// mqttPassword checks the login "<tenant>/<user>" with the password of a user
// or of the credentials of a bulk registered device. Unlike the REST API of
// the fake, an unknown user is refused.
func (fs *FakeServer) mqttPassword(login, password string) bool {
	tenant, user, found := strings.Cut(login, "/")
	if !found || tenant != fs.tenantID() || password == "" {
		return false
	}
	fs.passwordsMu.RLock()
	defer fs.passwordsMu.RUnlock()
	if expected, ok := fs.passwords[user]; ok && expected == password {
		return true
	}
	if id, ok := strings.CutPrefix(user, "device_"); ok {
		for key, credentials := range fs.deviceCredentials {
			if strings.HasSuffix(key, ":"+id) && slices.Contains(credentials, password) {
				return true
			}
		}
	}
	return false
}

// hasRole reports whether the user has the role, itself or through a group.
func (fs *FakeServer) hasRole(user, role string) bool {
	fs.memberships.mu.Lock()
	defer fs.memberships.mu.Unlock()
	if slices.Contains(fs.memberships.userRoles[user], role) {
		return true
	}
	for group, members := range fs.GroupMembers {
		if slices.Contains(members, user) && slices.Contains(fs.memberships.groupRoles[group], role) {
			return true
		}
	}
	return false
}

// trustedDeviceCertificate reports whether the certificate authority of the
// fake tenant signed the certificate.
func (fs *FakeServer) trustedDeviceCertificate(cert *x509.Certificate) bool {
	if err := fs.ca.init(); err != nil {
		return false
	}
	roots := x509.NewCertPool()
	roots.AddCert(fs.ca.cert)
	_, err := cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	return err == nil
}
