package notification2

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"resty.dev/v3"
)

func testService(handler http.HandlerFunc) (*Service, func()) {
	ts := httptest.NewServer(handler)
	common := &httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)}
	return newService(common, servicefactory.New[*managedobjects.Service](common)), ts.Close
}

// TestGet verifies the id is substituted into the subscription path.
func TestGet(t *testing.T) {
	var path, method string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		method = r.Method
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"123","subscription":"mySub"}`))
	})
	defer closeFn()

	res := svc.Get(context.Background(), "123", GetOptions{})
	if res.Err != nil {
		t.Fatalf("Get: %v", res.Err)
	}
	if method != http.MethodGet || path != "/notification2/subscriptions/123" {
		t.Errorf("get = %s %s, want GET /notification2/subscriptions/123", method, path)
	}
	if res.Data.ID() != "123" {
		t.Errorf("id = %q, want 123", res.Data.ID())
	}
}

// TestListPlucksSubscriptions verifies the collection is plucked from the
// subscriptions property and the filter query parameters are sent.
func TestListPlucksSubscriptions(t *testing.T) {
	var path string
	var query url.Values
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		query = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subscriptions":[{"id":"s1"},{"id":"s2"}]}`))
	})
	defer closeFn()

	res := svc.List(context.Background(), ListOptions{
		Context:      "mo",
		Subscription: "mySub",
		TypeFilter:   "c8y_Test",
	})
	if res.Err != nil {
		t.Fatalf("List: %v", res.Err)
	}
	if path != "/notification2/subscriptions" {
		t.Errorf("path = %q, want /notification2/subscriptions", path)
	}
	if query.Get("context") != "mo" || query.Get("subscription") != "mySub" || query.Get("typeFilter") != "c8y_Test" {
		t.Errorf("query = %v, want context/subscription/typeFilter set", query)
	}
	var ids []string
	for item := range res.Items() {
		ids = append(ids, item.ID())
	}
	if len(ids) != 2 || ids[0] != "s1" || ids[1] != "s2" {
		t.Errorf("ids = %v, want [s1 s2]", ids)
	}
}

// TestListResolvesSource verifies a "name:" source is resolved to an id via an
// inventory lookup before listing with the resolved source query parameter.
func TestListResolvesSource(t *testing.T) {
	var lookupQuery, listSource string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/inventory/managedObjects" && r.Method == http.MethodGet:
			lookupQuery = r.URL.Query().Get("query")
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"99","name":"myDevice"}]}`))
		case r.URL.Path == "/notification2/subscriptions" && r.Method == http.MethodGet:
			listSource = r.URL.Query().Get("source")
			_, _ = w.Write([]byte(`{"subscriptions":[]}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	})
	defer closeFn()

	res := svc.List(context.Background(), ListOptions{Source: "name:myDevice"})
	if res.Err != nil {
		t.Fatalf("List: %v", res.Err)
	}
	if !strings.Contains(lookupQuery, "myDevice") {
		t.Errorf("lookup query = %q, want it to filter on the device name", lookupQuery)
	}
	if listSource != "99" {
		t.Errorf("list source = %q, want resolved id 99", listSource)
	}
}

// TestSourcePassesNumericThrough verifies a plain numeric source is used as-is,
// without an inventory lookup (so dry-run needs no server round-trip).
func TestSourcePassesNumericThrough(t *testing.T) {
	var listSource string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inventory/managedObjects" {
			t.Errorf("numeric source must not trigger an inventory lookup")
		}
		listSource = r.URL.Query().Get("source")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subscriptions":[]}`))
	})
	defer closeFn()

	if res := svc.List(context.Background(), ListOptions{Source: "12345"}); res.Err != nil {
		t.Fatalf("List: %v", res.Err)
	}
	if listSource != "12345" {
		t.Errorf("list source = %q, want 12345", listSource)
	}
}

// TestCreateRawPassesRawBody verifies the CLI's pre-built body is POSTed as-is.
func TestCreateRawPassesRawBody(t *testing.T) {
	var path, method string
	var body map[string]any
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		method = r.Method
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1"}`))
	})
	defer closeFn()

	raw := json.RawMessage(`{"context":"mo","subscription":"mySub","source":{"id":"12345"},"subscriptionFilter":{"apis":["operations"]}}`)
	res := svc.Create(context.Background(), CreateOptions{Body: raw})
	if res.Err != nil {
		t.Fatalf("CreateRaw: %v", res.Err)
	}
	if method != http.MethodPost || path != "/notification2/subscriptions" {
		t.Errorf("create = %s %s, want POST /notification2/subscriptions", method, path)
	}
	if body["subscription"] != "mySub" || body["context"] != "mo" {
		t.Errorf("body = %v, want passthrough of context/subscription", body)
	}
	if src, _ := body["source"].(map[string]any); src["id"] != "12345" {
		t.Errorf("body source.id = %v, want 12345", body["source"])
	}
}

