package api_test

// TEMPORARY probe of round 10 (do not merge). It records platform facts and
// never fails on an observation, only on a setup error. See the step summary.

import (
	"context"
	"encoding/base64"
	"encoding/json"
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
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/agents"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/smartgroups"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type probeRecorder struct {
	mu   sync.Mutex
	reqs []string
}

func (r *probeRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/inventory/managedObjects") {
		r.mu.Lock()
		r.reqs = append(r.reqs, req.URL.RequestURI())
		r.mu.Unlock()
	}
	return http.DefaultTransport.RoundTrip(req)
}

func (r *probeRecorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.reqs
	r.reqs = nil
	return out
}

type probeMsg struct {
	At          time.Duration
	Identifier  string
	Description string
	Action      string
	Payload     string
}

type probeConsumer struct {
	name     string
	start    time.Time
	conn     *websocket.Conn
	mu       sync.Mutex
	msgs     []probeMsg
	closed   chan struct{}
	closeAt  time.Time
	closeTxt string
}

func (c *probeConsumer) messages() []probeMsg {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]probeMsg(nil), c.msgs...)
}

func (c *probeConsumer) closeInfo() (time.Time, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeAt, c.closeTxt
}

type probe struct {
	t      *testing.T
	ctx    context.Context
	client *api.Client
	rec    *probeRecorder
	mu     sync.Mutex
	out    strings.Builder
}

func (p *probe) sum(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	p.mu.Lock()
	p.out.WriteString(s + "\n")
	p.mu.Unlock()
	p.t.Log(s)
}

func probeTrunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(truncated)"
}

// call sends a request and returns the HTTP status and the body (of the error
// response when the request failed).
func (p *probe) call(method, path string, q url.Values, body any) (int, string) {
	res := p.client.Request(p.ctx, api.RequestOptions{Method: method, Path: path, Query: q, Body: body})
	if res.Err != nil {
		var pce *core.Error
		var ce core.Error
		switch {
		case errors.As(res.Err, &pce) && pce != nil:
			return pce.Code, pce.MessageRaw
		case errors.As(res.Err, &ce):
			return ce.Code, ce.MessageRaw
		}
		return 0, "ERR " + res.Err.Error()
	}
	return res.HTTPStatus, res.Data.String()
}

func (p *probe) create(path string, body any, cleanup string) string {
	status, resp := p.call("POST", path, nil, body)
	require.Truef(p.t, status == 200 || status == 201, "setup: POST %s failed: %d %s", path, status, resp)
	id := gjson.Get(resp, "id").String()
	require.NotEmpty(p.t, id, "setup: no id in the response of POST %s", path)
	if cleanup != "" {
		p.t.Cleanup(func() { p.call("DELETE", strings.ReplaceAll(cleanup, "{id}", id), nil, nil) })
	}
	return id
}

func (p *probe) wsURL(token, consumer string) string {
	u := *p.client.BaseURL()
	if u.Scheme == "http" {
		u.Scheme = "ws"
	} else {
		u.Scheme = "wss"
	}
	u.Path = "/notification2/consumer/"
	u.RawQuery = "token=" + token
	if consumer != "" {
		u.RawQuery += "&consumer=" + consumer
	}
	return u.String()
}

// dial connects a consumer. On a rejected upgrade the consumer is nil and the
// status and body of the answer are returned.
func (p *probe) dial(name, token, consumer string) (*probeConsumer, string) {
	d := websocket.Dialer{HandshakeTimeout: 30 * time.Second}
	conn, resp, err := d.Dial(p.wsURL(token, consumer), nil)
	if err != nil {
		if resp != nil {
			b, _ := io.ReadAll(resp.Body)
			return nil, fmt.Sprintf("HTTP %d %s body=%s ct=%q err=%v", resp.StatusCode, resp.Status, probeTrunc(string(b), 600), resp.Header.Get("Content-Type"), err)
		}
		return nil, "no response: " + err.Error()
	}
	c := &probeConsumer{name: name, start: time.Now(), conn: conn, closed: make(chan struct{})}
	go func() {
		defer close(c.closed)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				c.mu.Lock()
				c.closeAt = time.Now()
				var ce *websocket.CloseError
				if errors.As(err, &ce) {
					c.closeTxt = fmt.Sprintf("close code=%d text=%q", ce.Code, ce.Text)
				} else {
					c.closeTxt = "read error: " + err.Error()
				}
				c.mu.Unlock()
				return
			}
			parts := strings.SplitN(string(data), "\n", 4)
			m := probeMsg{At: time.Since(c.start)}
			if len(parts) > 0 {
				m.Identifier = parts[0]
			}
			if len(parts) > 1 {
				m.Description = parts[1]
			}
			if len(parts) > 2 {
				m.Action = parts[2]
			}
			if len(parts) > 3 {
				m.Payload = parts[3]
			}
			if len(parts) == 1 {
				m.Payload = string(data)
			}
			c.mu.Lock()
			c.msgs = append(c.msgs, m)
			c.mu.Unlock()
			if m.Identifier != "" {
				_ = conn.WriteMessage(websocket.TextMessage, []byte(m.Identifier))
			}
		}
	}()
	p.t.Cleanup(func() { conn.Close() })
	return c, ""
}

