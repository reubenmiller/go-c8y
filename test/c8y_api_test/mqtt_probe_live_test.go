package api_test

// PROBE ONLY, never merge: step 0 of the MQTT and SmartREST proposal. It
// records what the platform does. It fails on a setup error only.

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	paho5 "github.com/eclipse/paho.golang/paho"
	mqtt3 "github.com/eclipse/paho.mqtt.golang"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/currenttenant"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
)

type probe struct {
	t      *testing.T
	client *api.Client
	run    string
	start  time.Time

	mu      sync.Mutex
	secrets map[string]string

	host, tenant, user, password string
}

func (p *probe) secret(value, label string) {
	if len(value) < 3 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.secrets[value] = label
}

func (p *probe) redact(s string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	keys := make([]string, 0, len(p.secrets))
	for k := range p.secrets {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		s = strings.ReplaceAll(s, k, "<"+p.secrets[k]+">")
	}
	return s
}

func (p *probe) fact(format string, args ...any) {
	msg := p.redact(fmt.Sprintf(format, args...))
	fmt.Printf("FACT [%6.1fs] %s\n", time.Since(p.start).Seconds(), msg)
}

func (p *probe) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

func (p *probe) random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (p *probe) section(name string, fn func()) {
	p.fact("=== %s", name)
	if time.Since(p.start) > 20*time.Minute {
		p.fact("SKIPPED: out of time")
		return
	}
	defer func() {
		if r := recover(); r != nil {
			p.fact("PANIC in section %s: %v", name, r)
		}
	}()
	fn()
}

// ----- MQTT connection, 3.1/3.1.1 and 5 -----

type msg struct {
	topic, payload string
	at             time.Time
	qos            byte
	retained       bool
}

type conn struct {
	p      *probe
	v5     bool
	c3     mqtt3.Client
	c5     *paho5.Client
	msgs   chan msg
	lost   chan string
	raw    net.Conn
	closed sync.Once
}

type dialOpt struct {
	scheme   string // tls, tcp, wss
	port     int
	version  byte // 3, 4, 5
	clientID string
	user     string
	password string
	cert     *tls.Certificate
	headers  http.Header
	keepSess bool
}

