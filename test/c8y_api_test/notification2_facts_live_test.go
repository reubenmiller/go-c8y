package api_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/internal/pkg/wsurl"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Live check L1 of the change docs-before-v2 (D9): what does Notification 2.0
// do with group trees, message headers, deleted subscriptions, expired tokens
// and type filters? The test only records. It fails on setup errors only, and
// it skips when the user lacks the role to create a subscription or a token.
// Every observation is logged with the prefix "L1" and written to the step
// summary.
//
// It needs a real tenant, so it runs in the test-live job only.

type n2msg struct {
	at          time.Time
	ident, desc string
	action      string
	payload     string
}

type n2consumer struct {
	name string
	conn *websocket.Conn
	t0   time.Time

	mu        sync.Mutex
	msgs      []n2msg
	closed    bool
	closedAt  time.Time
	closeCode int
	closeText string
	closeErr  string
	done      chan struct{}
}

func (c *n2consumer) messages() []n2msg {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]n2msg(nil), c.msgs...)
}

func (c *n2consumer) closeInfo() (closed bool, after time.Duration, code int, text, errText string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		return false, 0, 0, "", ""
	}
	return true, c.closedAt.Sub(c.t0).Round(100 * time.Millisecond), c.closeCode, c.closeText, c.closeErr
}

func (c *n2consumer) read() {
	defer close(c.done)
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			c.mu.Lock()
			c.closed = true
			c.closedAt = time.Now()
			var ce *websocket.CloseError
			if errors.As(err, &ce) {
				c.closeCode, c.closeText = ce.Code, ce.Text
			} else {
				c.closeErr = err.Error()
			}
			c.mu.Unlock()
			return
		}
		lines := strings.SplitN(string(data), "\n", 4)
		m := n2msg{at: time.Now()}
		if len(lines) > 0 {
			m.ident = lines[0]
		}
		if len(lines) > 1 {
			m.desc = lines[1]
		}
		if len(lines) > 2 {
			m.action = lines[2]
		}
		if len(lines) > 3 {
			m.payload = strings.TrimSpace(lines[3])
		}
		c.mu.Lock()
		c.msgs = append(c.msgs, m)
		c.mu.Unlock()
		_ = c.conn.WriteMessage(websocket.TextMessage, []byte(m.ident))
	}
}

// n2probe holds the client and the cleanup state of the test.
type n2probe struct {
	t      *testing.T
	client *api.Client
	ctx    context.Context
	base   *url.URL
	prefix string
}

// do sends a request and returns the HTTP status and the body, also for an
// error answer. status 0 means that no response came.
func (p *n2probe) do(method, path string, query url.Values, body any) (int, string) {
	opts := api.RequestOptions{Method: method, Path: path, Body: body}
	if query != nil {
		opts.Query = query
	}
	res := p.client.Request(p.ctx, opts)
	if res.Err != nil {
		var ce core.Error
		var cp *core.Error
		switch {
		case errors.As(res.Err, &cp):
			return cp.Code, cp.MessageRaw
		case errors.As(res.Err, &ce):
			return ce.Code, ce.MessageRaw
		}
		return res.HTTPStatus, res.Err.Error()
	}
	return res.HTTPStatus, res.Data.String()
}

// must sends a request which has to succeed and returns the body.
func (p *n2probe) must(method, path string, query url.Values, body any) gjson.Result {
	p.t.Helper()
	st, out := p.do(method, path, query, body)
	require.True(p.t, st >= 200 && st < 300, "%s %s: %d %s", method, path, st, out)
	return gjson.Parse(out)
}

func (p *n2probe) device(name string) string {
	p.t.Helper()
	id := p.must("POST", "/inventory/managedObjects", nil, map[string]any{
		"name": p.prefix + "_" + name, "type": "ci_n2_device", "c8y_IsDevice": map[string]any{},
	}).Get("id").String()
	require.NotEmpty(p.t, id)
	p.t.Cleanup(func() {
		p.do("DELETE", "/inventory/managedObjects/"+id, url.Values{"cascade": {"true"}}, nil)
		p.do("DELETE", "/devicecontrol/operations", url.Values{"deviceId": {id}}, nil)
	})
	return id
}

