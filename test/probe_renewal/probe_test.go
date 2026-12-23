// Package proberenewal is a throwaway probe, never merge. It only reads. It
// prints header names, cookie names, claim names, status codes and timeouts.
// It never prints a token, cookie value, user name, tenant name or host.
package proberenewal

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

var (
	base, tenant string
	start        = time.Now()
	logins       int
	client       = &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

func fact(format string, args ...any) {
	fmt.Printf("FACT [%6.1fs] %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, args...))
}

type result struct {
	status  int
	header  http.Header
	cookies []*http.Cookie
	body    map[string]any
}

// do never prints an error text: it can contain the host
func do(method, path string, form url.Values, set func(*http.Request)) result {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, base+path, body)
	if err != nil {
		fact("request could not be built")
		return result{}
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if set != nil {
		set(req)
	}
	resp, err := client.Do(req)
	if err != nil {
		fact("transport error (%T)", err)
		return result{}
	}
	defer resp.Body.Close()
	r := result{status: resp.StatusCode, header: resp.Header, cookies: resp.Cookies()}
	_ = json.NewDecoder(resp.Body).Decode(&r.body)
	return r
}

func claims(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil
	}
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

func keys[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func num(m map[string]any, k string) int64 {
	f, _ := m[k].(float64)
	return int64(f)
}

// describe prints the names, and where a new token is, without its value
func describe(label string, r result, sent string) {
	names := []string{}
	for _, c := range r.cookies {
		names = append(names, c.Name)
	}
	fact("%s: status=%d headers=%v cookies=%v", label, r.status, keys(r.header), names)
	for name, values := range r.header {
		for _, v := range values {
			if name != "Set-Cookie" && strings.Contains(v, "eyJ") {
				fact("%s: header %q holds a JWT, same as sent=%v", label, name, sent != "" && strings.Contains(v, sent))
			}
		}
	}
	for _, c := range r.cookies {
		if strings.HasPrefix(c.Value, "eyJ") {
			n := claims(c.Value)
			fact("%s: cookie %q holds a JWT, same as sent=%v claims=%v iat-ago=%ds exp-in=%ds", label, c.Name, c.Value == sent,
				keys(n), time.Now().Unix()-num(n, "iat"), num(n, "exp")-time.Now().Unix())
		}
	}
}

func bearer(token string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func get(label, path, token string) result {
	r := do(http.MethodGet, path, nil, bearer(token))
	describe(label, r, token)
	return r
}

func login(label, user, password string) string {
	if logins >= 3 {
		fact("login limit of the probe reached")
		return ""
	}
	logins++
	r := do(http.MethodPost, "/tenant/oauth/token?tenant_id="+url.QueryEscape(tenant),
		url.Values{"grant_type": {"PASSWORD"}, "username": {user}, "password": {password}}, nil)
	describe(label, r, "")
	token, _ := r.body["access_token"].(string)
	c := claims(token)
	fact("%s: body=%v claims=%v lifetime(exp-iat)=%ds exp-in=%ds", label, keys(r.body), keys(c),
		num(c, "exp")-num(c, "iat"), num(c, "exp")-time.Now().Unix())
	return token
}

// sessionConfig prints the session configuration of each login option
func sessionConfig(label string, body map[string]any) (renewal, parallel int64) {
	options := []any{body}
	if list, ok := body["loginOptions"].([]any); ok {
		options = list
	}
	for _, o := range options {
		m, _ := o.(map[string]any)
		kind, _ := m["type"].(string)
		cfg, ok := m["sessionConfiguration"].(map[string]any)
		fact("%s: type=%s hasSessionConfiguration=%v", label, kind, ok)
		if !ok {
			continue
		}
		for _, k := range keys(cfg) {
			switch v := cfg[k].(type) {
			case float64:
				fact("%s:   %s=%d", label, k, int64(v))
			case bool:
				fact("%s:   %s=%v", label, k, v)
			default:
				fact("%s:   %s (%T)", label, k, v)
			}
		}
		if kind == "OAUTH2_INTERNAL" {
			renewal = num(cfg, "renewalTimeoutMillis") / 1000
			parallel = num(cfg, "maximumNumberOfParallelSessions")
		}
	}
	return
}

func TestLive_TokenRenewalProbe(t *testing.T) {
	host, user, password := os.Getenv("C8Y_HOST"), os.Getenv("C8Y_USER"), os.Getenv("C8Y_PASSWORD")
	tenant = os.Getenv("C8Y_TENANT")
	if t2, u, ok := strings.Cut(user, "/"); ok {
		tenant, user = t2, u
	}
	if host == "" || user == "" || password == "" {
		t.Skip("live only")
	}
	if !strings.Contains(host, "://") {
		host = "https://" + host
	}
	base = strings.TrimRight(host, "/")

	anon := do(http.MethodGet, "/tenant/loginOptions?tenant_id="+url.QueryEscape(tenant), nil, nil)
	describe("anonymous loginOptions", anon, "")
	sessionConfig("anonymous loginOptions", anon.body)

	a := login("login A", user, password)
	if a == "" {
		t.Fatal("no token")
	}
	var renewal, parallel int64
	for _, path := range []string{"/tenant/loginOptions?management=true", "/tenant/loginOptions", "/tenant/loginOptions/OAUTH2_INTERNAL"} {
		r := get("GET "+path, path, a)
		if rn, p := sessionConfig("GET "+path, r.body); rn > 0 || p > 0 {
			renewal, parallel = rn, p
		}
	}
	opts := get("GET tenant options oauth.internal", "/tenant/options/oauth.internal", a)
	for _, k := range keys(opts.body) {
		v := fmt.Sprint(opts.body[k])
		l := strings.ToLower(k)
		if (strings.Contains(l, "lifespan") || strings.Contains(l, "timeout") || strings.Contains(l, "session")) && len(v) < 12 {
			fact("option oauth.internal %s=%s", k, v)
		}
	}
	get("A: currentUser before", "/user/currentUser", a)

	// does a password login end an older session?
	b := login("login B", user, password)
	get("A after login B", "/user/currentUser", a)
	get("B", "/user/currentUser", b)
	latest := b
	if parallel > 0 && parallel <= 2 {
		c := login("login C", user, password)
		get("A after login C", "/user/currentUser", a)
		get("B after login C", "/user/currentUser", b)
		latest = c
	}
	fact("logins=%d maximumNumberOfParallelSessions=%d (0 = unknown)", logins, parallel)

	// renewal
	c := claims(latest)
	life := num(c, "exp") - num(c, "iat")
	fact("renewalTimeout=%ds (0 = not in the session configuration) tokenLifetime=%ds", renewal, life)
	wait := renewal
	if wait == 0 || wait > 40*60 || wait >= life {
		fact("NOT CONFIRMED: no renewal timeout which this job can wait for")
		return
	}
	until := time.Unix(num(c, "iat")+wait+30, 0)
	fact("waiting %s", time.Until(until).Round(time.Second))
	time.Sleep(time.Until(until))

	r := get("bearer after the renewal timeout", "/user/currentUser", latest)
	got := len(r.cookies) > 0
	for name, values := range r.header {
		got = got || (name != "Set-Cookie" && strings.Contains(strings.Join(values, " "), "eyJ"))
	}
	fact("bearer after the renewal timeout returned a token=%v", got)
	if !got {
		// control: the same token as a browser sends it
		xsrf, _ := c["xsrfToken"].(string)
		r = do(http.MethodGet, "/user/currentUser", nil, func(req *http.Request) {
			req.AddCookie(&http.Cookie{Name: "authorization", Value: latest})
			req.Header.Set("X-XSRF-TOKEN", xsrf)
		})
		describe("control: cookie after the renewal timeout", r, latest)
	}
	time.Sleep(80 * time.Second)
	get("old token 80s later", "/user/currentUser", latest)
}