func (p *probe) subscribe(body map[string]any) (id string, status int, resp string) {
	status, resp = p.call("POST", "/notification2/subscriptions", nil, body)
	id = gjson.Get(resp, "id").String()
	if id != "" {
		p.t.Cleanup(func() { p.call("DELETE", "/notification2/subscriptions/"+id, nil, nil) })
	}
	return
}

func (p *probe) token(subscription, subscriber string, expiresInMinutes int) (token string, status int, resp string) {
	body := map[string]any{"subscription": subscription, "subscriber": subscriber}
	if expiresInMinutes > 0 {
		body["expiresInMinutes"] = expiresInMinutes
	}
	status, resp = p.call("POST", "/notification2/token", nil, body)
	token = gjson.Get(resp, "token").String()
	return
}

func tokenClaims(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "not a jwt"
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "bad payload: " + err.Error()
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	iat, _ := m["iat"].(float64)
	exp, _ := m["exp"].(float64)
	return fmt.Sprintf("claims=%s exp-iat=%.0fs", string(raw), exp-iat)
}

func TestLive_ProbeR10(t *testing.T) {
	testcore.SkipOffline(t, "probe of the platform behavior, live only")
	t.Setenv("C8Y_TOKEN", "")
	rec := &probeRecorder{}
	opts := api.ClientOptions{
		BaseURL:   authentication.HostFromEnvironment(),
		Auth:      authentication.FromEnvironment(),
		Retry:     &api.RetryOptions{Count: 1},
		Transport: rec,
	}
	opts.Auth.AuthType = []authentication.AuthType{authentication.AuthTypeBasic}
	client, err := api.NewClient(opts)
	require.NoError(t, err)
	p := &probe{t: t, ctx: context.Background(), client: client, rec: rec}
	t.Cleanup(func() { testcore.StepSummary(t, p.out.String()) })

	suffix := strings.ToLower(testingutils.RandomString(8))
	prefix := "ci_probe_" + suffix
	typ := "ci_probe_" + suffix
	p.sum("# Probe r10 (%s)\n", time.Now().UTC().Format(time.RFC3339))

	// ---- objects
	delMO := "/inventory/managedObjects/{id}?cascade=true"
	groupID := p.create("/inventory/managedObjects", map[string]any{"name": prefix + "_G", "type": "c8y_DeviceGroup", "c8y_IsDeviceGroup": map[string]any{}}, delMO)
	d1 := p.create("/inventory/managedObjects", map[string]any{"name": prefix + "_d1", "type": "ci_probe_dev", "c8y_IsDevice": map[string]any{}}, delMO)
	d2 := p.create("/inventory/managedObjects", map[string]any{"name": prefix + "_d2", "type": "ci_probe_dev", "c8y_IsDevice": map[string]any{}}, delMO)
	st, rs := p.call("POST", "/inventory/managedObjects/"+groupID+"/childAssets", nil, map[string]any{"managedObject": map[string]any{"id": d1}})
	require.Truef(t, st == 200 || st == 201, "setup: add d1 to G: %d %s", st, rs)
	st, rs = p.call("POST", "/inventory/managedObjects/"+d1+"/childDevices", nil, map[string]any{"managedObject": map[string]any{"id": d2}})
	require.Truef(t, st == 200 || st == 201, "setup: add d2 below d1: %d %s", st, rs)
	sg1 := p.create("/inventory/managedObjects", map[string]any{"name": prefix + "_SG1", "type": "c8y_DeviceSubgroup", "c8y_IsDeviceGroup": map[string]any{}}, delMO)
	sg2 := p.create("/inventory/managedObjects", map[string]any{"name": prefix + "_SG2", "type": "c8y_DeviceSubgroup"}, delMO)
	for _, sg := range []string{sg1, sg2} {
		st, rs := p.call("POST", "/inventory/managedObjects/"+groupID+"/childAssets", nil, map[string]any{"managedObject": map[string]any{"id": sg}})
		require.Truef(t, st == 200 || st == 201, "setup: add subgroup to G: %d %s", st, rs)
	}
	labels := map[string]string{groupID: "G", d1: "d1", d2: "d2", sg1: "SG1", sg2: "SG2"}

	// the SDK creates of the other kinds, so the probe sees what the SDK writes
	var agentID, smartID, profileID string
	if r := client.Agents.Create(p.ctx, agents.CreateOptions{Body: map[string]any{"name": prefix + "_agent"}}); r.Err == nil {
		agentID = r.Data.ID()
		labels[agentID] = "agent"
		t.Cleanup(func() { p.call("DELETE", strings.ReplaceAll(delMO, "{id}", agentID), nil, nil) })
	} else {
		t.Logf("setup (not fatal): agent create: %v", r.Err)
	}
	if r := client.SmartGroups.Create(p.ctx, smartgroups.CreateOptions{Body: map[string]any{"name": prefix + "_smart", "c8y_DeviceQueryString": "$filter=(has(c8y_IsDevice))"}}); r.Err == nil {
		smartID = r.Data.ID()
		labels[smartID] = "smart"
		t.Cleanup(func() { p.call("DELETE", strings.ReplaceAll(delMO, "{id}", smartID), nil, nil) })
	} else {
		t.Logf("setup (not fatal): smart group create: %v", r.Err)
	}
	if r := client.DeviceProfiles.Create(p.ctx, deviceprofiles.CreateOptions{Body: map[string]any{"name": prefix + "_profile"}}); r.Err == nil {
		profileID = r.Data.ID()
		labels[profileID] = "profile"
		t.Cleanup(func() { p.call("DELETE", strings.ReplaceAll(delMO, "{id}", profileID), nil, nil) })
	} else {
		t.Logf("setup (not fatal): device profile create: %v", r.Err)
	}
	p.sum("Objects: G=%s d1=%s (child asset of G) d2=%s (child device of d1) SG1=%s (subgroup with c8y_IsDeviceGroup) SG2=%s (subgroup without it) agent=%s smart=%s profile=%s\n", groupID, d1, d2, sg1, sg2, agentID, smartID, profileID)

	// start the token-expiry probe early: it takes about two minutes
	type expiryResult struct{ lines []string }
	expiryDone := make(chan expiryResult, 1)
	var expiredToken, tamperedToken string
	{
		subName := "ciprobe" + suffix + "x"
		_, st, rs := p.subscribe(map[string]any{"context": "mo", "subscription": subName, "source": map[string]any{"id": d1}, "subscriptionFilter": map[string]any{"apis": []string{"alarms"}}})
		var lines []string
		lines = append(lines, fmt.Sprintf("create subscription %s: HTTP %d %s", subName, st, probeTrunc(rs, 300)))
		tok, tst, trs := p.token(subName, "ciprobex", 1)
		created := time.Now()
		lines = append(lines, fmt.Sprintf("create token expiresInMinutes=1: HTTP %d, %s", tst, tokenClaims(tok)))
		if tok == "" {
			lines = append(lines, "token response: "+probeTrunc(trs, 300))
		}
		expiredToken = tok
		if tok != "" {
			tamperedToken = tok[:len(tok)-1] + map[bool]string{true: "A", false: "B"}[tok[len(tok)-1] != 'A']
		}
		go func() {
			var a *probeConsumer
			if tok != "" {
				var rej string
				a, rej = p.dial("expiry-A", tok, "")
				if a == nil {
					lines = append(lines, "consumer A connect at t+0: REJECTED "+rej)
				} else {
					lines = append(lines, "consumer A connect at t+0: connected")
				}
				time.Sleep(time.Until(created.Add(70 * time.Second)))
				bb, rej2 := p.dial("expiry-B", tok, "")
				if bb == nil {
					lines = append(lines, fmt.Sprintf("consumer B connect at t+%.0fs: REJECTED %s", time.Since(created).Seconds(), rej2))
				} else {
					lines = append(lines, fmt.Sprintf("consumer B connect at t+%.0fs: connected (not rejected)", time.Since(created).Seconds()))
				}
				if a != nil {
					select {
					case <-a.closed:
					case <-time.After(60 * time.Second):
					}
					at, txt := a.closeInfo()
					if at.IsZero() {
						lines = append(lines, fmt.Sprintf("consumer A (connected at t+0) still open at t+%.0fs", time.Since(created).Seconds()))
					} else {
						lines = append(lines, fmt.Sprintf("consumer A closed at t+%.0fs: %s", at.Sub(created).Seconds(), txt))
					}
				}
			}
			expiryDone <- expiryResult{lines}
		}()
	}

	p.diagnose()
	t.Run("a_group_listing_scope", func(t *testing.T) { p.probeGroupScope(prefix, labels, groupID, sg1, sg2) })
	t.Run("d_series_shape", func(t *testing.T) { p.probeSeries(prefix) })
	t.Run("b_group_subscription", func(t *testing.T) { p.probeGroupSubscription(suffix, typ, groupID, d1, d2, labels) })
	t.Run("c_deleted_subscription", func(t *testing.T) { p.probeDeletedSubscription(suffix, d1) })

	// e: rejected first connects
	p.sum("\n## (e) First connect rejection\n")
	for _, c := range []struct{ name, tok string }{
		{"not a token (invalidtoken)", "invalidtoken"},
		{"three parts, not a jwt (aaa.bbb.ccc)", "aaa.bbb.ccc"},
		{"empty token", ""},
		{"valid token with a changed signature", tamperedToken},
	} {
		_, rej := p.dial("e", c.tok, "")
		p.sum("- %s: %s", c.name, rej)
	}

	res := <-expiryDone
	p.sum("\n## (c2) Token with expiresInMinutes=1\n")
	for _, l := range res.lines {
		p.sum("- %s", l)
	}
	if expiredToken != "" {
		_, rej := p.dial("e-expired", expiredToken, "")
		p.sum("- (e) first connect with the expired token (after the test above): %s", rej)
	}
}