func (p *n2probe) group(name, typ string) string {
	p.t.Helper()
	id := p.must("POST", "/inventory/managedObjects", nil, map[string]any{
		"name": p.prefix + "_" + name, "type": typ, "c8y_IsDeviceGroup": map[string]any{},
	}).Get("id").String()
	require.NotEmpty(p.t, id)
	p.t.Cleanup(func() {
		p.do("DELETE", "/inventory/managedObjects/"+id, url.Values{"cascade": {"true"}}, nil)
	})
	return id
}

func (p *n2probe) addAsset(parent, child string) {
	p.t.Helper()
	p.must("POST", "/inventory/managedObjects/"+parent+"/childAssets", nil, map[string]any{"managedObject": map[string]any{"id": child}})
}

// subscribe creates a subscription on source and returns its id. The platform
// answer is returned too, for a refusal.
func (p *n2probe) subscribe(name, source string, filter map[string]any) (id string, status int, body string) {
	status, body = p.do("POST", "/notification2/subscriptions", nil, map[string]any{
		"context": "mo", "subscription": name, "source": map[string]any{"id": source}, "subscriptionFilter": filter,
	})
	if status >= 200 && status < 300 {
		id = gjson.Get(body, "id").String()
		p.t.Cleanup(func() {
			p.do("DELETE", "/notification2/subscriptions/"+id, nil, nil)
		})
	}
	return id, status, body
}

func (p *n2probe) token(name string, minutes int) (token string, status int, body string) {
	req := map[string]any{"subscriber": "l1" + strings.ReplaceAll(p.prefix, "_", ""), "subscription": name}
	if minutes > 0 {
		req["expiresInMinutes"] = minutes
	}
	status, body = p.do("POST", "/notification2/token", nil, req)
	return gjson.Get(body, "token").String(), status, body
}

// dial opens the consumer socket. On a refused upgrade it returns the status
// and the body of the answer.
func (p *n2probe) dial(token, consumer string) (c *n2consumer, status int, body string) {
	u, err := wsurl.GetWebsocketURL(p.base.String(), "notification2/consumer/")
	require.NoError(p.t, err)
	u.RawQuery = "token=" + url.QueryEscape(token) + "&consumer=" + consumer
	t0 := time.Now()
	conn, resp, err := websocket.DefaultDialer.DialContext(p.ctx, u.String(), http.Header{})
	if err != nil {
		if resp != nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, resp.StatusCode, string(b)
		}
		return nil, 0, err.Error()
	}
	c = &n2consumer{name: consumer, conn: conn, t0: t0, done: make(chan struct{})}
	p.t.Cleanup(func() { conn.Close() })
	go c.read()
	return c, 101, ""
}

func (p *n2probe) connect(sub, consumer string, minutes int) (*n2consumer, string) {
	tok, st, body := p.token(sub, minutes)
	require.True(p.t, st >= 200 && st < 300, "token for %s: %d %s", sub, st, body)
	c, dst, dbody := p.dial(tok, consumer)
	require.NotNil(p.t, c, "dial %s: %d %s", sub, dst, dbody)
	return c, tok
}

func jwtClaims(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return err.Error()
	}
	return string(b)
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 900 {
		s = s[:900] + "..."
	}
	return s
}

func cell(s string) string { return strings.ReplaceAll(oneLine(s), "|", "\\|") }

