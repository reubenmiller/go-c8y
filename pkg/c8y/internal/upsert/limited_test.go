package upsert_test

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/trustedcertificates/certificateauthority"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/pkg/certutil"
)

// testCertificate returns a certificate as base64 DER and as PEM, with its
// fingerprint.
func testCertificate() (string, string, string) {
	key, err := certutil.MakeEllipticPrivateKeyPEM()
	if err != nil {
		panic(err)
	}
	privateKey, err := certutil.ParsePrivateKeyPEM(key)
	if err != nil {
		panic(err)
	}
	cert, err := certutil.NewSelfSignedCertificate(privateKey, "upsert")
	if err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(cert.Raw),
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})),
		fmt.Sprintf("%x", sha1.Sum(cert.Raw))
}

var certDER, certPEM, certFingerprint = testCertificate()

func init() {
	kases = append(kases, kase{
		name: "tenants",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			return done(c.Tenants.Upsert(ctx, "a.example.com", tenants.UpsertOptions{Body: v, KeepExisting: keep}))
		},
		object: `{"id":"t100","domain":"A.Example.com","company":"x","status":"ACTIVE"}`,
		same: map[string]any{"company": "x", "id": "t100", "adminName": "admin", "adminPass": "pw-1",
			"sendPasswordResetEmail": true, "status": "SUSPENDED"},
		change:      map[string]any{"company": "y", "adminName": "admin", "adminPass": "pw-1", "domain": "a.example.com"},
		created:     `POST /tenant/tenants {"adminName":"admin","adminPass":"pw-1","company":"y","domain":"a.example.com"}`,
		updated:     `PUT /tenant/tenants/t100 {"company":"y"}`,
		conflicting: map[string]any{"domain": "b.example.com"},
	}, kase{
		name: "certificates",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			body := map[string]any{"certInPemFormat": certDER}
			for key, value := range v {
				body[key] = value
			}
			return done(c.TrustedCertificates.Upsert(ctx, trustedcertificates.UpsertOptions{Body: body, KeepExisting: keep}))
		},
		object:      `{"fingerprint":"` + certFingerprint + `","name":"a","status":"ENABLED","autoRegistrationEnabled":false}`,
		same:        map[string]any{"name": "a", "status": "enabled", "autoRegistrationEnabled": false, "fingerprint": strings.ToUpper(certFingerprint)},
		change:      map[string]any{"name": "b"},
		created:     `POST /tenant/tenants/t1/trusted-certificates {"certInPemFormat":"` + certDER + `","name":"b"}`,
		updated:     `PUT /tenant/tenants/t1/trusted-certificates/` + certFingerprint + ` {"name":"b"}`,
		conflicting: map[string]any{"fingerprint": "abc"},
	}, kase{
		name: "certificateauthority",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			opt := certificateauthority.UpsertOptions{KeepExisting: keep}
			if status, ok := v["status"].(string); ok {
				opt.Status = types.TrustedCertificateStatus(status)
			}
			if enabled, ok := v["autoRegistrationEnabled"].(bool); ok {
				opt.AutoRegistrationEnabled = &enabled
			}
			return done(c.TrustedCertificates.CertificateAuthority.Upsert(ctx, opt))
		},
		object:   `{"fingerprint":"ca","status":"DISABLED","autoRegistrationEnabled":true,"tenantCertificateAuthority":true}`,
		same:     map[string]any{"status": "disabled", "autoRegistrationEnabled": true},
		change:   map[string]any{"status": "enabled"},
		created:  `POST /certificate-authority `,
		updated:  `PUT /tenant/tenants/t1/trusted-certificates/ca {"status":"ENABLED"}`,
		response: `{"fingerprint":"ca","status":"ENABLED","autoRegistrationEnabled":true}`,
	})
}