func (p *probe) connect(o dialOpt) (*conn, string) {
	c := &conn{p: p, msgs: make(chan msg, 200), lost: make(chan string, 10)}
	tlsConf := &tls.Config{ServerName: p.host, MinVersion: tls.VersionTLS12}
	if o.cert != nil {
		tlsConf.Certificates = []tls.Certificate{*o.cert}
	}
	addr := net.JoinHostPort(p.host, fmt.Sprint(o.port))
	started := time.Now()
	if o.version == 5 {
		c.v5 = true
		d := &net.Dialer{Timeout: 10 * time.Second}
		var nc net.Conn
		var err error
		if o.scheme == "tls" {
			nc, err = tls.DialWithDialer(d, "tcp", addr, tlsConf)
		} else {
			nc, err = d.Dial("tcp", addr)
		}
		if err != nil {
			return nil, fmt.Sprintf("dial error: %v", err)
		}
		c.raw = nc
		c.c5 = paho5.NewClient(paho5.ClientConfig{
			Conn: nc,
			OnPublishReceived: []func(paho5.PublishReceived) (bool, error){func(pr paho5.PublishReceived) (bool, error) {
				c.msgs <- msg{pr.Packet.Topic, string(pr.Packet.Payload), time.Now(), pr.Packet.QoS, pr.Packet.Retain}
				return true, nil
			}},
			OnServerDisconnect: func(d *paho5.Disconnect) {
				reason := ""
				if d.Properties != nil {
					reason = d.Properties.ReasonString
				}
				c.lost <- fmt.Sprintf("server DISCONNECT reasonCode=0x%02x reason=%q", d.ReasonCode, reason)
			},
			OnClientError: func(err error) { c.lost <- fmt.Sprintf("client error: %v", err) },
		})
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ack, err := c.c5.Connect(ctx, &paho5.Connect{
			ClientID: o.clientID, CleanStart: !o.keepSess, KeepAlive: 30,
			Username: o.user, UsernameFlag: o.user != "",
			Password: []byte(o.password), PasswordFlag: o.password != "",
		})
		res := ""
		if ack != nil {
			res = fmt.Sprintf("CONNACK reasonCode=0x%02x", ack.ReasonCode)
			if ack.Properties != nil {
				if ack.Properties.ReasonString != "" {
					res += fmt.Sprintf(" reason=%q", ack.Properties.ReasonString)
				}
				if m := ack.Properties.MaximumQoS; m != nil {
					res += fmt.Sprintf(" maxQoS=%d", *m)
				}
				res += fmt.Sprintf(" retainAvailable=%v", ack.Properties.RetainAvailable)
				if m := ack.Properties.MaximumPacketSize; m != nil {
					res += fmt.Sprintf(" maxPacketSize=%d", *m)
				}
				if m := ack.Properties.ServerKeepAlive; m != nil {
					res += fmt.Sprintf(" serverKeepAlive=%d", *m)
				}
				if m := ack.Properties.SessionExpiryInterval; m != nil {
					res += fmt.Sprintf(" sessionExpiry=%d", *m)
				}
			}
		}
		if err != nil {
			_ = nc.Close()
			return nil, fmt.Sprintf("%s error=%v (%s)", res, err, time.Since(started).Round(time.Millisecond))
		}
		return c, fmt.Sprintf("connected %s (%s)", res, time.Since(started).Round(time.Millisecond))
	}

	scheme := map[string]string{"tls": "ssl", "tcp": "tcp", "wss": "wss"}[o.scheme]
	broker := scheme + "://" + addr
	if o.scheme == "wss" {
		broker += "/mqtt"
	}
	opts := mqtt3.NewClientOptions().
		AddBroker(broker).
		SetClientID(o.clientID).
		SetProtocolVersion(uint(o.version)).
		SetUsername(o.user).
		SetPassword(o.password).
		SetCleanSession(!o.keepSess).
		SetAutoReconnect(false).
		SetConnectRetry(false).
		SetConnectTimeout(15 * time.Second).
		SetKeepAlive(30 * time.Second).
		SetTLSConfig(tlsConf).
		SetOrderMatters(false).
		SetDefaultPublishHandler(func(_ mqtt3.Client, m mqtt3.Message) {
			c.msgs <- msg{m.Topic(), string(m.Payload()), time.Now(), m.Qos(), m.Retained()}
		}).
		SetConnectionLostHandler(func(_ mqtt3.Client, err error) {
			c.lost <- fmt.Sprintf("connection lost: %v", err)
		})
	if o.headers != nil {
		opts.SetHTTPHeaders(o.headers)
	}
	c.c3 = mqtt3.NewClient(opts)
	tok := c.c3.Connect()
	if !tok.WaitTimeout(20 * time.Second) {
		return nil, "connect timeout after 20s"
	}
	code := byte(255)
	if ct, ok := tok.(*mqtt3.ConnectToken); ok {
		code = ct.ReturnCode()
	}
	if tok.Error() != nil {
		return nil, fmt.Sprintf("CONNACK returnCode=%d error=%q (%s)", code, tok.Error().Error(), time.Since(started).Round(time.Millisecond))
	}
	return c, fmt.Sprintf("connected returnCode=%d (%s)", code, time.Since(started).Round(time.Millisecond))
}

// try connects, records the answer and disconnects.
func (p *probe) try(label string, o dialOpt) bool {
	c, res := p.connect(o)
	p.fact("%s: %s", label, res)
	if c != nil {
		c.close()
		return true
	}
	return false
}

func (c *conn) close() {
	if c == nil {
		return
	}
	c.closed.Do(func() {
		if c.v5 {
			_ = c.c5.Disconnect(&paho5.Disconnect{ReasonCode: 0})
		} else {
			c.c3.Disconnect(250)
		}
	})
}

func (c *conn) sub(topic string, qos byte) string {
	if c == nil {
		return "no connection"
	}
	if c.v5 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ack, err := c.c5.Subscribe(ctx, &paho5.Subscribe{Subscriptions: []paho5.SubscribeOptions{{Topic: topic, QoS: qos}}})
		res := ""
		if ack != nil {
			res = fmt.Sprintf("SUBACK %x", ack.Reasons)
		}
		if err != nil {
			res += fmt.Sprintf(" error=%v", err)
		}
		return res
	}
	tok := c.c3.Subscribe(topic, qos, nil)
	if !tok.WaitTimeout(10 * time.Second) {
		return "no SUBACK in 10s"
	}
	res := ""
	if st, ok := tok.(*mqtt3.SubscribeToken); ok {
		res = fmt.Sprintf("SUBACK %x", st.Result()[topic])
	}
	if tok.Error() != nil {
		res += fmt.Sprintf(" error=%v", tok.Error())
	}
	return res
}