func nowTS() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func TestLive_Notification2Facts(t *testing.T) {
	testcore.SkipOffline(t, "the platform behavior of Notification 2.0 needs a live tenant")
	client := testcore.CreateTestClientBasicAuth(t)
	suffix := strings.ToLower(testingutils.RandomString(8))
	p := &n2probe{t: t, client: client, ctx: context.Background(), base: client.BaseURL(), prefix: "ci_n2_" + suffix}
	short := "l1" + suffix // prefix of the subscription names

	var summary strings.Builder
	summary.WriteString("## L1 Notification 2.0 facts (run " + nowTS() + ")\n\n")
	t.Cleanup(func() { testcore.StepSummary(t, summary.String()) })
	logf := func(format string, args ...any) {
		line := fmt.Sprintf(format, args...)
		t.Log("L1 " + line)
	}

	// preflight: the user needs ROLE_NOTIFICATION_2_ADMIN
	pre := p.device("pre")
	preName := short + "pre"
	_, st, body := p.subscribe(preName, pre, map[string]any{"apis": []string{"alarms"}})
	if st == 403 {
		logf("ROLE_AVAILABLE=false: subscription create answered 403: %s", oneLine(body))
		summary.WriteString("ROLE_AVAILABLE=false: the subscription request answered 403: `" + cell(body) + "`\n")
		t.Skip("the user cannot create Notification 2.0 subscriptions (403)")
	}
	require.True(t, st >= 200 && st < 300, "preflight subscription: %d %s", st, body)
	_, st, body = p.token(preName, 0)
	if st == 403 {
		logf("ROLE_AVAILABLE=false: token create answered 403: %s", oneLine(body))
		summary.WriteString("ROLE_AVAILABLE=false: the token request answered 403: `" + cell(body) + "`\n")
		t.Skip("the user cannot create Notification 2.0 tokens (403)")
	}
	require.True(t, st >= 200 && st < 300, "preflight token: %d %s", st, body)
	logf("ROLE_AVAILABLE=true")
	summary.WriteString("ROLE_AVAILABLE=true\n\n")

	// fact 4 runs in the background: it needs 70 seconds
	exp := make(chan string, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				exp <- fmt.Sprintf("panic: %v", r)
			}
		}()
		exp <- p.factExpiredToken(short, logf)
	}()

	summary.WriteString(p.factGroupDelivery(short, logf))
	summary.WriteString(p.factHeaders(short, logf))
	summary.WriteString(p.factTypeFilter(short, logf))
	summary.WriteString(p.factDeletedSubscription(short, logf))
	summary.WriteString(<-exp)
}

func nowStamp() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// activity creates an alarm, an event, a measurement, a managed object update
// and an operation for the device and returns nothing: the consumers record
// what arrives.
func (p *n2probe) activity(id, label string) {
	p.do("POST", "/alarm/alarms", nil, map[string]any{"source": map[string]any{"id": id}, "type": "ci_n2_alarm", "text": label, "severity": "MINOR", "time": nowStamp()})
	p.do("POST", "/event/events", nil, map[string]any{"source": map[string]any{"id": id}, "type": "ci_n2_event", "text": label, "time": nowStamp()})
	p.do("POST", "/measurement/measurements", nil, map[string]any{"source": map[string]any{"id": id}, "type": "ci_n2_meas", "time": nowStamp(), "c8y_T": map[string]any{"T": map[string]any{"value": 1, "unit": "C"}}})
	p.do("PUT", "/inventory/managedObjects/"+id, nil, map[string]any{"ci_n2_touch": time.Now().UnixNano()})
	p.do("POST", "/devicecontrol/operations", nil, map[string]any{"deviceId": id, "description": label, "c8y_Restart": map[string]any{}})
}

// source returns the id of the object a notification is about.
func n2source(api, payload string) string {
	switch api {
	case "operations":
		return gjson.Get(payload, "deviceId").String()
	case "managedobjects":
		return gjson.Get(payload, "id").String()
	}
	return gjson.Get(payload, "source.id").String()
}

func (p *n2probe) factGroupDelivery(short string, logf func(string, ...any)) string {
	t := p.t
	g := p.group("g", "c8y_DeviceGroup")
	s := p.group("s", "c8y_DeviceSubgroup")
	d := p.device("d")
	e := p.device("e")
	p.addAsset(g, s)
	p.addAsset(s, d)
	p.addAsset(g, e)
	labels := map[string]string{g: "G", s: "S", d: "D", e: "E"}
	logf("tree: G=%s S=%s D=%s E=%s", g, s, d, e)

	apis := []string{"alarms", "alarmsWithChildren", "events", "eventsWithChildren", "measurements", "managedobjects", "operations"}
	consumers := map[string]*n2consumer{}
	for i, a := range apis {
		name := fmt.Sprintf("%sg%d", short, i)
		_, st, body := p.subscribe(name, g, map[string]any{"apis": []string{a}})
		require.True(t, st >= 200 && st < 300, "group subscription %s: %d %s", a, st, body)
		c, _ := p.connect(name, fmt.Sprintf("c%sg%d", short, i), 0)
		consumers[a] = c
	}
	time.Sleep(5 * time.Second)
	for _, id := range []string{g, s, e, d} {
		p.activity(id, "group delivery "+labels[id])
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(25 * time.Second)

	var sb strings.Builder
	sb.WriteString("### Fact 1: subscription on group G (subgroup S, device D in S, device E in G)\n\n")
	sb.WriteString("The activity: an alarm, an event, a measurement, an update and an operation for each of G, S, E and D.\n\n")
	sb.WriteString("| API | items received (source: count) |\n|---|---|\n")
	for _, a := range apis {
		counts := map[string]int{}
		for _, m := range consumers[a].messages() {
			src := n2source(a, m.payload)
			l := labels[src]
			if l == "" {
				l = "other:" + src
			}
			counts[l]++
		}
		var keys []string
		for k := range counts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s: %d", k, counts[k]))
		}
		res := strings.Join(parts, ", ")
		if res == "" {
			res = "nothing"
		}
		logf("group delivery %s -> %s", a, res)
		sb.WriteString("| " + a + " | " + res + " |\n")
	}
	sb.WriteString("\n")
	return sb.String()
}