func (p *probe) totalOf(q url.Values) string {
	qq := url.Values{}
	for k, v := range q {
		qq[k] = append([]string(nil), v...)
	}
	qq.Set("pageSize", "1")
	qq.Set("withTotalElements", "true")
	st, body := p.call("GET", "/inventory/managedObjects", qq, nil)
	if st != 200 {
		return fmt.Sprintf("HTTP %d %s", st, probeTrunc(body, 200))
	}
	return gjson.Get(body, "statistics.totalElements").String()
}

func (p *probe) names(q string, labels map[string]string, prefix string) string {
	filter := "(name eq '" + prefix + "*')"
	if q != "" {
		filter = "(" + q + " and name eq '" + prefix + "*')"
	}
	st, body := p.call("GET", "/inventory/managedObjects", url.Values{"query": {"$filter=" + filter}, "pageSize": {"100"}, "withChildren": {"false"}}, nil)
	if st != 200 {
		return fmt.Sprintf("HTTP %d %s", st, probeTrunc(body, 200))
	}
	var got []string
	for _, mo := range gjson.Get(body, "managedObjects").Array() {
		if l, ok := labels[mo.Get("id").String()]; ok {
			got = append(got, l)
		}
	}
	sort.Strings(got)
	return "{" + strings.Join(got, ",") + "}"
}