func (c *conn) pub(topic, payload string, qos byte, retain bool) string {
	if c == nil {
		return "no connection"
	}
	started := time.Now()
	if c.v5 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ack, err := c.c5.Publish(ctx, &paho5.Publish{Topic: topic, Payload: []byte(payload), QoS: qos, Retain: retain})
		res := "ok"
		if ack != nil {
			res = fmt.Sprintf("PUBACK reasonCode=0x%02x", ack.ReasonCode)
			if ack.Properties != nil && ack.Properties.ReasonString != "" {
				res += fmt.Sprintf(" reason=%q", ack.Properties.ReasonString)
			}
		}
		if err != nil {
			res += fmt.Sprintf(" error=%v", err)
		}
		return fmt.Sprintf("%s (%s)", res, time.Since(started).Round(time.Millisecond))
	}
	tok := c.c3.Publish(topic, qos, retain, payload)
	if !tok.WaitTimeout(10 * time.Second) {
		return "no acknowledgement in 10s"
	}
	if tok.Error() != nil {
		return fmt.Sprintf("error=%v", tok.Error())
	}
	return fmt.Sprintf("ok (%s)", time.Since(started).Round(time.Millisecond))
}

func (c *conn) drain() {
	for c != nil {
		select {
		case <-c.msgs:
		default:
			return
		}
	}
}

// collect records the messages of the next duration, with the delay since from.
func (c *conn) collect(label string, from time.Time, wait time.Duration) []msg {
	var out []msg
	if c == nil {
		return out
	}
	deadline := time.After(wait)
	for {
		select {
		case m := <-c.msgs:
			out = append(out, m)
			text := m.payload
			if len(text) > 1500 {
				text = text[:1500] + "..."
			}
			c.p.fact("%s: received on %s after %s qos=%d retained=%v: %q", label, m.topic, m.at.Sub(from).Round(time.Millisecond), m.qos, m.retained, text)
		case l := <-c.lost:
			c.p.fact("%s: connection: %s after %s", label, l, time.Since(from).Round(time.Millisecond))
			c.lost <- l
			return out
		case <-deadline:
			if len(out) == 0 {
				c.p.fact("%s: nothing received in %s", label, wait)
			}
			return out
		}
	}
}

func (c *conn) state(label string, from time.Time, wait time.Duration) bool {
	if c == nil {
		return false
	}
	select {
	case l := <-c.lost:
		c.p.fact("%s: LOST after %s: %s", label, time.Since(from).Round(time.Millisecond), l)
		c.lost <- l
		return false
	case <-time.After(wait):
		c.p.fact("%s: still connected after %s", label, wait)
		return true
	}
}

// send publishes and records what comes back.
func (c *conn) send(label, topic, payload string, wait time.Duration) []msg {
	if c == nil {
		return nil
	}
	c.drain()
	from := time.Now()
	text := payload
	if len(text) > 120 {
		text = fmt.Sprintf("%s... (%d bytes)", text[:40], len(payload))
	}
	c.p.fact("%s: publish %s %q qos=1: %s", label, topic, text, c.pub(topic, payload, 1, false))
	return c.collect(label, from, wait)
}

// ----- cleanup -----

func (p *probe) deviceID(externalID string) string {
	ctx, cancel := p.ctx()
	defer cancel()
	res := p.client.Identity.Get(ctx, "c8y_Serial", externalID, identity.GetOptions{})
	if res.Err != nil {
		return ""
	}
	return res.Data.Get("managedObject.id").String()
}

// newClientID returns a run unique client ID and registers the removal of
// whatever the platform creates for it.
func (p *probe) newClientID(suffix string) string {
	id := "prb" + p.run + suffix
	p.t.Cleanup(func() { p.removeDevice(id) })
	return id
}

func (p *probe) removeDevice(externalID string) {
	ctx, cancel := p.ctx()
	defer cancel()
	if id := p.deviceID(externalID); id != "" {
		res := p.client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
		p.fact("cleanup: delete device %s of %s: err=%v", id, externalID, res.Err)
	}
}

func (p *probe) removeUser(name string) {
	ctx, cancel := p.ctx()
	defer cancel()
	res := p.client.Users.Delete(ctx, name, users.DeleteOptions{}).IgnoreNotFound()
	p.fact("cleanup: delete user %s: err=%v", name, res.Err)
}