func (p *n2probe) factHeaders(short string, logf func(string, ...any)) string {
	t := p.t
	f := p.device("hdr")
	name := short + "hdr"
	_, st, body := p.subscribe(name, f, map[string]any{"apis": []string{"alarms", "events", "managedobjects"}})
	require.True(t, st >= 200 && st < 300, "header subscription: %d %s", st, body)
	c, _ := p.connect(name, "c"+short+"hdr", 0)
	time.Sleep(5 * time.Second)

	step := func() { time.Sleep(3 * time.Second) }
	// alarm: create, update, delete
	p.do("POST", "/alarm/alarms", nil, map[string]any{"source": map[string]any{"id": f}, "type": "ci_n2_hdr_alarm", "text": "a", "severity": "MINOR", "time": nowStamp()})
	step()
	alarmID := ""
	if st, out := p.do("GET", "/alarm/alarms", url.Values{"source": {f}, "type": {"ci_n2_hdr_alarm"}}, nil); st == 200 {
		alarmID = gjson.Get(out, "alarms.0.id").String()
	}
	p.do("PUT", "/alarm/alarms/"+alarmID, nil, map[string]any{"status": "ACKNOWLEDGED"})
	step()
	p.do("DELETE", "/alarm/alarms", url.Values{"source": {f}, "type": {"ci_n2_hdr_alarm"}}, nil)
	step()
	// event: create, update, delete
	eid := p.must("POST", "/event/events", nil, map[string]any{"source": map[string]any{"id": f}, "type": "ci_n2_hdr_event", "text": "e", "time": nowStamp()}).Get("id").String()
	step()
	p.do("PUT", "/event/events/"+eid, nil, map[string]any{"text": "e2"})
	step()
	p.do("DELETE", "/event/events/"+eid, nil, nil)
	step()
	// managed object: update, then delete (a create is not seen by a subscription on a device)
	p.do("PUT", "/inventory/managedObjects/"+f, nil, map[string]any{"ci_n2_touch": 1})
	step()
	p.do("DELETE", "/inventory/managedObjects/"+f, nil, nil)
	time.Sleep(10 * time.Second)

	var sb strings.Builder
	sb.WriteString("### Fact 2: message header and payload\n\n")
	sb.WriteString("| # | Identifier (line 1) | Description (line 2) | Action (line 3) | payload |\n|---|---|---|---|---|\n")
	for i, m := range c.messages() {
		logf("header %d: ident=%q description=%q action=%q payload=%s", i+1, m.ident, m.desc, m.action, oneLine(m.payload))
		sb.WriteString(fmt.Sprintf("| %d | `%s` | `%s` | `%s` | `%s` |\n", i+1, cell(m.ident), cell(m.desc), cell(m.action), cell(m.payload)))
	}
	sb.WriteString("\n")
	return sb.String()
}