func probeClassify(doc gjson.Result) string {
	var k []string
	if doc.Get("c8y_IsDeviceGroup").Exists() {
		k = append(k, "group")
	}
	if doc.Get("com_cumulocity_model_Agent").Exists() {
		k = append(k, "agent")
	}
	if doc.Get("c8y_IsDevice").Exists() {
		k = append(k, "device")
	}
	if doc.Get("type").String() == "c8y_DynamicGroup" {
		k = append(k, "smartgroup")
	}
	if doc.Get("type").String() == "c8y_Profile" {
		k = append(k, "profile")
	}
	if len(k) == 0 {
		return "other"
	}
	return strings.Join(k, "+")
}

func (p *probe) probeGroupScope(prefix string, labels map[string]string, groupID, sg1, sg2 string) {
	p.sum("\n## (a) Typed list scope with empty options\n")

	// wait for the index: every object of the probe is found by the name prefix
	for i := 0; i < 25; i++ {
		if got := p.names("", labels, prefix); strings.Count(got, ",") >= len(labels)-1 {
			break
		}
		time.Sleep(2 * time.Second)
	}
	p.sum("Probe objects found by the name prefix: %s of %d created", p.names("", labels, prefix), len(labels))

	for _, id := range []string{groupID, sg1, sg2} {
		_, body := p.call("GET", "/inventory/managedObjects/"+id, url.Values{"withChildren": {"false"}}, nil)
		doc := gjson.Parse(body)
		p.sum("- %s: type=%s has c8y_IsDeviceGroup=%v keys=%s", labels[id], doc.Get("type").String(), doc.Get("c8y_IsDeviceGroup").Exists(), probeTrunc(body, 400))
	}

	allTotal := p.totalOf(url.Values{})
	p.sum("\nTotal of GET /inventory/managedObjects with no filter: %s\n", allTotal)
	p.sum("| scope | matches of the probe objects |\n|---|---|")
	for _, s := range []struct{ n, q string }{
		{"(no scope)", ""},
		{"has(c8y_IsDeviceGroup)", "has(c8y_IsDeviceGroup)"},
		{"type eq 'c8y_DeviceGroup'", "type eq 'c8y_DeviceGroup'"},
		{"type eq 'c8y_DeviceSubgroup'", "type eq 'c8y_DeviceSubgroup'"},
		{"has(com_cumulocity_model_Agent)", "has(com_cumulocity_model_Agent)"},
		{"type eq 'c8y_DynamicGroup'", "type eq 'c8y_DynamicGroup'"},
		{"type eq 'c8y_Profile'", "type eq 'c8y_Profile'"},
		{"has(c8y_IsDevice)", "has(c8y_IsDevice)"},
	} {
		p.sum("| %s | %s |", s.n, p.names(s.q, labels, prefix))
	}

	collect := func(name string, first func() (string, []gjson.Result, error), all func() ([]gjson.Result, error)) ([]string, []gjson.Result, string) {
		rec := p.rec
		rec.take()
		_, page, err := first()
		firstReqs := rec.take()
		var errs string
		if err != nil {
			errs = "List error: " + err.Error()
		}
		items, err2 := all()
		allReqs := rec.take()
		if err2 != nil {
			errs += " ListAll error: " + err2.Error()
		}
		return append(append([]string{"List:"}, firstReqs...), append([]string{"ListAll:"}, allReqs...)...), append(page, items...), errs
	}
	cap250 := func(it func(yield func(gjson.Result, error) bool)) ([]gjson.Result, error) {
		var out []gjson.Result
		var rerr error
		it(func(r gjson.Result, err error) bool {
			if err != nil {
				rerr = err
				return false
			}
			out = append(out, r)
			return len(out) < 250
		})
		return out, rerr
	}

	type probeSvc struct {
		name   string
		reqs   []string
		items  []gjson.Result
		errs   string
		scoped []struct {
			n string
			q url.Values
		}
	}
	var svcs []probeSvc

	{ // device groups
		reqs, items, errs := collect("devicegroups",
			func() (string, []gjson.Result, error) {
				r := p.client.DeviceGroups.List(p.ctx, devicegroups.ListOptions{})
				return "", gjson.GetBytes(r.Response, "managedObjects").Array(), r.Err
			},
			func() ([]gjson.Result, error) {
				return cap250(func(y func(gjson.Result, error) bool) {
					for it, err := range p.client.DeviceGroups.ListAll(p.ctx, devicegroups.ListOptions{}).Items() {
						if !y(gjson.ParseBytes(it.Bytes()), err) {
							return
						}
					}
				})
			})
		svcs = append(svcs, probeSvc{name: "DeviceGroups", reqs: reqs, items: items, errs: errs, scoped: []struct {
			n string
			q url.Values
		}{
			{"query=has(c8y_IsDeviceGroup)", url.Values{"query": {"has(c8y_IsDeviceGroup)"}}},
			{"query=" + devicegroups.ScopeToGroups(""), url.Values{"query": {devicegroups.ScopeToGroups("")}}},
			{"q=" + devicegroups.ScopeToGroups(""), url.Values{"q": {devicegroups.ScopeToGroups("")}}},
			{"fragmentType=c8y_IsDeviceGroup", url.Values{"fragmentType": {"c8y_IsDeviceGroup"}}},
			{"type=c8y_DeviceGroup", url.Values{"type": {"c8y_DeviceGroup"}}},
			{"type=c8y_DeviceSubgroup", url.Values{"type": {"c8y_DeviceSubgroup"}}},
		}})
	}
	{ // agents
		reqs, items, errs := collect("agents",
			func() (string, []gjson.Result, error) {
				r := p.client.Agents.List(p.ctx, agents.ListOptions{})
				return "", gjson.GetBytes(r.Response, "managedObjects").Array(), r.Err
			},
			func() ([]gjson.Result, error) {
				return cap250(func(y func(gjson.Result, error) bool) {
					for it, err := range p.client.Agents.ListAll(p.ctx, agents.ListOptions{}).Items() {
						if !y(gjson.ParseBytes(it.Bytes()), err) {
							return
						}
					}
				})
			})
		svcs = append(svcs, probeSvc{name: "Agents", reqs: reqs, items: items, errs: errs, scoped: []struct {
			n string
			q url.Values
		}{
			{"fragmentType=com_cumulocity_model_Agent", url.Values{"fragmentType": {"com_cumulocity_model_Agent"}}},
			{"query=" + agents.ScopeToAgents(""), url.Values{"query": {agents.ScopeToAgents("")}}},
			{"q=" + agents.ScopeToAgents(""), url.Values{"q": {agents.ScopeToAgents("")}}},
		}})
	}
	{ // smart groups
		reqs, items, errs := collect("smartgroups",
			func() (string, []gjson.Result, error) {
				r := p.client.SmartGroups.List(p.ctx, smartgroups.ListOptions{})
				return "", gjson.GetBytes(r.Response, "managedObjects").Array(), r.Err
			},
			func() ([]gjson.Result, error) {
				return cap250(func(y func(gjson.Result, error) bool) {
					for it, err := range p.client.SmartGroups.ListAll(p.ctx, smartgroups.ListOptions{}).Items() {
						if !y(gjson.ParseBytes(it.Bytes()), err) {
							return
						}
					}
				})
			})
		svcs = append(svcs, probeSvc{name: "SmartGroups", reqs: reqs, items: items, errs: errs, scoped: []struct {
			n string
			q url.Values
		}{
			{"type=c8y_DynamicGroup", url.Values{"type": {"c8y_DynamicGroup"}}},
			{"query=" + smartgroups.ScopeToSmartGroups(""), url.Values{"query": {smartgroups.ScopeToSmartGroups("")}}},
			{"q=" + smartgroups.ScopeToSmartGroups(""), url.Values{"q": {smartgroups.ScopeToSmartGroups("")}}},
		}})
	}
	{ // device profiles
		reqs, items, errs := collect("deviceprofiles",
			func() (string, []gjson.Result, error) {
				r := p.client.DeviceProfiles.List(p.ctx, deviceprofiles.ListOptions{})
				return "", gjson.GetBytes(r.Response, "managedObjects").Array(), r.Err
			},
			func() ([]gjson.Result, error) {
				return cap250(func(y func(gjson.Result, error) bool) {
					for it, err := range p.client.DeviceProfiles.ListAll(p.ctx, deviceprofiles.ListOptions{}).Items() {
						if !y(gjson.ParseBytes(it.Bytes()), err) {
							return
						}
					}
				})
			})
		svcs = append(svcs, probeSvc{name: "DeviceProfiles", reqs: reqs, items: items, errs: errs, scoped: []struct {
			n string
			q url.Values
		}{
			{"type=c8y_Profile", url.Values{"type": {"c8y_Profile"}}},
			{"query=" + deviceprofiles.ScopeToDeviceProfiles(""), url.Values{"query": {deviceprofiles.ScopeToDeviceProfiles("")}}},
			{"q=" + deviceprofiles.ScopeToDeviceProfiles(""), url.Values{"q": {deviceprofiles.ScopeToDeviceProfiles("")}}},
		}})
	}

	for _, s := range svcs {
		p.sum("\n### %s with empty options\n", s.name)
		p.sum("Requests the SDK sent (GET /inventory/managedObjects):")
		for _, r := range s.reqs {
			p.sum("- `%s`", r)
		}
		if s.errs != "" {
			p.sum("- errors: %s", s.errs)
		}
		counts := map[string]int{}
		types := map[string]int{}
		for _, it := range s.items {
			counts[probeClassify(it)]++
			types[it.Get("type").String()]++
		}
		p.sum("Composition of the %d items returned (List first page plus up to 250 of ListAll): %v", len(s.items), counts)
		p.sum("Types: %v", types)
		// total of the first SDK request (parse its query)
		if len(s.reqs) > 1 {
			if u, err := url.Parse(s.reqs[1]); err == nil {
				q := u.Query()
				p.sum("Total elements of the first SDK request (query %v): %s (no filter at all: %s)", q, p.totalOf(q), allTotal)
			}
		}
		for _, v := range s.scoped {
			p.sum("Total elements with %s: %s", v.n, p.totalOf(v.q))
		}
	}
}