// A new certificate authority gets the settings as Create applies them, and is
// only created for the tenant of the client.
func TestCertificateAuthorityUpsertCreate(t *testing.T) {
	disabled := false
	p := &platform{response: `{"fingerprint":"ca","status":"ENABLED","autoRegistrationEnabled":true}`}
	res := newClient(t, p).TrustedCertificates.CertificateAuthority.Upsert(t.Context(),
		certificateauthority.UpsertOptions{Tenant: "t1", AutoRegistrationEnabled: &disabled})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.Equal(t, []string{`POST /certificate-authority `,
		`PUT /tenant/tenants/t1/trusted-certificates/ca {"autoRegistrationEnabled":false}`}, p.sent)

	// for another tenant, given as an option or with the context
	for _, call := range []func(p *platform) op.Result[jsonmodels.TrustedCertificate]{
		func(p *platform) op.Result[jsonmodels.TrustedCertificate] {
			return newClient(t, p).TrustedCertificates.CertificateAuthority.Upsert(t.Context(), certificateauthority.UpsertOptions{Tenant: "t2"})
		},
		func(p *platform) op.Result[jsonmodels.TrustedCertificate] {
			return newClient(t, p).TrustedCertificates.CertificateAuthority.Upsert(api.WithTenant(t.Context(), "t2"), certificateauthority.UpsertOptions{})
		},
	} {
		p = &platform{}
		res = call(p)
		assert.ErrorContains(t, res.Err, "tenant of the client")
		assert.Empty(t, p.sent)
	}

	// a certificate which is not the authority is not taken for it
	p = &platform{found: []string{`{"fingerprint":"other","status":"DISABLED"}`}, conflict: true,
		raced: []string{`{"fingerprint":"other","status":"DISABLED"}`}}
	res = newClient(t, p).TrustedCertificates.CertificateAuthority.Upsert(t.Context(),
		certificateauthority.UpsertOptions{Status: types.TrustedCertificateStatusEnabled})
	assert.ErrorIs(t, res.Err, api.ErrConflict)
	assert.Equal(t, []string{`POST /certificate-authority `}, p.sent)
}

// A 404 of the list request is no missing certificate authority.
func TestCertificateAuthorityUpsertLookupNotFound(t *testing.T) {
	p := &platform{lookupStatus: http.StatusNotFound}
	res := newClient(t, p).TrustedCertificates.CertificateAuthority.Upsert(t.Context(), certificateauthority.UpsertOptions{})
	assert.Error(t, res.Err)
	assert.Empty(t, p.sent)
}

func TestFingerprint(t *testing.T) {
	for _, certificate := range []string{certDER, certPEM, certDER[:20] + "\n" + certDER[20:],
		"-----BEGIN PRIVATE KEY-----\nYWJj\n-----END PRIVATE KEY-----\n" + certPEM} {
		got, err := trustedcertificates.Fingerprint(certificate)
		require.NoError(t, err)
		assert.Equal(t, certFingerprint, got)
	}
	for _, certificate := range []string{"", "  ", "abc", "YWJj", "-----BEGIN CERTIFICATE-----\nYWJj\n-----END CERTIFICATE-----\n"} {
		_, err := trustedcertificates.Fingerprint(certificate)
		assert.Error(t, err, certificate)

		p := &platform{}
		res := newClient(t, p).TrustedCertificates.Upsert(t.Context(), trustedcertificates.UpsertOptions{
			Body: map[string]any{"certInPemFormat": certificate}})
		assert.Error(t, res.Err)
		assert.Empty(t, p.sent)
		assert.Empty(t, p.lookups)
	}
}