// TestDelete verifies a single subscription is removed via DELETE on the id path.
func TestDelete(t *testing.T) {
	var path, method string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		method = r.Method
		w.WriteHeader(http.StatusNoContent)
	})
	defer closeFn()

	res := svc.Delete(context.Background(), "123", DeleteOptions{})
	if res.Err != nil {
		t.Fatalf("Delete: %v", res.Err)
	}
	if method != http.MethodDelete || path != "/notification2/subscriptions/123" {
		t.Errorf("delete = %s %s, want DELETE /notification2/subscriptions/123", method, path)
	}
}

// TestDeleteBySourceResolvesSource verifies the collection delete resolves a
// "name:" source and sends context + resolved source as query parameters.
func TestDeleteBySourceResolvesSource(t *testing.T) {
	var delPath, delMethod string
	var query url.Values
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/inventory/managedObjects" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"99","name":"myDevice"}]}`))
		default:
			delPath = r.URL.Path
			delMethod = r.Method
			query = r.URL.Query()
			w.WriteHeader(http.StatusNoContent)
		}
	})
	defer closeFn()

	res := svc.DeleteBySource(context.Background(), DeleteBySourceOptions{Context: "mo", Source: "name:myDevice"})
	if res.Err != nil {
		t.Fatalf("DeleteBySource: %v", res.Err)
	}
	if delMethod != http.MethodDelete || delPath != "/notification2/subscriptions" {
		t.Errorf("delete = %s %s, want DELETE /notification2/subscriptions", delMethod, delPath)
	}
	if query.Get("context") != "mo" || query.Get("source") != "99" {
		t.Errorf("query = %v, want context=mo source=99", query)
	}
}

// TestCreateTokenRawPassesRawBody verifies the token body is POSTed as-is,
// including fields the typed CreateTokenOptions does not model (type/signed).
func TestCreateTokenRawPassesRawBody(t *testing.T) {
	var path, method string
	var body map[string]any
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		method = r.Method
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"abc.def.ghi"}`))
	})
	defer closeFn()

	raw := json.RawMessage(`{"subscriber":"sub1","subscription":"mySub","type":"notification","signed":true}`)
	res := svc.CreateToken(context.Background(), CreateTokenOptions{Body: raw})
	if res.Err != nil {
		t.Fatalf("CreateTokenRaw: %v", res.Err)
	}
	if method != http.MethodPost || path != "/notification2/token" {
		t.Errorf("create token = %s %s, want POST /notification2/token", method, path)
	}
	if body["subscriber"] != "sub1" || body["type"] != "notification" || body["signed"] != true {
		t.Errorf("body = %v, want passthrough of subscriber/type/signed", body)
	}
	if res.Data.Token() != "abc.def.ghi" {
		t.Errorf("token = %q, want abc.def.ghi", res.Data.Token())
	}
}

// TestCreateTokenDefaultsSubscriber verifies the typed CreateToken injects the
// default subscriber when none was provided.
func TestCreateTokenDefaultsSubscriber(t *testing.T) {
	var body map[string]any
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"t"}`))
	})
	defer closeFn()

	if res := svc.CreateToken(context.Background(), CreateTokenOptions{Subscription: "mySub"}); res.Err != nil {
		t.Fatalf("CreateToken: %v", res.Err)
	}
	if body["subscriber"] != "goc8y" {
		t.Errorf("subscriber = %v, want default goc8y", body["subscriber"])
	}
}

// TestUnsubscribeSubscriber verifies the token is sent as a query parameter and
// the result body is decoded.
func TestUnsubscribeSubscriber(t *testing.T) {
	var path, method, token string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		method = r.Method
		token = r.URL.Query().Get("token")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":"DONE"}`))
	})
	defer closeFn()

	res := svc.UnsubscribeSubscriber(context.Background(), "my-token", UnsubscribeSubscriberOptions{})
	if res.Err != nil {
		t.Fatalf("UnsubscribeSubscriber: %v", res.Err)
	}
	if method != http.MethodPost || path != "/notification2/unsubscribe" {
		t.Errorf("unsubscribe = %s %s, want POST /notification2/unsubscribe", method, path)
	}
	if token != "my-token" {
		t.Errorf("token query = %q, want my-token", token)
	}
	if res.Data.Result != "DONE" {
		t.Errorf("result = %q, want DONE", res.Data.Result)
	}
}