func (p *probe) sweep() {
	ctx, cancel := p.ctx()
	defer cancel()
	left := 0
	mos := p.client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: fmt.Sprintf("name eq '*%s*'", p.run)})
	if mos.Err != nil {
		p.fact("cleanup sweep: inventory list failed: %v", mos.Err)
	} else {
		for doc := range mos.Data.Iter() {
			id := doc.Get("id").String()
			res := p.client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
			p.fact("cleanup sweep: delete leftover managed object %s %q: err=%v", id, doc.Get("name").String(), res.Err)
			left++
		}
	}
	for _, devicesOnly := range []bool{false, true} {
		us := p.client.Users.List(ctx, users.ListOptions{OnlyDevices: devicesOnly, Username: "prb" + p.run})
		if devicesOnly {
			us = p.client.Users.List(ctx, users.ListOptions{OnlyDevices: true, Username: "device_prb" + p.run})
		}
		if us.Err != nil {
			p.fact("cleanup sweep: user list failed: %v", us.Err)
			continue
		}
		for doc := range us.Data.Iter() {
			name := doc.Get("userName").String()
			if strings.Contains(name, p.run) {
				p.removeUser(name)
				left++
			}
		}
	}
	p.fact("cleanup sweep: %d leftovers found after the cleanups of run %s", left, p.run)
}

// ----- device helpers -----

type cred struct{ user, password string }

func (p *probe) fragments(label, clientID string) {
	id := p.deviceID(clientID)
	if id == "" {
		p.fact("%s: no device", label)
		return
	}
	ctx, cancel := p.ctx()
	defer cancel()
	mo := p.client.ManagedObjects.Get(ctx, id, managedobjects.GetOptions{})
	if mo.Err != nil {
		p.fact("%s: get failed: %v", label, mo.Err)
		return
	}
	p.fact("%s: c8y_Connection=%s c8y_Availability=%s c8y_RequiredAvailability=%s c8y_IsDevice=%v com_cumulocity_model_Agent=%v", label,
		mo.Data.Get("c8y_Connection").Raw, mo.Data.Get("c8y_Availability").Raw, mo.Data.Get("c8y_RequiredAvailability").Raw,
		mo.Data.Get("c8y_IsDevice").Exists(), mo.Data.Get("com_cumulocity_model_Agent").Exists())
}

func (p *probe) createOperation(deviceID string, body map[string]any) string {
	ctx, cancel := p.ctx()
	defer cancel()
	body["deviceId"] = deviceID
	body["description"] = "mqtt probe " + p.run
	res := p.client.Operations.Create(ctx, operations.CreateOptions{Body: body})
	if res.Err != nil {
		p.fact("create operation failed: %v", res.Err)
		return ""
	}
	return res.Data.Get("id").String()
}

func (p *probe) operation(label, id string) {
	if id == "" {
		return
	}
	ctx, cancel := p.ctx()
	defer cancel()
	res := p.client.Operations.Get(ctx, id, operations.GetOptions{})
	if res.Err != nil {
		p.fact("%s: get operation failed: %v", label, res.Err)
		return
	}
	p.fact("%s: operation %s status=%s failureReason=%q c8y_Command=%s", label, id, res.Data.Get("status").String(),
		res.Data.Get("failureReason").String(), res.Data.Get("c8y_Command").Raw)
}