func (p *n2probe) factTypeFilter(short string, logf func(string, ...any)) string {
	t := p.t
	k := p.device("tf")
	forms := []string{
		"c8y_A",
		"'c8y_A'",
		"'c8y_A' or 'c8y_B'",
		"c8y_A or c8y_B",
		"'c8y_A' and 'c8y_B'",
		"'c8y_A' or 'c8y_B' or 'c8y_C'",
		"\"c8y_A\" or \"c8y_B\"",
		"c8y_*",
	}
	var sb strings.Builder
	sb.WriteString("### Fact 5: typeFilter forms\n\n| typeFilter | answer | body |\n|---|---|---|\n")
	for i, f := range forms {
		name := fmt.Sprintf("%stf%d", short, i)
		_, st, body := p.subscribe(name, k, map[string]any{"apis": []string{"alarms"}, "typeFilter": f})
		logf("typeFilter %q -> %d %s", f, st, oneLine(body))
		sb.WriteString(fmt.Sprintf("| `%s` | %d | `%s` |\n", cell(f), st, cell(body)))
	}
	// delivery with the quoted or form
	name := short + "tfd"
	_, st, body := p.subscribe(name, k, map[string]any{"apis": []string{"alarms"}, "typeFilter": "'c8y_A' or 'c8y_B'"})
	if st >= 200 && st < 300 {
		c, _ := p.connect(name, "c"+short+"tfd", 0)
		time.Sleep(5 * time.Second)
		for _, typ := range []string{"c8y_A", "c8y_B", "c8y_C"} {
			p.do("POST", "/alarm/alarms", nil, map[string]any{"source": map[string]any{"id": k}, "type": typ, "text": typ, "severity": "MINOR", "time": nowStamp()})
		}
		time.Sleep(15 * time.Second)
		var got []string
		for _, m := range c.messages() {
			got = append(got, gjson.Get(m.payload, "type").String()+"/"+m.action)
		}
		sort.Strings(got)
		logf("typeFilter 'c8y_A' or 'c8y_B' delivered: %v", got)
		sb.WriteString(fmt.Sprintf("\nDelivered with `'c8y_A' or 'c8y_B'` for alarms of the types c8y_A, c8y_B, c8y_C: `%s`\n", strings.Join(got, ", ")))
	} else {
		require.True(t, true)
		logf("typeFilter delivery subscription: %d %s", st, oneLine(body))
	}
	sb.WriteString("\n")
	return sb.String()
}

func (p *n2probe) factDeletedSubscription(short string, logf func(string, ...any)) string {
	t := p.t
	h := p.device("del")
	name := short + "del"
	id, st, body := p.subscribe(name, h, map[string]any{"apis": []string{"alarms"}})
	require.True(t, st >= 200 && st < 300, "deleted-subscription test: %d %s", st, body)
	tok, tst, tbody := p.token(name, 0)
	require.True(t, tst >= 200 && tst < 300, "token: %d %s", tst, tbody)
	c, dst, dbody := p.dial(tok, "c"+short+"del")
	require.NotNil(t, c, "dial: %d %s", dst, dbody)
	time.Sleep(5 * time.Second)
	p.do("POST", "/alarm/alarms", nil, map[string]any{"source": map[string]any{"id": h}, "type": "ci_n2_del", "text": "before", "severity": "MINOR", "time": nowStamp()})
	time.Sleep(8 * time.Second)
	before := len(c.messages())

	delAt := time.Now()
	dst2, dbody2 := p.do("DELETE", "/notification2/subscriptions/"+id, nil, nil)
	logf("delete subscription -> %d %s", dst2, oneLine(dbody2))
	var closedAfter string
	select {
	case <-c.done:
		closedAfter = time.Since(delAt).Round(100 * time.Millisecond).String()
	case <-time.After(90 * time.Second):
		closedAfter = "not closed within 90s"
	}
	closed, _, code, text, errText := c.closeInfo()
	logf("deleted subscription: closed=%v after=%s code=%d text=%q err=%q", closed, closedAfter, code, text, errText)
	// does it still deliver after the delete?
	p.do("POST", "/alarm/alarms", nil, map[string]any{"source": map[string]any{"id": h}, "type": "ci_n2_del", "text": "after", "severity": "MINOR", "time": nowStamp()})
	time.Sleep(8 * time.Second)
	after := len(c.messages())
	logf("messages before the delete: %d, after: %d", before, after)

	_, ust, ubody := p.dial(tok, "c"+short+"del2")
	logf("upgrade with the old token -> %d %s", ust, oneLine(ubody))
	_, nst, nbody := p.token(name, 0)
	logf("token request for the deleted name -> %d %s", nst, oneLine(nbody))

	// the first consumer is still connected (exclusive consumer), so close it and try again
	c.conn.Close()
	time.Sleep(5 * time.Second)
	_, ust2, ubody2 := p.dial(tok, "c"+short+"del3")
	logf("after closing the first consumer: upgrade with the old token -> %d %s", ust2, oneLine(ubody2))
	tok2, _, _ := p.token(name, 0)
	_, ust3, ubody3 := p.dial(tok2, "c"+short+"del4")
	logf("after closing the first consumer: upgrade with a new token for the deleted name -> %d %s", ust3, oneLine(ubody3))

	var sb strings.Builder
	sb.WriteString("### Fact 3: subscription deleted while a consumer is connected\n\n| what | observation |\n|---|---|\n")
	sb.WriteString(fmt.Sprintf("| delete request | %d `%s` |\n", dst2, cell(dbody2)))
	sb.WriteString(fmt.Sprintf("| socket closed | %v, after %s |\n", closed, closedAfter))
	sb.WriteString(fmt.Sprintf("| close code and text | %d `%s` (error `%s`) |\n", code, cell(text), cell(errText)))
	sb.WriteString(fmt.Sprintf("| messages before / after the delete | %d / %d |\n", before, after))
	sb.WriteString(fmt.Sprintf("| upgrade with the old token | %d `%s` |\n", ust, cell(ubody)))
	sb.WriteString(fmt.Sprintf("| token request for the deleted name | %d `%s` |\n", nst, cell(nbody)))
	sb.WriteString(fmt.Sprintf("| after closing the first consumer: upgrade with the old token | %d `%s` |\n", ust2, cell(ubody2)))
	sb.WriteString(fmt.Sprintf("| after closing the first consumer: upgrade with a new token for the deleted name | %d `%s` |\n\n", ust3, cell(ubody3)))
	return sb.String()
}