// TestRenewTokenLogger verifies the token handling logs through
// ClientOptions.Logger when it is set and through the service's logger
// otherwise, never through the global logger.
func TestRenewTokenLogger(t *testing.T) {
	var bodies int
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		bodies++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"abc"}`))
	})
	defer closeFn()

	var svcBuf, optBuf bytes.Buffer
	svc.svc.Logger = slog.New(slog.NewTextHandler(&svcBuf, nil))

	if _, err := svc.RenewToken(context.Background(), ClientOptions{
		Options: CreateTokenOptions{Subscription: "mySub", Subscriber: "me"},
	}); err != nil {
		t.Fatalf("RenewToken: %v", err)
	}
	if !strings.Contains(svcBuf.String(), "Creating new notification2 token") {
		t.Errorf("service logger = %q, want the token message", svcBuf.String())
	}

	svcBuf.Reset()
	if _, err := svc.RenewToken(context.Background(), ClientOptions{
		Options: CreateTokenOptions{Subscription: "mySub", Subscriber: "me"},
		Logger:  slog.New(slog.NewTextHandler(&optBuf, nil)),
	}); err != nil {
		t.Fatalf("RenewToken: %v", err)
	}
	if !strings.Contains(optBuf.String(), "Creating new notification2 token") {
		t.Errorf("options logger = %q, want the token message", optBuf.String())
	}
	if svcBuf.Len() != 0 {
		t.Errorf("service logger = %q, want nothing when the options have a logger", svcBuf.String())
	}
}

// TestRenewTokenKeepsLifetime verifies a renewed token keeps the lifetime of the
// old token (seconds between iat and exp) and does not multiply it by 60, and
// that the lifetime is rounded up to whole minutes with one minute as the least.
func TestRenewTokenKeepsLifetime(t *testing.T) {
	tests := []struct {
		name     string
		lifetime time.Duration
		want     float64
	}{
		{"one hour", time.Hour, 60},
		{"90 seconds rounds up", 90 * time.Second, 2},
		{"under a minute", 30 * time.Second, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sent map[string]any
			svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&sent)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"token":"new"}`))
			})
			defer closeFn()

			// an expired token (so a new one is created) with matching claims
			issued := time.Now().Add(-3 * time.Hour)
			old, err := jwt.NewWithClaims(jwt.SigningMethodHS256, TokenClaim{
				Subscriber: "me",
				Topic:      "t123/dev/mySub",
				RegisteredClaims: jwt.RegisteredClaims{
					IssuedAt:  jwt.NewNumericDate(issued),
					ExpiresAt: jwt.NewNumericDate(issued.Add(tt.lifetime)),
				},
			}).SignedString([]byte("secret"))
			if err != nil {
				t.Fatalf("sign: %v", err)
			}

			got, err := svc.RenewToken(context.Background(), ClientOptions{
				Token:   old,
				Options: CreateTokenOptions{Subscription: "mySub", Subscriber: "me"},
			})
			if err != nil {
				t.Fatalf("RenewToken: %v", err)
			}
			if got != "new" {
				t.Fatalf("token = %q, want a new token", got)
			}
			if sent["expiresInMinutes"] != tt.want {
				t.Errorf("expiresInMinutes = %v, want %v", sent["expiresInMinutes"], tt.want)
			}
		})
	}
}

// TestRenewTokenNearExpiry verifies a token which expires within 5 seconds, or
// expired less than 5 seconds ago, is renewed rather than reused. The platform
// refuses a token from its exp on (no clock skew, live check L1), and a refused
// upgrade ends the client with ErrSubscriptionRejected.
func TestRenewTokenNearExpiry(t *testing.T) {
	tests := []struct {
		name  string
		exp   time.Duration
		reuse bool
	}{
		{"valid for an hour", time.Hour, true},
		{"expires in 2 seconds", 2 * time.Second, false},
		{"expired 2 seconds ago", -2 * time.Second, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"token":"new"}`))
			})
			defer closeFn()

			claims := TokenClaim{
				Subscriber: "me",
				Topic:      "t123/dev/mySub",
				RegisteredClaims: jwt.RegisteredClaims{
					IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
					ExpiresAt: jwt.NewNumericDate(time.Now().Add(tt.exp)),
				},
			}
			old, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("secret"))
			if err != nil {
				t.Fatalf("sign: %v", err)
			}
			if got := claims.HasExpired(); got == tt.reuse {
				t.Errorf("HasExpired = %v, want %v", got, !tt.reuse)
			}
			got, err := svc.RenewToken(context.Background(), ClientOptions{
				Token:   old,
				Options: CreateTokenOptions{Subscription: "mySub", Subscriber: "me"},
			})
			if err != nil {
				t.Fatalf("RenewToken: %v", err)
			}
			if reused := got == old; reused != tt.reuse {
				t.Errorf("reused = %v, want %v", reused, tt.reuse)
			}
		})
	}
}