func TestIdentityUpsert(t *testing.T) {
	opt := identity.UpsertOptions{Type: "c8y_Serial", ExternalID: "abc"}
	own := `{"type":"c8y_Serial","externalId":"abc","managedObject":{"id":"5"}}`
	other := `{"type":"c8y_Serial","externalId":"abc","managedObject":{"id":"6"}}`
	post := `POST /identity/globalIds/5/externalIds {"externalId":"abc","type":"c8y_Serial"}`
	run := func(ctx context.Context, p *platform) op.Result[struct{}] {
		res := newClient(t, p).Identity.Upsert(ctx, "5", opt)
		return op.Result[struct{}]{Status: res.Status, Err: res.Err, Meta: res.Meta, DryRun: res.DryRun}
	}

	p := &platform{}
	res := run(t.Context(), p)
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.Equal(t, false, res.Meta["found"])
	assert.Equal(t, []string{post}, p.sent)

	p = &platform{found: []string{own}}
	res = run(t.Context(), p)
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusSkipped, res.Status)
	assert.Empty(t, p.sent)

	// never moved
	p = &platform{found: []string{other}}
	res = run(t.Context(), p)
	assert.ErrorIs(t, res.Err, api.ErrConflict)
	assert.ErrorContains(t, res.Err, `"c8y_Serial/abc" is bound to the managed object 6 and not to 5`)
	assert.Empty(t, p.sent)

	p = &platform{conflict: true, raced: []string{own}}
	res = run(t.Context(), p)
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusSkipped, res.Status)

	p = &platform{conflict: true, raced: []string{other}}
	res = run(t.Context(), p)
	assert.ErrorContains(t, res.Err, "managed object 6")
	assert.Len(t, p.sent, 1)

	for _, code := range []int{http.StatusInternalServerError, http.StatusForbidden} {
		p = &platform{lookupStatus: code}
		assert.Error(t, run(t.Context(), p).Err)
		assert.Empty(t, p.sent)
	}

	p = &platform{}
	res = run(api.WithDryRun(t.Context(), true), p)
	require.NoError(t, res.Err)
	assert.True(t, res.DryRun)
	assert.Empty(t, p.sent)
	assert.NotEmpty(t, p.lookups)

	p = &platform{}
	require.NoError(t, run(api.WithDeferredExecution(t.Context(), true), p).Err)
	assert.Empty(t, p.lookups)

	p = &platform{}
	for _, res := range []error{
		newClient(t, p).Identity.Upsert(t.Context(), " ", opt).Err,
		newClient(t, p).Identity.Upsert(t.Context(), "5", identity.UpsertOptions{}).Err,
	} {
		assert.Error(t, res)
	}
	assert.Empty(t, p.lookups)
	assert.Empty(t, p.sent)
}

// subscriptions is a platform with one list of subscriptions. It ignores the
// filters, so the exact match is that of the SDK.
type subscriptions struct {
	items []string
	// fail holds the status of each create in turn, 0 succeeds.
	fail         []int
	deleteStatus int
	lookupStatus int
	// onCreate runs instead of the answer of the first create.
	onCreate func()

	mu   sync.Mutex
	sent []string
}

func (p *subscriptions) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"failed","message":"refused"}`))
	}
	switch r.Method {
	case http.MethodGet:
		if p.lookupStatus != 0 {
			fail(p.lookupStatus)
			return
		}
		_, _ = w.Write([]byte(`{"subscriptions":[` + strings.Join(p.items, ",") + `]}`))
	case http.MethodDelete:
		p.sent = append(p.sent, "DELETE "+r.URL.Path)
		if p.deleteStatus != 0 {
			fail(p.deleteStatus)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		body, _ := io.ReadAll(r.Body)
		p.sent = append(p.sent, r.Method+" "+strings.TrimSpace(string(body)))
		if cancel := p.onCreate; cancel != nil {
			p.onCreate = nil
			cancel()
			<-r.Context().Done()
			return
		}
		status := 0
		if len(p.fail) > 0 {
			status, p.fail = p.fail[0], p.fail[1:]
		}
		if status != 0 {
			fail(status)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"2"}`))
	}
}

const existingSubscription = `{"id":"1","self":"s","context":"mo","subscription":"sub","source":{"id":"5","name":"d","self":"x"},` +
	`"fragmentsToCopy":["b","a"],"subscriptionFilter":{"apis":["events","alarms"],"typeFilter":"t"}}`

const oldAgain = `POST {"context":"mo","fragmentsToCopy":["b","a"],"source":{"id":"5"},"subscription":"sub","subscriptionFilter":{"apis":["events","alarms"],"typeFilter":"t"}}`

func subscriptionOptions() notification2.UpsertOptions {
	return notification2.UpsertOptions{CreateOptions: notification2.CreateOptions{Context: "mo", Subscription: "sub", Source: "5"}}
}

