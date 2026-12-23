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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/currenttenant"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/logintokens"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser"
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

// openDevice connects to Core MQTT, subscribes to s/ds, s/dt and s/e, and creates the device.
func (p *probe) openDevice(clientID string, c cred) *conn {
	cn, res := p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: clientID, user: c.user, password: c.password})
	p.fact("device %s: connect: %s", clientID, res)
	if cn == nil {
		return nil
	}
	p.t.Cleanup(cn.close)
	p.fact("device %s: subscribe s/e %s, s/dt %s, s/ds %s", clientID, cn.sub("s/e", 1), cn.sub("s/dt", 1), cn.sub("s/ds", 1))
	cn.send("device "+clientID+" create", "s/us", "100,ci_probe_"+clientID+",c8y_MQTTProbe", 3*time.Second)
	for i := 0; i < 20 && p.deviceID(clientID) == ""; i++ {
		time.Sleep(500 * time.Millisecond)
	}
	p.fact("device %s: managed object exists: %v", clientID, p.deviceID(clientID) != "")
	return cn
}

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

func (p *probe) token(c cred) (string, error) {
	ctx, cancel := p.ctx()
	defer cancel()
	res := p.client.Tenants.LoginTokens.Create(ctx, logintokens.CreateOptions{Tenant: p.tenant, GrantType: "PASSWORD", Username: c.user, Password: c.password})
	if res.Err != nil {
		return "", res.Err
	}
	t := res.Data.AccessToken()
	p.secret(t, "token")
	return t, nil
}

