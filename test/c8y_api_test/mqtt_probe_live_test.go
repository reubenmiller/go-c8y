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

	// Second run: only what the first run (9a509546) left open.
	newDeviceUser := func(suffix string) (string, cred) {
		ext := p.newClientID(suffix)
		pw := "Pr0be!" + p.random(12) + "Zz"
		p.secret(pw, "devicePassword")
		t.Cleanup(func() { p.removeUser("device_" + ext) })
		ctx, cancel := p.ctx()
		defer cancel()
		reg := p.client.Devices.Registration.Register(ctx, "c8y_Serial", ext, "ci_probe_"+ext, registration.RegisterOptions{
			AuthType: types.BulkRegistrationAuthTypeBasic, Credentials: pw, IsAgent: true,
		})
		p.fact("register device user for %s: err=%v", ext, reg.Err)
		if reg.Err != nil {
			return ext, cred{}
		}
		return ext, cred{p.tenant + "/device_" + ext, pw}
	}
	core := dialOpt{scheme: "tls", port: 8883, version: 4}
	wss := dialOpt{scheme: "wss", port: 443, version: 4}
	core31 := dialOpt{scheme: "tls", port: 8883, version: 3}
	svc4 := dialOpt{scheme: "tls", port: 9883, version: 4}
	svc5 := dialOpt{scheme: "tls", port: 9883, version: 5}
	with := func(o dialOpt, id string, c cred) dialOpt {
		o.clientID, o.user, o.password = id, c.user, c.password
		return o
	}
	open := func(label string, o dialOpt, topics ...string) *conn {
		c, res := p.connect(o)
		p.fact("%s: connect: %s", label, res)
		if c == nil {
			return nil
		}
		t.Cleanup(c.close)
		for _, topic := range topics {
			p.fact("%s: subscribe %s: %s", label, topic, c.sub(topic, 1))
		}
		return c
	}
	create := func(c *conn, id string) {
		c.send("create "+id, "s/us", "100,ci_probe_"+id+",c8y_MQTTProbe", 3*time.Second)
		for i := 0; i < 20 && p.deviceID(id) == ""; i++ {
			time.Sleep(500 * time.Millisecond)
		}
		p.fact("%s: managed object exists: %v", id, p.deviceID(id) != "")
	}

	p.section("subscribe before and after the device exists", func() {
		id := p.newClientID("sub")
		c := open("new client ID", with(core, id, ci), "s/e", "s/ds", "s/dt")
		if c == nil {
			return
		}
		defer c.close()
		create(c, id)
		p.fact("same connection after 100: subscribe s/ds %s, s/dt %s", c.sub("s/ds", 1), c.sub("s/dt", 1))
	})

	p.section("quoting and requests over core mqtt", func() {
		id := p.newClientID("q")
		c := open("q", with(core, id, ci), "s/e")
		if c == nil {
			return
		}
		defer c.close()
		create(c, id)
		p.fact("q: subscribe s/ds %s, s/dt %s", c.sub("s/ds", 1), c.sub("s/dt", 1))
		moID := p.deviceID(id)
		for _, row := range []string{"123", "600", "602", "601", "105", "500"} {
			c.send("request "+row+" with s/ds and s/dt subscribed", "s/us", row, 5*time.Second)
		}
		for _, x := range []struct{ typ, value string }{
			{"q_doubled", `"a ""b"" c"`},
			{"q_backslash_quote", `"a \"b\" c"`},
			{"q_backslash_in_quotes", `"c:\tmp\new \\ end"`},
			{"q_backslash_bare", `c:\tmp\new`},
			{"q_quote_bare", `a "b" c`},
			{"q_comma", `"a,b"`},
			{"q_newline", "\"line1\nline2\""},
			{"q_spaces", `"  padded  "`},
			{"q_spaces_bare", `  padded  `},
			{"q_trailing_backslash", `"end\"`},
		} {
			c.send("400 "+x.typ, "s/us", "400,"+x.typ+","+x.value, 1500*time.Millisecond)
		}
		time.Sleep(3 * time.Second)
		ctx, cancel := p.ctx()
		defer cancel()
		ev := p.client.Events.List(ctx, eventsListFor(moID))
		p.fact("events list: err=%v", ev.Err)
		if ev.Err == nil {
			for doc := range ev.Data.Iter() {
				p.fact("stored event type=%s text=%q", doc.Get("type").String(), doc.Get("text").String())
			}
		}
		p.fact("114: %d messages", len(c.send("114", "s/us", "114,c8y_Command,c8y_Restart,c8y_Configuration", 2*time.Second)))
		var ops []string
		for i, text := range []string{`say "hi", ok`, `c:\tmp\new \\ end\`, `a \"b\" c`, "line1\nline2\r\n\tline3", "  padded  ", "plain"} {
			c.drain()
			from := time.Now()
			op := p.createOperation(moID, map[string]any{"c8y_Command": map[string]any{"text": text}})
			p.fact("outbound %d: operation %s command text %q", i, op, text)
			c.collect(fmt.Sprintf("outbound %d", i), from, 4*time.Second)
			ops = append(ops, op)
		}
		c.send("500 with several pending operations", "s/us", "500", 6*time.Second)
		for i, result := range []string{`"a ""b"" c"`, `"c:\tmp\new"`} {
			if i >= len(ops) || ops[i] == "" {
				continue
			}
			c.send("504", "s/us", "504,"+ops[i], 1500*time.Millisecond)
			c.send("506", "s/us", "506,"+ops[i]+","+result, 2*time.Second)
			p.operation("506 with result "+result, ops[i])
		}
		c.drain()
		from := time.Now()
		op := p.createOperation(moID, map[string]any{"c8y_Configuration": map[string]any{"config": "key=\"v\"\npath=c:\\x,y"}})
		p.fact("configuration operation %s text %q", op, "key=\"v\"\npath=c:\\x,y")
		c.collect("configuration operation", from, 4*time.Second)
	})

	devID, devCred := newDeviceUser("du")
	otherID, otherCred := newDeviceUser("du2")

	p.section("user without any role, wrong password", func() {
		ctx, cancel := p.ctx()
		defer cancel()
		name := "prb" + p.run + "norole"
		pw := "Pr0be!" + p.random(12) + "Zz"
		p.secret(pw, "probePassword")
		t.Cleanup(func() { p.removeUser(name) })
		res := p.client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{"userName": name, "password": pw, "enabled": true, "email": name + "@example.com"}})
		p.fact("create a user without roles: err=%v", res.Err)
		if res.Err != nil {
			return
		}
		u := p.tenant + "/" + name
		id := p.newClientID("norole")
		for _, o := range []dialOpt{core, svc4, svc5} {
			l := fmt.Sprintf("port %d level %d", o.port, o.version)
			p.try(l+" wrong password of an existing user", with(o, id, cred{u, "wrong-" + p.random(4)}))
			if c := open(l+" user without any role", with(o, id, cred{u, pw}), "s/e"); c != nil {
				c.send(l+" no role publish", "s/us", "100,ci_probe_"+id+",c8y_MQTTProbe", 3*time.Second)
				p.fact("%s: device created: %v", l, p.deviceID(id) != "")
				c.close()
			}
		}
	})

	// duplicate connects two clients with the same ID and records which stays and which receives
	duplicate := func(label, id string, first, next dialOpt, operation bool) {
		a := open(label+": first", first)
		if a == nil {
			return
		}
		defer a.close()
		if operation {
			p.fact("%s: first subscribe s/ds %s", label, a.sub("s/ds", 1))
		}
		time.Sleep(time.Second)
		from := time.Now()
		b := open(label+": second", next)
		if b == nil {
			a.state(label+": first", from, 2*time.Second)
			return
		}
		defer b.close()
		if operation {
			p.fact("%s: second subscribe s/ds %s", label, b.sub("s/ds", 1))
		}
		aAlive := a.state(label+": first", from, 20*time.Second)
		bAlive := b.state(label+": second", from, time.Second)
		if aAlive && bAlive && operation {
			a.drain()
			b.drain()
			at := time.Now()
			op := p.createOperation(p.deviceID(id), map[string]any{"c8y_Command": map[string]any{"text": "who gets it"}})
			p.fact("%s: created operation %s with both connected", label, op)
			a.collect(label+": first", at, 5*time.Second)
			b.collect(label+": second", at, 2*time.Second)
			p.fact("%s: first publishes: %s", label, a.pub("s/us", "211,1", 1, false))
			p.fact("%s: second publishes: %s", label, b.pub("s/us", "211,2", 1, false))
			b.state(label+": second after publishing", at, 2*time.Second)
			a.state(label+": first after publishing", at, time.Second)
		}
	}

	p.section("duplicate client ID on core mqtt, repeated", func() {
		if devCred.user == "" {
			return
		}
		for i := 1; i <= 2; i++ {
			for _, x := range []struct {
				label       string
				first, next dialOpt
			}{{"tls then tls", core, core}, {"tls then websocket", core, wss}, {"websocket then websocket", wss, wss}, {"3.1 then 3.1.1", core31, core}} {
				duplicate(fmt.Sprintf("core %s #%d", x.label, i), devID, with(x.first, devID, devCred), with(x.next, devID, devCred), true)
				time.Sleep(3 * time.Second)
			}
		}
	})

	p.section("duplicate client ID on the mqtt service and across endpoints", func() {
		if devCred.user == "" {
			return
		}
		duplicate("service 3.1.1 then 3.1.1", devID, with(svc4, devID, devCred), with(svc4, devID, devCred), false)
		duplicate("service 5 then 5", devID, with(svc5, devID, devCred), with(svc5, devID, devCred), false)
		duplicate("service 5 then 3.1.1", devID, with(svc5, devID, devCred), with(svc4, devID, devCred), false)
		duplicate("core then service", devID, with(core, devID, devCred), with(svc4, devID, devCred), false)
		duplicate("service then core", devID, with(svc4, devID, devCred), with(core, devID, devCred), false)
	})

	p.section("mqtt service as a device user", func() {
		if devCred.user == "" || otherCred.user == "" {
			return
		}
		for _, o := range []dialOpt{svc4, svc5} {
			l := fmt.Sprintf("service level %d", o.version)
			c := open(l, with(o, devID, devCred), "probe/a", "probe/+", "#")
			if c == nil {
				continue
			}
			c.send(l+" own free topic", "probe/a", `{"t":25}`, 4*time.Second)
			other := open(l+" other device", with(o, otherID, otherCred), "probe/a")
			if other != nil {
				other.drain()
				c.drain()
				from := time.Now()
				p.fact("%s: first device publishes probe/a: %s", l, c.pub("probe/a", "from the first device", 1, false))
				other.collect(l+" other device, isolation", from, 4*time.Second)
				other.close()
			}
			c.close()
			for _, x := range []struct {
				name   string
				qos    byte
				retain bool
				size   int
			}{{"qos 2 publish", 2, false, 3}, {"retained publish", 1, true, 3}, {"publish of 20000 bytes", 1, false, 20000}, {"publish of 200000 bytes", 1, false, 200000}} {
				c := open(l+" "+x.name, with(o, devID, devCred))
				if c == nil {
					continue
				}
				from := time.Now()
				p.fact("%s %s: %s", l, x.name, c.pub("probe/b", strings.Repeat("a", x.size), x.qos, x.retain))
				c.state(l+" after "+x.name, from, 3*time.Second)
				c.close()
			}
			p.try(l+" keep session", func() dialOpt { d := with(o, devID, devCred); d.keepSess = true; return d }())
		}
	})

	smartrest := func(l, id string, o dialOpt) {
		c := open(l, o, "s/e", "s/ds", "s/dt")
		if c == nil {
			return
		}
		defer c.close()
		c.send(l+" 211", "s/us", fmt.Sprintf("211,%d", 40+int(o.version)), 3*time.Second)
		c.send(l+" unknown template", "s/us", "999,a", 4*time.Second)
		c.send(l+" bad number", "s/us", "211,x", 4*time.Second)
		c.send(l+" 123", "s/us", "123", 4*time.Second)
		c.send(l+" 114", "s/us", "114,c8y_Command", time.Second)
		c.drain()
		from := time.Now()
		op := p.createOperation(p.deviceID(id), map[string]any{"c8y_Command": map[string]any{"text": `on the "service"`}})
		c.collect(l+" operation while subscribed", from, 6*time.Second)
		c.send(l+" 500", "s/us", "500", 6*time.Second)
		c.send(l+" 506", "s/us", "506,"+op+",ok", 3*time.Second)
		p.operation(l, op)
		p.fragments(l+" connected", id)
		c.close()
		from = time.Now()
		op = p.createOperation(p.deviceID(id), map[string]any{"c8y_Command": map[string]any{"text": "created while offline"}})
		time.Sleep(2 * time.Second)
		c = open(l+" reconnect", o)
		if c == nil {
			return
		}
		from = time.Now()
		p.fact("%s reconnect: subscribe s/ds %s", l, c.sub("s/ds", 1))
		c.collect(l+" pending operation on subscribe", from, 6*time.Second)
		c.send(l+" 500 after reconnect", "s/us", "500", 5*time.Second)
		c.send(l+" 506 after reconnect", "s/us", "506,"+op+",ok", 3*time.Second)
		c.close()
		time.Sleep(3 * time.Second)
		ctx, cancel := p.ctx()
		defer cancel()
		ms := p.client.Measurements.List(ctx, measurements.ListOptions{Source: p.deviceID(id), DateFrom: time.Now().Add(-time.Hour), DateTo: time.Now().Add(time.Hour)})
		if ms.Err != nil {
			p.fact("%s: measurements: %v", l, ms.Err)
			return
		}
		var values []string
		for doc := range ms.Data.Iter() {
			values = append(values, doc.Get("c8y_TemperatureMeasurement.T.value").String())
		}
		p.fact("%s: temperature measurements stored: %v", l, values)
	}

	p.section("smartrest on the mqtt service", func() {
		if devCred.user != "" {
			smartrest("service smartrest level 4, device user", devID, with(svc4, devID, devCred))
			smartrest("service smartrest level 5, device user", devID, with(svc5, devID, devCred))
		}
		ext := p.newClientID("svccert")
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
			return
		}
		key, err := certutil.ParsePrivateKeyPEM(keyPEM)
		if err != nil {
			p.fact("key: %v", err)
			return
		}
		csr, err := certutil.CreateCertificateSigningRequest(pkix.Name{CommonName: ext}, key)
		if err != nil {
			p.fact("csr: %v", err)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res := p.client.Devices.Enroll(ctx, ext, devices.EnrollOptions{CSR: csr, Register: true, Timeout: 45 * time.Second, Interval: 3 * time.Second})
		if res.Err != nil {
			p.fact("enroll: %v", res.Err)
			return
		}
		cert, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: res.Data.Certificate.Raw}), keyPEM)
		if err != nil {
			p.fact("key pair: %v", err)
			return
		}
		o := dialOpt{scheme: "tls", port: 8883, version: 4, clientID: ext, cert: &cert}
		if c := open("certificate device on core", o, "s/e"); c != nil {
			create(c, ext)
			p.fact("certificate device on core: subscribe s/ds %s", c.sub("s/ds", 1))
			c.send("certificate device 123", "s/us", "123", 4*time.Second)
			c.close()
		}
		o.port = 9883
		smartrest("service smartrest level 4, certificate", ext, o)
	})

	p.fact("probe finished")
}