func TestSubscriptionUpsert(t *testing.T) {
	same := subscriptionOptions()
	same.FragmentsToCopy = []string{"a", "b"}
	same.SubscriptionFilter = notification2.SubscriptionFilter{APIs: []string{"alarms", "events"}, TypeFilter: "t"}
	differs := subscriptionOptions()
	differs.SubscriptionFilter.APIs = []string{"alarms"}
	differs.Body = map[string]any{"nonPersistent": true}
	replace := differs
	replace.Replace = true
	newOne := `POST {"context":"mo","fragmentsToCopy":["b","a"],"nonPersistent":true,"source":{"id":"5"},"subscription":"sub","subscriptionFilter":{"apis":["alarms"],"typeFilter":"t"}}`

	p := &subscriptions{}
	res := newClient(t, p).Notification2.Upsert(t.Context(), differs)
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.Equal(t, false, res.Meta["found"])
	require.Len(t, p.sent, 1)

	for _, opt := range []notification2.UpsertOptions{same, subscriptionOptions()} {
		p = &subscriptions{items: []string{existingSubscription}}
		res = newClient(t, p).Notification2.Upsert(t.Context(), opt)
		require.NoError(t, res.Err)
		assert.Equal(t, op.StatusSkipped, res.Status)
		assert.Equal(t, "1", res.Data.ID())
		assert.Empty(t, p.sent)
	}

	p = &subscriptions{items: []string{existingSubscription}}
	res = newClient(t, p).Notification2.Upsert(t.Context(), differs)
	assert.ErrorIs(t, res.Err, notification2.ErrSubscriptionDiffers)
	assert.ErrorContains(t, res.Err, "(nonPersistent, subscriptionFilter.apis)")
	assert.Empty(t, p.sent)

	keep := differs
	keep.KeepExisting = true
	res = newClient(t, p).Notification2.Upsert(t.Context(), keep)
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusSkipped, res.Status)
	keep.Replace = true
	assert.Error(t, newClient(t, p).Notification2.Upsert(t.Context(), keep).Err)
	assert.Empty(t, p.sent)

	p = &subscriptions{items: []string{existingSubscription}}
	res = newClient(t, p).Notification2.Upsert(t.Context(), replace)
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusUpdated, res.Status)
	assert.Equal(t, "2", res.Data.ID())
	assert.Equal(t, []string{"DELETE /notification2/subscriptions/1", newOne}, p.sent)

	// another context, name or source is another subscription
	for _, other := range []string{
		strings.Replace(existingSubscription, `"id":"5"`, `"id":"6"`, 1),
		strings.Replace(existingSubscription, `"mo"`, `"tenant"`, 1),
		strings.Replace(existingSubscription, `"sub"`, `"Sub"`, 1),
	} {
		p = &subscriptions{items: []string{other}}
		res = newClient(t, p).Notification2.Upsert(t.Context(), replace)
		require.NoError(t, res.Err)
		assert.Equal(t, op.StatusCreated, res.Status)
		assert.NotContains(t, strings.Join(p.sent, " "), "DELETE")
	}

	// without a source only a subscription without one
	p = &subscriptions{items: []string{`{"id":"1","context":"tenant","subscription":"sub","source":{"id":"5"}}`}}
	tenantWide := notification2.UpsertOptions{CreateOptions: notification2.CreateOptions{Context: "tenant", Subscription: "sub"}, Replace: true}
	res = newClient(t, p).Notification2.Upsert(t.Context(), tenantWide)
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)

	// two of them
	p = &subscriptions{items: []string{existingSubscription, strings.Replace(existingSubscription, `"id":"1"`, `"id":"3"`, 1)}}
	res = newClient(t, p).Notification2.Upsert(t.Context(), replace)
	assert.True(t, api.IsAmbiguous(res.Err), "%v", res.Err)
	assert.Empty(t, p.sent)

	for _, code := range []int{http.StatusInternalServerError, http.StatusForbidden} {
		p = &subscriptions{lookupStatus: code}
		assert.Error(t, newClient(t, p).Notification2.Upsert(t.Context(), replace).Err)
		assert.Empty(t, p.sent)
	}

	p = &subscriptions{items: []string{existingSubscription}}
	shown := []string{}
	ctx := api.WithDryRunHandler(api.WithDryRun(t.Context(), true), func(r *http.Request) {
		shown = append(shown, r.Method+" "+r.URL.Path)
	})
	dry := newClient(t, p).Notification2.Upsert(ctx, replace)
	require.NoError(t, dry.Err)
	assert.True(t, dry.DryRun)
	assert.Equal(t, []string{"DELETE /notification2/subscriptions/1", "POST /notification2/subscriptions"}, shown)
	assert.Empty(t, p.sent)
	res = newClient(t, p).Notification2.Upsert(api.WithDeferredExecution(t.Context(), true), replace)
	require.NoError(t, res.Err)
	assert.Empty(t, p.sent)
	res = res.Execute(t.Context())
	require.NoError(t, res.Err)
	assert.Len(t, p.sent, 2)
}