func dialable(host string, port int) string {
	nc, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprint(port)), 8*time.Second)
	if err != nil {
		return "closed: " + err.Error()
	}
	_ = nc.Close()
	return "open"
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

	serviceSubscribed := false
	smartrestToggle := "not listed"
	caEnabled := false

	p.section("environment", func() {
		ctx, cancel := p.ctx()
		defer cancel()
		var apps []string
		for _, a := range tenant.Data.Get("applications.references").Array() {
			name := a.Get("application.name").String()
			if strings.Contains(strings.ToLower(name), "mqtt") || strings.Contains(strings.ToLower(name), "messaging") {
				apps = append(apps, name+" "+a.Get("application.manifest.version").String())
				if strings.HasPrefix(strings.ToLower(name), "mqtt") {
					serviceSubscribed = true
				}
			}
		}
		p.fact("subscribed applications with mqtt or messaging in the name: %v", apps)
		me := p.client.Users.Current.Get(ctx, currentuser.GetOptions{})
		if me.Err != nil {
			p.fact("current user: %v", me.Err)
		} else {
			var roles []string
			total := 0
			for _, r := range me.Data.Get("effectiveRoles").Array() {
				total++
				n := r.Get("name").String()
				if strings.Contains(n, "MQTT") || strings.Contains(n, "DEVICE") || strings.Contains(n, "TENANT") || strings.Contains(n, "USER_MANAGEMENT") {
					roles = append(roles, n)
				}
			}
			sort.Strings(roles)
			p.fact("test user: %d effective roles, of which %v", total, roles)
		}
		fs := p.client.Features.List(ctx, features.ListOptions{})
		if fs.Err != nil {
			p.fact("features: %v", fs.Err)
		} else {
			for doc := range fs.Data.Iter() {
				key := doc.Get("key").String()
				if strings.Contains(strings.ToLower(key), "mqtt") || strings.Contains(strings.ToLower(key), "smartrest") {
					p.fact("feature %s: active=%v phase=%s strategy=%s", key, doc.Get("active").Bool(), doc.Get("phase").String(), doc.Get("strategy").String())
					if key == "mqtt-service.smartrest" {
						smartrestToggle = fmt.Sprint(doc.Get("active").Bool())
					}
				}
			}
		}
		p.fact("feature mqtt-service.smartrest active: %s", smartrestToggle)
		ca := p.client.TrustedCertificates.CertificateAuthority.Get(ctx, certificateauthority.GetOptions{Tenant: p.tenant})
		if ca.Err != nil {
			p.fact("tenant certificate authority: %v", ca.Err)
		} else {
			p.fact("tenant certificate authority: status=%s autoRegistration=%v", ca.Data.Status(), ca.Data.Get("autoRegistrationEnabled").Bool())
			caEnabled = strings.EqualFold(string(ca.Data.Status()), "ENABLED")
		}
		for _, port := range []int{8883, 1883, 443, 9883, 2883} {
			p.fact("tcp port %d on the session host: %s", port, dialable(p.host, port))
		}
	})

	// ----- users of the probe -----
	bare := cred{}
	device := cred{}
	p.section("setup users", func() {
		ctx, cancel := p.ctx()
		defer cancel()
		name := "prb" + p.run + "norole"
		pw := "Pr0be!" + p.random(12) + "Zz"
		p.secret(pw, "probePassword")
		t.Cleanup(func() { p.removeUser(name) })
		res := p.client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{"userName": name, "password": pw, "enabled": true}})
		p.fact("create a user without roles: err=%v", res.Err)
		if res.Err == nil {
			bare = cred{p.tenant + "/" + name, pw}
		}

		ext := p.newClientID("reg")
		dpw := "Pr0be!" + p.random(12) + "Zz"
		p.secret(dpw, "devicePassword")
		t.Cleanup(func() { p.removeUser("device_" + ext) })
		reg := p.client.Devices.Registration.Register(ctx, "c8y_Serial", ext, "ci_probe_"+ext, registration.RegisterOptions{
			AuthType: types.BulkRegistrationAuthTypeBasic, Credentials: dpw, IsAgent: true,
		})
		p.fact("bulk registration with BASIC credentials: err=%v", reg.Err)
		if reg.Err == nil {
			device = cred{p.tenant + "/device_" + ext, dpw}
		}
	})
	deviceExt := "prb" + p.run + "reg"

	p.section("core mqtt: protocols and transports", func() {
		for _, v := range []byte{4, 3, 5} {
			id := p.newClientID(fmt.Sprintf("v%d", v))
			p.try(fmt.Sprintf("core 8883 tls, protocol level %d, user+password", v), dialOpt{scheme: "tls", port: 8883, version: v, clientID: id, user: ci.user, password: ci.password})
		}
		id := p.newClientID("ws")
		p.try("core wss 443 /mqtt, user+password, 3.1.1", dialOpt{scheme: "wss", port: 443, version: 4, clientID: id, user: ci.user, password: ci.password})
		// never send a real password without TLS
		p.try("core 1883 plain, unknown user (answer only)", dialOpt{scheme: "tcp", port: 1883, version: 4, clientID: id, user: p.tenant + "/prbnobody" + p.run, password: "x"})
		p.try("core 8883 keep session (cleanSession=false)", dialOpt{scheme: "tls", port: 8883, version: 4, clientID: id, user: ci.user, password: ci.password, keepSess: true})
		long := p.newClientID("long" + strings.Repeat("x", 30))
		p.try("core 8883 3.1 with a client ID longer than 23", dialOpt{scheme: "tls", port: 8883, version: 3, clientID: long, user: ci.user, password: ci.password})
		p.try("core 8883 3.1.1 with a client ID longer than 23", dialOpt{scheme: "tls", port: 8883, version: 4, clientID: long, user: ci.user, password: ci.password})
		p.try("core 8883 user without tenant prefix", dialOpt{scheme: "tls", port: 8883, version: 4, clientID: id, user: p.user, password: ci.password})
		if c, res := p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: "d:" + id + ":defaultTemplate", user: ci.user, password: ci.password}); c != nil {
			p.fact("core client ID form d:<serial>:<template>: %s", res)
			c.close()
		} else {
			p.fact("core client ID form d:<serial>:<template>: %s", res)
		}
	})

	p.section("errors on connect", func() {
		id := p.newClientID("err")
		unknown := p.tenant + "/prbnobody" + p.run
		for _, port := range []int{8883, 9883} {
			p.try(fmt.Sprintf("port %d 3.1.1 unknown user", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: unknown, password: "wrong-" + p.random(4)})
			p.try(fmt.Sprintf("port %d 3.1.1 no username and no password", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id})
			if bare.user != "" {
				p.try(fmt.Sprintf("port %d 3.1.1 wrong password of an existing user (probe user)", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: bare.user, password: "wrong-" + p.random(4)})
				p.try(fmt.Sprintf("port %d 3.1.1 user without any role", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: bare.user, password: bare.password})
			}
		}
		p.try("port 9883 MQTT 5 unknown user", dialOpt{scheme: "tls", port: 9883, version: 5, clientID: id, user: unknown, password: "wrong"})
		if bare.user != "" {
			p.try("port 9883 MQTT 5 user without any role", dialOpt{scheme: "tls", port: 9883, version: 5, clientID: id, user: bare.user, password: bare.password})
			if c, res := p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: id, user: bare.user, password: bare.password}); c != nil {
				p.fact("no-role user on core: %s", res)
				p.fact("no-role user subscribe s/e: %s, s/ds: %s", c.sub("s/e", 1), c.sub("s/ds", 1))
				c.send("no-role user publish", "s/us", "100,ci_probe_"+id+",c8y_MQTTProbe", 3*time.Second)
				p.fact("no-role user: device created: %v", p.deviceID(id) != "")
				c.close()
			}
		}
		if device.user != "" {
			p.try("port 8883 device user, client ID = its own external ID", dialOpt{scheme: "tls", port: 8883, version: 4, clientID: deviceExt, user: device.user, password: device.password})
			p.try("port 9883 device user (devices group, no Mqtt service permission), 3.1.1", dialOpt{scheme: "tls", port: 9883, version: 4, clientID: deviceExt, user: device.user, password: device.password})
			p.try("port 9883 device user, MQTT 5", dialOpt{scheme: "tls", port: 9883, version: 5, clientID: deviceExt, user: device.user, password: device.password})
			p.try("port 8883 device user with a client ID of another device", dialOpt{scheme: "tls", port: 8883, version: 4, clientID: id, user: device.user, password: device.password})
		}
	})

	p.section("token authentication", func() {
		who, c := "device user", device
		tok, err := p.token(c)
		if device.user == "" || err != nil {
			p.fact("token for the device user: %v", err)
			who, c = "test user", cred{p.user, p.password}
			tok, err = p.token(c)
		} else {
			tok, err = p.token(cred{strings.TrimPrefix(c.user, p.tenant+"/"), c.password})
		}
		if err != nil {
			p.fact("no token: %v", err)
			return
		}
		p.fact("token of the %s obtained (length %d)", who, len(tok))
		id := p.newClientID("tok")
		if who == "device user" {
			id = deviceExt
		}
		userName := c.user
		if !strings.Contains(userName, "/") {
			userName = p.tenant + "/" + userName
		}
		for _, port := range []int{8883, 9883} {
			p.try(fmt.Sprintf("token on %d: username <tenant>/<user>, password=token", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: userName, password: tok})
			p.try(fmt.Sprintf("token on %d: username <tenant>/<user>, password=Bearer token", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: userName, password: "Bearer " + tok})
			p.try(fmt.Sprintf("token on %d: username <tenant>/, password=token", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: p.tenant + "/", password: tok})
			p.try(fmt.Sprintf("token on %d: username=token, no password", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: tok})
			p.try(fmt.Sprintf("token on %d: username <tenant>, password=token", port), dialOpt{scheme: "tls", port: port, version: 4, clientID: id, user: p.tenant, password: tok})
		}
		p.try("token on 9883 MQTT 5: username <tenant>/<user>, password=token", dialOpt{scheme: "tls", port: 9883, version: 5, clientID: id, user: userName, password: tok})
		p.try("token on wss: Authorization Bearer header, no username", dialOpt{scheme: "wss", port: 443, version: 4, clientID: id, headers: http.Header{"Authorization": {"Bearer " + tok}}})
		p.try("token on wss: authorization cookie, no username", dialOpt{scheme: "wss", port: 443, version: 4, clientID: id, headers: http.Header{"Cookie": {"authorization=" + tok}}})
		p.try("token on wss: username <tenant>/<user>, password=token", dialOpt{scheme: "wss", port: 443, version: 4, clientID: id, user: userName, password: tok})
	})

	p.section("smartrest over core mqtt: s/e, replies", func() {
		id := p.newClientID("sr")
		c := p.openDevice(id, ci)
		if c == nil {
			return
		}
		defer c.close()
		for _, x := range []struct{ name, row string }{
			{"unknown template", "999,abc"},
			{"unknown three digit static template", "190"},
			{"template which is not a number", "abc,1"},
			{"missing field 211", "211"},
			{"missing field 200", "200,c8y_Water"},
			{"missing field 301", "301"},
			{"bad number 211", "211,abc"},
			{"bad number 200", "200,c8y_Water,level,abc"},
			{"bad time", "211,25,notatime"},
			{"bad severity 305", "305,c8y_Nothing,HUGE"},
			{"clear an alarm that does not exist", "306,c8y_Nothing"},
			{"unclosed quote", `400,c8y_Probe,"open`},
			{"executing without operation", "501,c8y_Restart"},
			{"unknown operation id", "504,999999999999"},
			{"two bad rows in one message", "211,25\n999,a\n211,x"},
			{"valid 211", "211,25"},
			{"quote escaped with backslash", `400,c8y_ProbeQuote,"say \"hi\", ok\\ end"`},
			{"quote doubled as in CSV", `400,c8y_ProbeDoubled,"say ""hi"""`},
			{"empty message", ""},
		} {
			c.send("s/e "+x.name, "s/us", x.row, 3*time.Second)
		}
		ctx, cancel := p.ctx()
		defer cancel()
		ev := p.client.Events.List(ctx, eventsListFor(p.deviceID(id)))
		if ev.Err == nil {
			for doc := range ev.Data.Iter() {
				p.fact("stored event type=%s text=%q", doc.Get("type").String(), doc.Get("text").String())
			}
		}
		for _, row := range []string{"123", "600", "602", "105", "500"} {
			c.send("request "+row, "s/us", row, 4*time.Second)
		}
		c.send("transient t/us 211", "t/us", "211,26", 2*time.Second)
		c.send("t/us bad row", "t/us", "999", 3*time.Second)
		c.send("123 on t/us", "t/us", "123", 3*time.Second)
		p.fact("qos 2 publish s/us: %s", c.pub("s/us", "211,27", 2, false))
		p.fact("subscribe qos 2 s/ds: %s", c.sub("s/ds", 2))
		p.fact("subscribe # : %s", c.sub("#", 1))
		p.fact("subscribe free/topic : %s", c.sub("free/topic", 1))
		c.state("after wildcard and free subscriptions", time.Now(), 2*time.Second)
		big := "400,c8y_Big," + strings.Repeat("a", 20000)
		c.send("payload of 20000 bytes", "s/us", big, 4*time.Second)
		c.state("after a too large message", time.Now(), 2*time.Second)
		c.close()

		c2 := p.openDevice(id, ci)
		if c2 == nil {
			return
		}
		defer c2.close()
		from := time.Now()
		p.fact("publish a free topic: %s", c2.pub("free/topic", "x", 1, false))
		c2.collect("free topic", from, 3*time.Second)
		c2.state("after publishing a free topic", from, 2*time.Second)
		c2.close()
	})

	p.section("operations over core mqtt", func() {
		id := p.newClientID("op")
		c := p.openDevice(id, ci)
		if c == nil {
			return
		}
		c.send("114", "s/us", "114,c8y_Command,c8y_Restart", 3*time.Second)
		moID := p.deviceID(id)
		c.drain()
		command := "echo \"a,b\" c:\\tmp\nsecond line"
		from := time.Now()
		op1 := p.createOperation(moID, map[string]any{"c8y_Command": map[string]any{"text": command}})
		p.fact("command text of operation 1: %q", command)
		c.collect("operation while subscribed", from, 6*time.Second)
		c.send("501", "s/us", "501,c8y_Command", 2*time.Second)
		p.operation("after 501", op1)
		c.send("503 with result", "s/us", `503,c8y_Command,"out \"quoted\", line1
line2"`, 2*time.Second)
		p.operation("after 503", op1)
		op2 := p.createOperation(moID, map[string]any{"c8y_Restart": map[string]any{}})
		c.collect("restart operation", time.Now(), 5*time.Second)
		c.send("501 restart", "s/us", "501,c8y_Restart", 2*time.Second)
		c.send("502 with reason", "s/us", `502,c8y_Restart,"No power"`, 2*time.Second)
		p.operation("after 502", op2)
		c.close()

		time.Sleep(2 * time.Second)
		op3 := p.createOperation(moID, map[string]any{"c8y_Command": map[string]any{"text": "created while offline"}})
		p.operation("created while disconnected", op3)
		time.Sleep(2 * time.Second)
		c, res := p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: id, user: ci.user, password: ci.password})
		p.fact("reconnect: %s", res)
		if c == nil {
			return
		}
		from = time.Now()
		c.collect("after reconnect, before subscribe", from, 3*time.Second)
		from = time.Now()
		p.fact("subscribe s/ds: %s, s/e: %s", c.sub("s/ds", 1), c.sub("s/e", 1))
		c.collect("pending operation after subscribing to s/ds", from, 10*time.Second)
		p.operation("after delivery or not", op3)
		c.send("500", "s/us", "500", 6*time.Second)
		c.send("500 again", "s/us", "500", 5*time.Second)
		c.send("504 by id", "s/us", "504,"+op3, 2*time.Second)
		p.operation("after 504", op3)
		c.send("500 while EXECUTING", "s/us", "500", 5*time.Second)
		c.send("506 by id with result", "s/us", "506,"+op3+",done", 2*time.Second)
		p.operation("after 506", op3)
		c.send("500 with nothing pending", "s/us", "500", 4*time.Second)

		op4 := p.createOperation(moID, map[string]any{"c8y_Restart": map[string]any{}})
		c.collect("operation 4 live", time.Now(), 5*time.Second)
		c.close()
		time.Sleep(2 * time.Second)
		c, res = p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: id, user: ci.user, password: ci.password})
		p.fact("reconnect again: %s", res)
		if c == nil {
			return
		}
		defer c.close()
		from = time.Now()
		p.fact("subscribe s/ds: %s", c.sub("s/ds", 1))
		c.collect("delivered but not started operation, on the next subscribe", from, 8*time.Second)
		c.send("500", "s/us", "500", 5*time.Second)
		p.operation("operation 4", op4)
	})

	p.section("c8y_Connection and c8y_Availability", func() {
		id := p.newClientID("av")
		c := p.openDevice(id, ci)
		if c == nil {
			return
		}
		c.send("117", "s/us", "117,1", time.Second)
		c.close()
		time.Sleep(10 * time.Second)
		p.fragments("disconnected", id)
		c, res := p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: id, user: ci.user, password: ci.password})
		p.fact("connect: %s", res)
		if c == nil {
			return
		}
		defer c.close()
		from := time.Now()
		for _, w := range []time.Duration{2, 10, 30} {
			time.Sleep(time.Until(from.Add(w * time.Second)))
			p.fragments(fmt.Sprintf("connected without subscription, %ds", w), id)
		}
		p.fact("subscribe s/ds: %s", c.sub("s/ds", 1))
		from = time.Now()
		for _, w := range []time.Duration{3, 15, 30} {
			time.Sleep(time.Until(from.Add(w * time.Second)))
			p.fragments(fmt.Sprintf("subscribed to s/ds, %ds", w), id)
		}
		c.send("211", "s/us", "211,1", time.Second)
		time.Sleep(10 * time.Second)
		p.fragments("after sending data", id)
		c.close()
		from = time.Now()
		for _, w := range []time.Duration{2, 15, 75} {
			time.Sleep(time.Until(from.Add(w * time.Second)))
			p.fragments(fmt.Sprintf("disconnected, %ds", w), id)
		}
	})

	p.section("duplicate client ID on core mqtt", func() {
		id := p.newClientID("dup")
		pairs := []struct {
			label       string
			first, next dialOpt
		}{
			{"tls then tls", dialOpt{scheme: "tls", port: 8883, version: 4}, dialOpt{scheme: "tls", port: 8883, version: 4}},
			{"tls then websocket", dialOpt{scheme: "tls", port: 8883, version: 4}, dialOpt{scheme: "wss", port: 443, version: 4}},
			{"websocket then tls", dialOpt{scheme: "wss", port: 443, version: 4}, dialOpt{scheme: "tls", port: 8883, version: 4}},
			{"3.1 then 3.1.1", dialOpt{scheme: "tls", port: 8883, version: 3}, dialOpt{scheme: "tls", port: 8883, version: 4}},
		}
		run := func(label string, first, next dialOpt, id2 string) {
			first.clientID, next.clientID = id, id2
			if first.user == "" {
				first.user, first.password = ci.user, ci.password
			}
			if next.user == "" {
				next.user, next.password = ci.user, ci.password
			}
			a, resA := p.connect(first)
			if a == nil {
				p.fact("%s: first: %s", label, resA)
				return
			}
			defer a.close()
			a.sub("s/ds", 1)
			time.Sleep(time.Second)
			from := time.Now()
			b, resB := p.connect(next)
			p.fact("%s: second connect: %s", label, resB)
			if b == nil {
				a.state(label+": first", from, 2*time.Second)
				return
			}
			defer b.close()
			p.fact("%s: second subscribe s/ds: %s", label, b.sub("s/ds", 1))
			a.state(label+": first", from, 8*time.Second)
			b.state(label+": second", from, time.Second)
		}
		for _, x := range pairs {
			run("core "+x.label, x.first, x.next, id)
			time.Sleep(time.Second)
		}
		if device.user != "" {
			old := id
			id = deviceExt
			run("core test user then device user, same client ID", dialOpt{scheme: "tls", port: 8883, version: 4}, dialOpt{scheme: "tls", port: 8883, version: 4, user: device.user, password: device.password}, id)
			id = old
		}
		run("core client ID <id> then d:<id>", dialOpt{scheme: "tls", port: 8883, version: 4}, dialOpt{scheme: "tls", port: 8883, version: 4}, "d:"+id)
	})

	p.section("mqtt service", func() {
		p.fact("mqtt-service subscribed: %v, smartrest toggle: %s", serviceSubscribed, smartrestToggle)
		id := p.newClientID("svc")
		for _, v := range []byte{4, 3, 5} {
			p.try(fmt.Sprintf("service 9883 protocol level %d, user+password", v), dialOpt{scheme: "tls", port: 9883, version: v, clientID: id, user: ci.user, password: ci.password})
		}
		p.try("service 2883 plain, unknown user (answer only)", dialOpt{scheme: "tcp", port: 2883, version: 4, clientID: id, user: p.tenant + "/prbnobody" + p.run, password: "x"})
		p.try("service websocket 443 /mqtt is core", dialOpt{scheme: "wss", port: 9883, version: 4, clientID: id, user: ci.user, password: ci.password})
		for _, v := range []byte{4, 5} {
			p.try(fmt.Sprintf("service level %d keep session", v), dialOpt{scheme: "tls", port: 9883, version: v, clientID: id, user: ci.user, password: ci.password, keepSess: true})
			c, res := p.connect(dialOpt{scheme: "tls", port: 9883, version: v, clientID: id, user: ci.user, password: ci.password})
			p.fact("service level %d: %s", v, res)
			if c == nil {
				continue
			}
			l := fmt.Sprintf("service level %d", v)
			p.fact("%s subscribe probe/a: %s", l, c.sub("probe/a", 1))
			c.send(l+" own free topic", "probe/a", `{"t":25}`, 4*time.Second)
			p.fact("%s subscribe probe/q2 qos 2: %s", l, c.sub("probe/q2", 2))
			p.fact("%s subscribe # : %s", l, c.sub("#", 1))
			p.fact("%s subscribe probe/+ : %s", l, c.sub("probe/+", 1))
			c.state(l+" after subscriptions", time.Now(), 2*time.Second)
			c.close()
			for _, x := range []struct {
				name   string
				qos    byte
				retain bool
				size   int
			}{{"qos 2 publish", 2, false, 3}, {"retained publish", 1, true, 3}, {"publish of 20000 bytes", 1, false, 20000}} {
				c, res := p.connect(dialOpt{scheme: "tls", port: 9883, version: v, clientID: id, user: ci.user, password: ci.password})
				if c == nil {
					p.fact("%s: %s", l, res)
					continue
				}
				from := time.Now()
				p.fact("%s %s: %s", l, x.name, c.pub("probe/b", strings.Repeat("a", x.size), x.qos, x.retain))
				c.state(l+" after "+x.name, from, 3*time.Second)
				c.close()
			}
		}

		// SmartREST on the service, for a device which Core MQTT created
		sid := p.newClientID("svcsr")
		core := p.openDevice(sid, ci)
		if core == nil {
			return
		}
		core.send("114", "s/us", "114,c8y_Command", time.Second)
		core.close()
		time.Sleep(time.Second)
		for _, v := range []byte{4, 5} {
			l := fmt.Sprintf("service smartrest level %d", v)
			c, res := p.connect(dialOpt{scheme: "tls", port: 9883, version: v, clientID: sid, user: ci.user, password: ci.password})
			p.fact("%s: %s", l, res)
			if c == nil {
				continue
			}
			p.fact("%s subscribe s/e %s, s/ds %s", l, c.sub("s/e", 1), c.sub("s/ds", 1))
			c.send(l+" 211", "s/us", fmt.Sprintf("211,%d", 40+int(v)), 3*time.Second)
			c.send(l+" unknown template", "s/us", "999,a", 4*time.Second)
			c.send(l+" bad number", "s/us", "211,x", 4*time.Second)
			c.send(l+" 123", "s/us", "123", 4*time.Second)
			op := p.createOperation(p.deviceID(sid), map[string]any{"c8y_Command": map[string]any{"text": "on the service"}})
			c.collect(l+" operation while subscribed", time.Now(), 6*time.Second)
			c.send(l+" 500", "s/us", "500", 6*time.Second)
			c.send(l+" 506", "s/us", "506,"+op+",ok", 3*time.Second)
			p.operation(l, op)
			p.fragments(l+" connected", sid)
			c.close()
			time.Sleep(time.Second)
		}
		time.Sleep(3 * time.Second)
		ctx, cancel := p.ctx()
		defer cancel()
		ms := p.client.Measurements.List(ctx, measurements.ListOptions{Source: p.deviceID(sid), DateFrom: time.Now().Add(-time.Hour), DateTo: time.Now().Add(time.Hour)})
		if ms.Err != nil {
			p.fact("service smartrest: measurements: %v", ms.Err)
		} else {
			var values []string
			for doc := range ms.Data.Iter() {
				values = append(values, doc.Get("c8y_TemperatureMeasurement.T.value").String())
			}
			p.fact("service smartrest: temperature measurements stored: %v (41..45 would be from the service)", values)
		}
		als := p.client.Alarms.List(ctx, alarms.ListOptions{Source: p.deviceID(sid)})
		if als.Err == nil {
			n := 0
			for range als.Data.Iter() {
				n++
			}
			p.fact("service smartrest: %d alarms on the device", n)
		}
		newID := p.newClientID("svcnew")
		if c, res := p.connect(dialOpt{scheme: "tls", port: 9883, version: 4, clientID: newID, user: ci.user, password: ci.password}); c != nil {
			p.fact("service new client ID: %s; subscribe s/e %s", res, c.sub("s/e", 1))
			c.send("service new client ID 211", "s/us", "211,9", 5*time.Second)
			p.fact("service: an unknown client ID sending 211 creates a device: %v", p.deviceID(newID) != "")
			c.close()
		}
	})

	p.section("duplicate client ID on the mqtt service and across endpoints", func() {
		id := p.newClientID("dupsvc")
		run := func(label string, first, next dialOpt) {
			first.clientID, next.clientID = id, id
			first.user, first.password = ci.user, ci.password
			next.user, next.password = ci.user, ci.password
			a, resA := p.connect(first)
			if a == nil {
				p.fact("%s: first: %s", label, resA)
				return
			}
			defer a.close()
			from := time.Now()
			b, resB := p.connect(next)
			p.fact("%s: second connect: %s", label, resB)
			if b == nil {
				a.state(label+": first", from, 2*time.Second)
				return
			}
			defer b.close()
			a.state(label+": first", from, 12*time.Second)
			b.state(label+": second", from, time.Second)
		}
		svc4 := dialOpt{scheme: "tls", port: 9883, version: 4}
		svc5 := dialOpt{scheme: "tls", port: 9883, version: 5}
		core := dialOpt{scheme: "tls", port: 8883, version: 4}
		run("service 3.1.1 then 3.1.1", svc4, svc4)
		run("service 5 then 5", svc5, svc5)
		run("service 5 then 3.1.1", svc5, svc4)
		run("core then service", core, svc4)
		run("service then core", svc4, core)
	})

	p.section("device certificate", func() {
		if !caEnabled {
			p.fact("the tenant certificate authority is not enabled: not tested")
			return
		}
		ext := p.newClientID("cert")
		other := p.newClientID("certother")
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
		res := p.client.Devices.Enroll(ctx, ext, devices.EnrollOptions{CSR: csr, Register: true, Timeout: 45 * time.Second, Interval: 3 * time.Second,
			OnRegistrationRequired: func(r devices.RegistrationRequired) { p.fact("enroll: registration failed: %v", r.Err) }})
		if res.Err != nil {
			p.fact("enroll: %v", res.Err)
			return
		}
		leaf := res.Data.Certificate
		p.fact("certificate issued: CN matches=%v, issuer O=%v, valid %s", leaf.Subject.CommonName == ext, len(leaf.Issuer.Organization) > 0, leaf.NotAfter.Sub(leaf.NotBefore).Round(time.Hour))
		cert, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw}), keyPEM)
		if err != nil {
			p.fact("key pair: %v", err)
			return
		}
		for _, port := range []int{8883, 9883} {
			l := fmt.Sprintf("certificate on %d", port)
			p.try(l+" CN=clientID, no username", dialOpt{scheme: "tls", port: port, version: 4, clientID: ext, cert: &cert})
			p.try(l+" CN=clientID, username=tenant", dialOpt{scheme: "tls", port: port, version: 4, clientID: ext, user: p.tenant, cert: &cert})
			p.try(l+" CN differs from clientID, no username", dialOpt{scheme: "tls", port: port, version: 4, clientID: other, cert: &cert})
			p.try(l+" CN differs from clientID, username=tenant", dialOpt{scheme: "tls", port: port, version: 4, clientID: other, user: p.tenant, cert: &cert})
			p.try(l+" CN=clientID with a wrong password too", dialOpt{scheme: "tls", port: port, version: 4, clientID: ext, user: p.tenant + "/prbnobody" + p.run, password: "wrong", cert: &cert})
		}
		p.try("certificate on 9883 MQTT 5 username=tenant", dialOpt{scheme: "tls", port: 9883, version: 5, clientID: ext, user: p.tenant, cert: &cert})
		p.try("certificate on wss 443", dialOpt{scheme: "wss", port: 443, version: 4, clientID: ext, cert: &cert})
		if c, r := p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: ext, cert: &cert}); c != nil {
			defer c.close()
			p.fact("certificate device: %s; subscribe s/e %s s/ds %s", r, c.sub("s/e", 1), c.sub("s/ds", 1))
			c.send("certificate device 100", "s/us", "100,ci_probe_"+ext+",c8y_MQTTProbe", 3*time.Second)
			c.send("certificate device 123", "s/us", "123", 3*time.Second)
		}
		if c, r := p.connect(dialOpt{scheme: "tls", port: 8883, version: 4, clientID: other, cert: &cert}); c != nil {
			p.fact("mismatched client ID on core: %s; subscribe s/e %s", r, c.sub("s/e", 1))
			c.send("mismatched client ID sends 211", "s/us", "211,2", 4*time.Second)
			p.fact("mismatched client ID: a device for it exists: %v", p.deviceID(other) != "")
			c.close()
		}
	})

	p.fact("probe finished")
}