func (p *probe) probeSeries(prefix string) {
	t := p.t
	p.sum("\n## (d) Series shape\n")
	dev := p.create("/inventory/managedObjects", map[string]any{"name": prefix + "_series", "type": "ci_probe_dev", "c8y_IsDevice": map[string]any{}}, "/inventory/managedObjects/{id}?cascade=true")
	base := time.Now().UTC().Truncate(time.Minute).Add(-6 * time.Minute)
	for i := 0; i < 5; i++ {
		p.create("/measurement/measurements", map[string]any{
			"source":          map[string]any{"id": dev},
			"type":            "c8y_Temperature",
			"time":            base.Add(time.Duration(i)*time.Minute + 20*time.Second).Format("2006-01-02T15:04:05.000Z07:00"),
			"c8y_Temperature": map[string]any{"T": map[string]any{"value": 20 + i, "unit": "C"}},
		}, "")
	}
	require.Eventually(t, func() bool {
		_, body := p.call("GET", "/measurement/measurements", url.Values{"source": {dev}, "pageSize": {"10"}}, nil)
		return len(gjson.Get(body, "measurements").Array()) == 5
	}, 60*time.Second, 2*time.Second, "setup: the 5 measurements must be readable")

	from := base.Add(-time.Minute).Format("2006-01-02T15:04:05.000Z07:00")
	to := time.Now().UTC().Add(time.Minute).Format("2006-01-02T15:04:05.000Z07:00")
	p.sum("Device %s, measurements at %s + 20s + n minutes (n=0..4), values 20..24 (unit C). dateFrom=%s dateTo=%s\n", dev, base.Format(time.RFC3339), from, to)
	for _, v := range []struct {
		n string
		q url.Values
	}{
		{"no aggregation", url.Values{}},
		{"aggregationType=MINUTELY", url.Values{"aggregationType": {"MINUTELY"}}},
		{"aggregationInterval=1m", url.Values{"aggregationInterval": {"1m"}}},
		{"aggregationInterval=60s", url.Values{"aggregationInterval": {"60s"}}},
		{"aggregationInterval=MINUTELY", url.Values{"aggregationInterval": {"MINUTELY"}}},
		{"aggregationInterval=5m", url.Values{"aggregationInterval": {"5m"}}},
		{"aggregationInterval=1h", url.Values{"aggregationInterval": {"1h"}}},
		{"aggregationInterval=bogus", url.Values{"aggregationInterval": {"bogus"}}},
		{"aggregationType=bogus", url.Values{"aggregationType": {"bogus"}}},
		{"aggregationType=HOURLY and aggregationInterval=1m", url.Values{"aggregationType": {"HOURLY"}, "aggregationInterval": {"1m"}}},
		{"aggregationType=MINUTELY and aggregationFunction=avg", url.Values{"aggregationType": {"MINUTELY"}, "aggregationFunction": {"avg"}}},
		{"revert=true, no aggregation", url.Values{"revert": {"true"}}},
	} {
		q := url.Values{"source": {dev}, "dateFrom": {from}, "dateTo": {to}, "series": {"c8y_Temperature.T"}}
		for k, vv := range v.q {
			q[k] = vv
		}
		st, body := p.call("GET", "/measurement/measurements/series", q, nil)
		p.sum("**%s**: HTTP %d\n```json\n%s\n```\n", v.n, st, probeTrunc(body, 2500))
	}
}