func TestSubscriptionUpsertReplaceFails(t *testing.T) {
	replace := subscriptionOptions()
	replace.SubscriptionFilter.APIs = []string{"alarms"}
	replace.Replace = true
	run := func(ctx context.Context, p *subscriptions) error {
		p.items = []string{existingSubscription}
		return newClient(t, p).Notification2.Upsert(ctx, replace).Err
	}

	// the delete fails: nothing is created
	p := &subscriptions{deleteStatus: http.StatusForbidden}
	assert.Error(t, run(t.Context(), p))
	assert.Equal(t, []string{"DELETE /notification2/subscriptions/1"}, p.sent)

	p = &subscriptions{fail: []int{422}}
	err := run(t.Context(), p)
	assert.ErrorContains(t, err, "the old one was created again with the id 2")
	assert.True(t, api.ErrHasStatus(err, 422), "%v", err)
	require.Len(t, p.sent, 3)
	assert.Equal(t, oldAgain, p.sent[2])

	p = &subscriptions{fail: []int{422, 500}}
	err = run(t.Context(), p)
	assert.ErrorContains(t, err, "it may be gone")
	assert.Len(t, p.sent, 3)

	p = &subscriptions{fail: []int{422, 409}}
	err = run(t.Context(), p)
	assert.ErrorContains(t, err, "another subscription with this name, context and source exists now")

	// also when the call is canceled after the delete
	ctx, cancel := context.WithCancel(t.Context())
	p = &subscriptions{onCreate: cancel}
	err = run(ctx, p)
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "the old one was created again")
	require.Len(t, p.sent, 3)
	assert.Equal(t, oldAgain, p.sent[2])
}

func TestSubscriptionUpsertRefused(t *testing.T) {
	options := func(context_, name, source string, body map[string]any) notification2.UpsertOptions {
		return notification2.UpsertOptions{CreateOptions: notification2.CreateOptions{
			Context: context_, Subscription: name, Source: source, Body: body}, Replace: true}
	}
	for name, opt := range map[string]notification2.UpsertOptions{
		"no name":                options("mo", "", "5", nil),
		"wildcard":               options("mo", "a*", "5", nil),
		"no context":             options("", "sub", "5", nil),
		"mo without a source":    options("mo", "sub", "", nil),
		"empty source":           options("tenant", "sub", "", map[string]any{"source": map[string]any{"id": ""}}),
		"another name":           options("mo", "sub", "5", map[string]any{"subscription": "other"}),
		"another context":        options("mo", "sub", "5", map[string]any{"context": "tenant"}),
		"another source":         options("mo", "sub", "5", map[string]any{"source": map[string]any{"id": "6"}}),
		"apis is no list":        options("mo", "sub", "5", map[string]any{"subscriptionFilter": map[string]any{"apis": "alarms"}}),
		"nonPersistent is wrong": options("mo", "sub", "5", map[string]any{"nonPersistent": "yes"}),
	} {
		t.Run(name, func(t *testing.T) {
			p := &subscriptions{items: []string{existingSubscription}}
			res := newClient(t, p).Notification2.Upsert(t.Context(), opt)
			assert.Error(t, res.Err)
			assert.False(t, errors.Is(res.Err, notification2.ErrSubscriptionDiffers))
			assert.Empty(t, p.sent)
		})
	}
}

// members is a platform with a group whose members answer 409.
type members struct {
	assign       int
	lookupStatus int
	groups       string

	sent []string
}