func (p *n2probe) factExpiredToken(short string, logf func(string, ...any)) string {
	t := p.t
	j := p.device("exp")
	name := short + "exp"
	_, st, body := p.subscribe(name, j, map[string]any{"apis": []string{"alarms"}})
	if st < 200 || st >= 300 {
		t.Errorf("expired-token test: subscription %d %s", st, body)
		return "### Fact 4\n\nsetup error\n\n"
	}
	tok, tst, tbody := p.token(name, 1)
	if tst < 200 || tst >= 300 {
		t.Errorf("expired-token test: token %d %s", tst, tbody)
		return "### Fact 4\n\nsetup error\n\n"
	}
	issued := time.Now()
	claims := jwtClaims(tok)
	logf("token with expiresInMinutes=1: claims %s", claims)
	c, dst, dbody := p.dial(tok, "c"+short+"exp")
	var openObs string
	if c == nil {
		openObs = fmt.Sprintf("first connect refused: %d %s", dst, oneLine(dbody))
	} else {
		select {
		case <-c.done:
		case <-time.After(time.Until(issued.Add(70 * time.Second))):
		}
		closed, after, code, text, errText := c.closeInfo()
		if closed {
			openObs = fmt.Sprintf("closed %s after the connect (%s after the token), code %d, text %q, err %q", after, c.closedAt.Sub(issued).Round(100*time.Millisecond), code, text, errText)
		} else {
			openObs = "still open 70s after the token was issued"
		}
	}
	logf("open socket at expiry: %s", openObs)
	if wait := time.Until(issued.Add(70 * time.Second)); wait > 0 {
		time.Sleep(wait)
	}
	_, ust, ubody := p.dial(tok, "c"+short+"exp2")
	logf("upgrade with the expired token -> %d %s", ust, oneLine(ubody))

	var sb strings.Builder
	sb.WriteString("### Fact 4: token with expiresInMinutes=1\n\n| what | observation |\n|---|---|\n")
	sb.WriteString(fmt.Sprintf("| claims | `%s` |\n", cell(claims)))
	sb.WriteString(fmt.Sprintf("| open socket at expiry | %s |\n", cell(openObs)))
	sb.WriteString(fmt.Sprintf("| upgrade 70s after issue | %d `%s` |\n\n", ust, cell(ubody)))
	return sb.String()
}