func (p *probe) probeGroupSubscription(suffix, typ, groupID, d1, d2 string, labels map[string]string) {
	t := p.t
	p.sum("\n## (b) Notification 2.0 subscription on a group\n")
	type sub struct {
		label string
		name  string
		body  map[string]any
		c     *probeConsumer
	}
	mk := func(label, tag string, body map[string]any) *sub {
		s := &sub{label: label, name: "ciprobe" + suffix + tag, body: body}
		body["subscription"] = s.name
		id, st, rs := p.subscribe(body)
		p.sum("- create %s: HTTP %d id=%s body=%s", label, st, id, probeTrunc(rs, 400))
		if id == "" {
			return s
		}
		tok, tst, trs := p.token(s.name, "ciprobe"+tag, 0)
		if tok == "" {
			p.sum("  - token: HTTP %d %s", tst, probeTrunc(trs, 300))
			return s
		}
		c, rej := p.dial(label, tok, "")
		if c == nil {
			p.sum("  - connect rejected: %s", rej)
			return s
		}
		s.c = c
		return s
	}
	subs := []*sub{
		mk("mo G alarms,events,managedobjects", "a", map[string]any{"context": "mo", "source": map[string]any{"id": groupID}, "subscriptionFilter": map[string]any{"apis": []string{"alarms", "events", "managedobjects"}}}),
		mk("mo G alarmsWithChildren,eventsWithChildren", "b", map[string]any{"context": "mo", "source": map[string]any{"id": groupID}, "subscriptionFilter": map[string]any{"apis": []string{"alarmsWithChildren", "eventsWithChildren"}}}),
		mk("tenant alarms,events typeFilter="+typ, "t", map[string]any{"context": "tenant", "subscriptionFilter": map[string]any{"apis": []string{"alarms", "events"}, "typeFilter": typ}}),
	}
	// does the tenant context take a source?
	{
		_, st, rs := p.subscribe(map[string]any{"context": "tenant", "subscription": "ciprobe" + suffix + "s", "source": map[string]any{"id": d1}, "subscriptionFilter": map[string]any{"apis": []string{"alarms"}}})
		p.sum("- tenant context with a source id: HTTP %d %s", st, probeTrunc(rs, 400))
	}
	time.Sleep(5 * time.Second)

	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
	type action struct {
		label  string
		method string
		path   string
		body   map[string]any
	}
	src := func(id string) map[string]any { return map[string]any{"id": id} }
	actions := []action{
		{"alarm on d1", "POST", "/alarm/alarms", map[string]any{"source": src(d1), "type": typ, "text": "alarm d1", "severity": "MINOR", "time": now}},
		{"event on d1", "POST", "/event/events", map[string]any{"source": src(d1), "type": typ, "text": "event d1", "time": now}},
		{"alarm on G", "POST", "/alarm/alarms", map[string]any{"source": src(groupID), "type": typ, "text": "alarm G", "severity": "MINOR", "time": now}},
		{"event on G", "POST", "/event/events", map[string]any{"source": src(groupID), "type": typ, "text": "event G", "time": now}},
		{"update G", "PUT", "/inventory/managedObjects/" + groupID, map[string]any{"ci_probe_note": "updated"}},
		{"alarm on d2 (child device of d1)", "POST", "/alarm/alarms", map[string]any{"source": src(d2), "type": typ, "text": "alarm d2", "severity": "MINOR", "time": now}},
		{"event on d2 (child device of d1)", "POST", "/event/events", map[string]any{"source": src(d2), "type": typ, "text": "event d2", "time": now}},
		{"update d1", "PUT", "/inventory/managedObjects/" + d1, map[string]any{"ci_probe_note": "updated"}},
	}
	t0 := time.Now()
	p.sum("\nActions (offset from the first action):")
	for _, a := range actions {
		st, rs := p.call(a.method, a.path, nil, a.body)
		p.sum("- t+%.1fs %s: HTTP %d %s", time.Since(t0).Seconds(), a.label, st, probeTrunc(rs, 80))
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(20 * time.Second)

	replace := func(s string) string {
		for id, l := range labels {
			s = strings.ReplaceAll(s, `"id":"`+id+`"`, `"id":"<`+l+`>"`)
			s = strings.ReplaceAll(s, "/"+id, "/<"+l+">")
		}
		return s
	}
	for _, s := range subs {
		if s.c == nil {
			p.sum("\n### %s: no consumer", s.label)
			continue
		}
		msgs := s.c.messages()
		p.sum("\n### %s: %d messages within %.0fs of the first action", s.label, len(msgs), time.Since(t0).Seconds())
		if len(msgs) == 0 {
			p.sum("(none)")
		}
		for _, m := range msgs {
			p.sum("- t+%.1fs Identifier=%q Description=%q Action=%q Payload=`%s`", m.At.Seconds(), m.Identifier, m.Description, m.Action, replace(probeTrunc(strings.ReplaceAll(m.Payload, "\n", " "), 500)))
		}
		if at, txt := s.c.closeInfo(); !at.IsZero() {
			p.sum("- consumer closed: %s", txt)
		}
	}
	_ = t
}

func (p *probe) probeDeletedSubscription(suffix, d1 string) {
	p.sum("\n## (c) Deleted subscription with a connected consumer\n")
	name := "ciprobe" + suffix + "c"
	id, st, rs := p.subscribe(map[string]any{"context": "mo", "subscription": name, "source": map[string]any{"id": d1}, "subscriptionFilter": map[string]any{"apis": []string{"alarms"}}})
	p.sum("- create subscription: HTTP %d id=%s %s", st, id, probeTrunc(rs, 300))
	if id == "" {
		p.sum("- skipped: no subscription")
		return
	}
	tok, tst, trs := p.token(name, "ciprobec", 0)
	if tok == "" {
		p.sum("- skipped: token HTTP %d %s", tst, trs)
		return
	}
	c, rej := p.dial("c", tok, "")
	if c == nil {
		p.sum("- skipped: connect: %s", rej)
		return
	}
	time.Sleep(3 * time.Second)
	delAt := time.Now()
	dst, drs := p.call("DELETE", "/notification2/subscriptions/"+id, nil, nil)
	p.sum("- DELETE subscription: HTTP %d %s", dst, probeTrunc(drs, 200))
	select {
	case <-c.closed:
		at, txt := c.closeInfo()
		p.sum("- websocket closed %.1fs after the DELETE answered: %s", at.Sub(delAt).Seconds(), txt)
	case <-time.After(60 * time.Second):
		p.sum("- websocket NOT closed within 60s after the DELETE")
	}
	_, rej2 := p.dial("c-old", tok, "")
	if rej2 == "" {
		p.sum("- new connect with the old token: connected (not rejected)")
	} else {
		p.sum("- new connect with the old token: %s", rej2)
	}
	gst, grs := p.call("GET", "/notification2/subscriptions/"+id, nil, nil)
	p.sum("- GET the deleted subscription: HTTP %d %s", gst, probeTrunc(grs, 200))
	_, tst2, trs2 := p.token(name, "ciprobec", 0)
	p.sum("- create a token for the deleted subscription name: HTTP %d %s", tst2, probeTrunc(trs2, 300))
}

// diagnose records what the user may do with Notification 2.0.
func (p *probe) diagnose() {
	p.sum("\n## Diagnostics\n")
	st, body := p.call("GET", "/user/currentUser", nil, nil)
	var roles []string
	for _, r := range gjson.Get(body, "effectiveRoles").Array() {
		roles = append(roles, r.Get("id").String())
	}
	sort.Strings(roles)
	p.sum("- current user HTTP %d: userName=%s roles=%v", st, gjson.Get(body, "userName").String(), roles)
	st, body = p.call("GET", "/notification2/subscriptions", url.Values{"pageSize": {"1"}}, nil)
	p.sum("- GET /notification2/subscriptions: HTTP %d %s", st, probeTrunc(body, 300))
	st, body = p.call("POST", "/notification2/token", nil, map[string]any{"subscription": "ciprobedoesnotexist", "subscriber": "ciprobe"})
	p.sum("- POST /notification2/token for an unknown subscription: HTTP %d %s", st, probeTrunc(body, 300))
	st, body = p.call("GET", "/tenant/currentTenant", nil, nil)
	p.sum("- GET /tenant/currentTenant: HTTP %d", st)
}