func TestLive_MQTTProbe(t *testing.T) {
	testcore.SkipOffline(t, "requires the platform")
	p := &probe{t: t, client: testcore.CreateTestClientBasicAuth(t), start: time.Now(), secrets: map[string]string{}}
	p.run = p.random(4)

	// secrets first, nothing is printed before they are known
	for _, env := range []string{"C8Y_PASSWORD", "C8Y_USER", "C8Y_TENANT"} {
		p.secret(os.Getenv(env), env)
	}
	rawHost := os.Getenv("C8Y_HOST")
	if !strings.Contains(rawHost, "://") {
		rawHost = "https://" + rawHost
	}
	u, err := url.Parse(rawHost)
	if err != nil || u.Hostname() == "" {
		t.Fatal("cannot parse the host")
	}
	p.host = u.Hostname()
	p.secret(p.host, "host")

	ctx, cancel := p.ctx()
	defer cancel()
	tenant := p.client.Tenants.Current.Get(ctx, currenttenant.GetOptions{})
	if tenant.Err != nil {
		t.Fatal(p.redact(tenant.Err.Error()))
	}
	p.tenant = tenant.Data.Name()
	p.secret(p.tenant, "tenant")
	domain := tenant.Data.DomainName()
	p.secret(domain, "domainName")
	for _, h := range []string{domain, p.host} {
		if first, rest, ok := strings.Cut(h, "."); ok {
			p.secret(first, "tenantDomainLabel")
			p.secret(rest, "instanceDomain")
		}
	}
	auth := p.client.Auth()
	p.user = auth.Username
	if i := strings.Index(p.user, "/"); i >= 0 {
		p.user = p.user[i+1:]
	}
	p.password = auth.Password
	p.secret(p.user, "user")
	p.secret(p.password, "password")
	if p.user == "" || p.password == "" || p.tenant == "" {
		t.Fatal("no basic credentials")
	}
	ci := cred{p.tenant + "/" + p.user, p.password}
	p.fact("run id %s", p.run)
	p.fact("currentTenant.domainName == session host: %v", strings.EqualFold(domain, p.host))
	t.Cleanup(p.sweep) // registered first: runs after the other cleanups

	_ = ci
	// Third run: only what runs 9a509546 and 5f1ca73f left open.
	enroll := func(suffix string) (string, *tls.Certificate) {
		ext := p.newClientID(suffix)
		t.Cleanup(func() { p.removeUser("device_" + ext) })
		t.Cleanup(func() {
			ctx, cancel := p.ctx()
			defer cancel()
			res := p.client.Devices.Registration.Delete(ctx, ext, registration.DeleteOptions{}).IgnoreNotFound()
			p.fact("cleanup: device request %s: err=%v", ext, res.Err)
		})
		keyPEM, err := certutil.MakeEllipticPrivateKeyPEM()
		if err != nil {
			p.fact("key: %v", err)
			return ext, nil
		}
		key, err := certutil.ParsePrivateKeyPEM(keyPEM)
		if err != nil {
			p.fact("key: %v", err)
			return ext, nil
		}
		csr, err := certutil.CreateCertificateSigningRequest(pkix.Name{CommonName: ext}, key)
		if err != nil {
			p.fact("csr: %v", err)
			return ext, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res := p.client.Devices.Enroll(ctx, ext, devices.EnrollOptions{CSR: csr, Register: true, Timeout: 45 * time.Second, Interval: 3 * time.Second})
		if res.Err != nil {
			p.fact("enroll: %v", res.Err)
			return ext, nil
		}
		cert, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: res.Data.Certificate.Raw}), keyPEM)
		if err != nil {
			p.fact("key pair: %v", err)
			return ext, nil
		}
		return ext, &cert
	}
	open := func(label, id string, port int, version byte, cert *tls.Certificate) *conn {
		c, res := p.connect(dialOpt{scheme: "tls", port: port, version: version, clientID: id, cert: cert})
		p.fact("%s: connect: %s", label, res)
		if c != nil {
			t.Cleanup(c.close)
		}
		return c
	}
	events := func(label, moID string) {
		ctx, cancel := p.ctx()
		defer cancel()
		o := eventsListFor(moID)
		o.PageSize = 100
		ev := p.client.Events.List(ctx, o)
		p.fact("%s: events list: err=%v", label, ev.Err)
		if ev.Err == nil {
			for doc := range ev.Data.Iter() {
				p.fact("%s: stored event type=%s text=%q", label, doc.Get("type").String(), doc.Get("text").String())
			}
		}
	}

	ext, cert := enroll("a")
	ext2, cert2 := enroll("b")
	if cert == nil || cert2 == nil {
		t.Fatal("enrollment failed")
	}

	p.section("quoting", func() {
		c := open("quoting", ext, 8883, 4, cert)
		if c == nil {
			return
		}
		defer c.close()
		p.fact("subscribe s/e %s, s/ds %s", c.sub("s/e", 1), c.sub("s/ds", 1))
		c.send("create", "s/us", "100,ci_probe_"+ext+",c8y_MQTTProbe", 3*time.Second)
		moID := p.deviceID(ext)
		p.fact("device exists: %v; subscribe s/ds %s", moID != "", c.sub("s/ds", 1))
		for _, x := range []struct{ typ, value string }{
			{"q_doubled", `"a ""b"" c"`},
			{"q_backslash_quote", `"a \"b\" c"`},
			{"q_backslash_in_quotes", `"c:\tmp\new \\ end"`},
			{"q_backslash_bare", `c:\tmp\new \\ end`},
			{"q_quote_bare", `a "b" c`},
			{"q_only_quote", `""""`},
			{"q_quote_then_more", `"a","2026-01-01T00:00:00Z"`},
		} {
			c.send("400 "+x.typ, "s/us", "400,"+x.typ+","+x.value, 1500*time.Millisecond)
		}
		time.Sleep(3 * time.Second)
		events("quoting", moID)
		c.send("114", "s/us", "114,c8y_Command", time.Second)
		var first string
		for i, text := range []string{`"`, `"quoted"`, `ends with quote "x" \`, "a,b", `trailing\`, "#hash", "'single'", "uni ü"} {
			c.drain()
			from := time.Now()
			op := p.createOperation(moID, map[string]any{"c8y_Command": map[string]any{"text": text}})
			p.fact("outbound %d command text %q", i, text)
			c.collect(fmt.Sprintf("outbound %d", i), from, 3*time.Second)
			if first == "" {
				first = op
			}
		}
		c.send("504", "s/us", "504,"+first, 1500*time.Millisecond)
		c.send("506 doubled and backslash", "s/us", "506,"+first+`,"a ""b"" \\ \n end"`, 2*time.Second)
		p.operation("after 506", first)
		c.send("117", "s/us", "117,1", time.Second)
	})

	p.section("mqtt service topics with a device certificate", func() {
		c2 := open("second device on core", ext2, 8883, 4, cert2)
		if c2 == nil {
			return
		}
		c2.send("create second", "s/us", "100,ci_probe_"+ext2+",c8y_MQTTProbe", 3*time.Second)
		c2.close()
		for _, v := range []byte{5, 4} {
			l := fmt.Sprintf("certificate on service level %d", v)
			for _, topic := range []string{"probe/a", "probe/+", "probe/#", "#", "s/#", "s/ds", "s/us", "t/us", "c8y/probe"} {
				c := open(l+" subscribe "+topic, ext, 9883, v, cert)
				if c == nil {
					continue
				}
				p.fact("%s: subscribe %s: %s", l, topic, c.sub(topic, 1))
				c.state(l+" after subscribe "+topic, time.Now(), time.Second)
				c.close()
			}
			c := open(l, ext, 9883, v, cert)
			if c == nil {
				continue
			}
			p.fact("%s: subscribe probe/a %s", l, c.sub("probe/a", 1))
			from := time.Now()
			c.send(l+" own free topic", "probe/a", `{"t":25}`, 4*time.Second)
			c.state(l+" after own free topic", from, time.Second)
			c.close()
			c = open(l+" again", ext, 9883, v, cert)
			other := open(l+" other device", ext2, 9883, v, cert2)
			if c != nil && other != nil {
				p.fact("%s: other subscribe probe/iso %s", l, other.sub("probe/iso", 1))
				other.drain()
				from := time.Now()
				p.fact("%s: first publishes probe/iso: %s", l, c.pub("probe/iso", "from the first device", 1, false))
				other.collect(l+" other device, isolation", from, 4*time.Second)
			}
			other.close()
			c.close()
			c = open(l+" big", ext, 9883, v, cert)
			if c != nil {
				from = time.Now()
				p.fact("%s publish 20000 bytes: %s", l, c.pub("probe/big", strings.Repeat("a", 20000), 1, false))
				c.state(l+" after 20000 bytes", from, 2*time.Second)
				c.close()
			}
		}
	})

	p.section("connection status on the mqtt service", func() {
		time.Sleep(80 * time.Second)
		p.fragments("certificate device, disconnected 80s", ext)
		c := open("status on service", ext, 9883, 4, cert)
		if c == nil {
			return
		}
		p.fact("subscribe s/ds %s", c.sub("s/ds", 1))
		c.send("211 on service", "s/us", "211,77", time.Second)
		time.Sleep(12 * time.Second)
		p.fragments("connected on the service after sending data", ext)
		c.close()
		ctx, cancel := p.ctx()
		defer cancel()
		ms := p.client.Measurements.List(ctx, measurements.ListOptions{Source: p.deviceID(ext), DateFrom: time.Now().Add(-time.Hour), DateTo: time.Now().Add(time.Hour)})
		if ms.Err != nil {
			p.fact("measurements: %v", ms.Err)
			return
		}
		for doc := range ms.Data.Iter() {
			p.fact("measurement stored: %v", doc.Get("c8y_TemperatureMeasurement.T.value").String())
		}
	})

	p.fact("probe finished")
}