func (p *members) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	p.sent = append(p.sent, r.Method+" "+r.URL.EscapedPath())
	switch {
	case r.URL.Path == "/tenant/currentTenant":
		p.sent = p.sent[:len(p.sent)-1]
		_, _ = w.Write([]byte(`{"name":"t1"}`))
	case r.Method == http.MethodPost:
		w.WriteHeader(p.assign)
		if p.assign == http.StatusCreated {
			_, _ = w.Write([]byte(`{"self":"s","user":{"id":"ada@b.c"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"error":"user/Conflict","message":"refused"}`))
	case strings.HasPrefix(r.URL.Path, "/user/t1/userByName"), r.URL.Path == "/user/t1/users":
		_, _ = w.Write([]byte(`{"users":[{"id":"ada@b.c","userName":"ada@b.c"}]}`))
	case p.lookupStatus != 0:
		w.WriteHeader(p.lookupStatus)
		_, _ = w.Write([]byte(`{"error":"failed","message":"lookup failed"}`))
	default:
		_, _ = w.Write([]byte(`{"references":[` + p.groups + `]}`))
	}
}

func TestGroupUsersUpsert(t *testing.T) {
	run := func(ctx context.Context, p *members, user string) op.Result[map[string]any] {
		res := newClient(t, p).UserGroups.Users.Upsert(ctx, "5", user, groupusers.UpsertOptions{Tenant: "t1"})
		out := op.Result[map[string]any]{Status: res.Status, Err: res.Err, Meta: res.Meta, DryRun: res.DryRun}
		if res.Err == nil && len(res.Data.Bytes()) > 0 {
			_ = json.Unmarshal(res.Data.Bytes(), &out.Data)
		}
		return out
	}
	post := "POST /user/t1/groups/5/users"
	check := "GET /user/t1/users/ada@b.c/groups"

	p := &members{assign: http.StatusCreated}
	res := run(t.Context(), p, "ada@b.c")
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.Equal(t, false, res.Meta["found"])
	assert.Equal(t, []string{post}, p.sent)

	p = &members{assign: http.StatusConflict, groups: `{"group":{"id":4}},{"group":{"id":5}}`}
	res = run(t.Context(), p, "ada@b.c")
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusSkipped, res.Status)
	assert.Equal(t, true, res.Meta["found"])
	assert.Equal(t, []string{post, check}, p.sent)
	user := res.Data["user"].(map[string]any)
	assert.Equal(t, "ada@b.c", user["id"])
	assert.Equal(t, "ada@b.c", user["userName"])
	assert.Contains(t, user["self"], "/user/t1/users/ada%40b.c")
	assert.Contains(t, res.Data["self"], "/user/t1/groups/5/users/ada%40b.c")

	// a wildcard is resolved once
	p = &members{assign: http.StatusConflict, groups: `{"group":{"id":5}}`}
	require.NoError(t, run(t.Context(), p, "ad*").Err)
	assert.Equal(t, []string{"GET /user/t1/users", post, check}, p.sent)

	for _, p := range []*members{
		{assign: http.StatusConflict, groups: `{"group":{"id":55}}`},
		{assign: http.StatusConflict, lookupStatus: http.StatusForbidden},
		{assign: http.StatusConflict, lookupStatus: http.StatusNotFound},
	} {
		res = run(t.Context(), p, "ada@b.c")
		assert.ErrorIs(t, res.Err, api.ErrConflict)
		assert.Equal(t, op.StatusFailed, res.Status)
	}

	p = &members{assign: http.StatusForbidden}
	assert.Error(t, run(t.Context(), p, "ada@b.c").Err)
	assert.Equal(t, []string{post}, p.sent)

	p = &members{}
	res = run(api.WithDryRun(t.Context(), true), p, "ada@b.c")
	require.NoError(t, res.Err)
	assert.True(t, res.DryRun)
	require.NoError(t, run(api.WithDeferredExecution(t.Context(), true), p, "ada@b.c").Err)
	assert.Empty(t, p.sent)

	client := newClient(t, p)
	assert.Error(t, client.UserGroups.Users.Upsert(t.Context(), "5", " ", groupusers.UpsertOptions{}).Err)
	assert.Error(t, client.UserGroups.Users.Upsert(t.Context(), "", "ada", groupusers.UpsertOptions{}).Err)
	assert.Empty(t, p.sent)
}
