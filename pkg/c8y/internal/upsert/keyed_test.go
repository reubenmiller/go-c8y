package upsert_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/configurations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/retentionrules"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// platform answers the lookups with what it has, and records the requests which
// change something.
type platform struct {
	// found are the objects of the key.
	found []string
	// lookupStatus fails each lookup.
	lookupStatus int
	// conflict is the status 409 for a create, after which raced exists.
	conflict bool
	raced    []string
	// response is the answer of a create.
	response string

	mu      sync.Mutex
	sent    []string
	lookups []string
}

func (p *platform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	path := r.URL.Path
	if path == "/tenant/currentTenant" {
		_, _ = w.Write([]byte(`{"name":"t1"}`))
		return
	}
	if r.Method != http.MethodGet {
		body, _ := io.ReadAll(r.Body)
		p.sent = append(p.sent, r.Method+" "+path+" "+strings.TrimSpace(string(body)))
		if r.Method == http.MethodPost {
			if p.conflict {
				p.found = p.raced
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":"conflict","message":"exists"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			if p.response != "" {
				_, _ = w.Write([]byte(p.response))
				return
			}
		}
		_, _ = w.Write([]byte(`{"id":"1"}`))
		return
	}
	p.lookups = append(p.lookups, path)
	if p.lookupStatus != 0 {
		w.WriteHeader(p.lookupStatus)
		_, _ = w.Write([]byte(`{"error":"failed","message":"lookup failed"}`))
		return
	}
	list := "[" + strings.Join(p.found, ",") + "]"
	switch {
	case path == "/retention/retentions":
		_, _ = w.Write([]byte(`{"retentionRules":` + list + `}`))
	case path == "/application/applications":
		_, _ = w.Write([]byte(`{"applications":` + list + `}`))
	case path == "/tenant/tenants":
		_, _ = w.Write([]byte(`{"tenants":` + list + `}`))
	case strings.HasSuffix(path, "/trusted-certificates"):
		_, _ = w.Write([]byte(`{"certificates":` + list + `}`))
	case path == "/inventory/managedObjects":
		_, _ = w.Write([]byte(`{"managedObjects":` + list + `}`))
	case strings.HasSuffix(path, "/configurations"):
		_, _ = w.Write([]byte(list))
	case len(p.found) == 0:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found","message":"not found"}`))
	default:
		_, _ = w.Write([]byte(p.found[0]))
	}
}

type kase struct {
	name string
	// call upserts the object with the given values, or those of object when
	// values is empty.
	call func(ctx context.Context, c *api.Client, keepExisting bool, values map[string]any) (op.Status, map[string]any, bool, error)
	// object is what the platform has, with the values of same.
	object string
	same   map[string]any
	change map[string]any
	// created, updated are the requests which are sent
	created string
	updated string
	// conflicting is a body which contradicts the key
	conflicting map[string]any
	// response is the answer of the create
	response string
}

func done[T any](r op.Result[T]) (op.Status, map[string]any, bool, error) {
	return r.Status, r.Meta, r.DryRun, r.Err
}

var kases = []kase{
	{
		name: "users",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			return done(c.Users.Upsert(ctx, "ada", users.UpsertOptions{Body: v, KeepExisting: keep}))
		},
		object:      `{"id":"ada","userName":"ada","firstName":"Ada","enabled":true}`,
		same:        map[string]any{"firstName": "Ada", "enabled": true, "password": "pw-1", "sendPasswordResetEmail": true, "shouldResetPassword": true},
		change:      map[string]any{"firstName": "Grace", "password": "pw-1", "userName": "ada"},
		created:     `POST /user/t1/users {"firstName":"Grace","password":"pw-1","userName":"ada"}`,
		updated:     `PUT /user/t1/users/ada {"firstName":"Grace"}`,
		conflicting: map[string]any{"userName": "Ada"},
	},
	{
		name: "usergroups",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			return done(c.UserGroups.Upsert(ctx, usergroups.ByName("ops"), usergroups.UpsertOptions{Body: v, KeepExisting: keep}))
		},
		object:      `{"id":5,"name":"ops","description":"a"}`,
		same:        map[string]any{"description": "a"},
		change:      map[string]any{"description": "b", "name": "ops"},
		created:     `POST /user/t1/groups {"description":"b","name":"ops"}`,
		updated:     `PUT /user/t1/groups/5 {"description":"b","name":"ops"}`,
		conflicting: map[string]any{"name": "other"},
	},
	{
		name: "tenantoptions",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			return done(c.Tenants.Options.Upsert(ctx, "cat", "key", tenantoptions.UpsertOptions{Body: v, KeepExisting: keep}))
		},
		object:      `{"category":"cat","key":"key","value":"5"}`,
		same:        map[string]any{"value": 5},
		change:      map[string]any{"value": "6", "category": "cat", "key": "key"},
		created:     `POST /tenant/options {"category":"cat","key":"key","value":"6"}`,
		updated:     `PUT /tenant/options/cat/key {"value":"6"}`,
		conflicting: map[string]any{"key": "other"},
	},
	{
		name: "retentionrules",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			body := map[string]any{"dataType": "event", "type": "t"}
			for key, value := range v {
				body[key] = value
			}
			return done(c.RetentionRules.Upsert(ctx, retentionrules.UpsertOptions{Body: body, KeepExisting: keep}))
		},
		object:  `{"id":"7","self":"s","dataType":"EVENT","fragmentType":"*","type":"t","source":"*","maximumAge":30,"editable":true}`,
		same:    map[string]any{"maximumAge": "30", "editable": "true"},
		change:  map[string]any{"maximumAge": 60},
		created: `POST /retention/retentions {"dataType":"EVENT","fragmentType":"*","maximumAge":60,"source":"*","type":"t"}`,
		updated: `PUT /retention/retentions/7 {"dataType":"EVENT","editable":true,"fragmentType":"*","maximumAge":60,"source":"*","type":"t"}`,
	},
	{
		name: "applications",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			body := map[string]any{"key": "k"}
			for key, value := range v {
				body[key] = value
			}
			return done(c.Applications.Upsert(ctx, c.Applications.ByName("app", "HOSTED"), applications.UpsertOptions{Body: body, KeepExisting: keep}))
		},
		object:      `{"id":"3","name":"app","type":"HOSTED","key":"k","contextPath":"a","owner":{"tenant":{"id":"t1"}}}`,
		same:        map[string]any{"contextPath": "a", "type": "hosted"},
		change:      map[string]any{"contextPath": "b", "name": "app", "owner": map[string]any{}},
		created:     `POST /application/applications {"contextPath":"b","key":"k","name":"app","owner":{},"type":"HOSTED"}`,
		updated:     `PUT /application/applications/3 {"contextPath":"b","key":"k"}`,
		conflicting: map[string]any{"type": "EXTERNAL"},
	},
	{
		name: "remoteaccess",
		call: func(ctx context.Context, c *api.Client, keep bool, v map[string]any) (op.Status, map[string]any, bool, error) {
			body := map[string]any{"protocol": "SSH"}
			for key, value := range v {
				body[key] = value
			}
			return done(c.RemoteAccess.Configurations.Upsert(ctx, "9", "ssh", configurations.UpsertOptions{
				Body:            body,
				CreateFragments: []model.Fragment{model.Frag("hostname", "127.0.0.1")},
				KeepExisting:    keep,
			}))
		},
		object:      `{"id":"2","name":"ssh","protocol":"SSH","hostname":"h","port":22,"password":""}`,
		same:        map[string]any{"port": "22"},
		change:      map[string]any{"port": 23},
		created:     `POST /service/remoteaccess/devices/9/configurations {"hostname":"127.0.0.1","name":"ssh","port":23,"protocol":"SSH"}`,
		updated:     `PUT /service/remoteaccess/devices/9/configurations/2 {"hostname":"h","name":"ssh","port":23,"protocol":"SSH"}`,
		conflicting: map[string]any{"name": "other"},
	},
}

func newClient(t *testing.T, p http.Handler) *api.Client {
	t.Helper()
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	client, err := api.NewClient(api.ClientOptions{BaseURL: server.URL, Retry: &api.RetryOptions{Count: api.RetryNone}})
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	return client
}

func TestKeyedUpsert(t *testing.T) {
	for _, k := range kases {
		t.Run(k.name, func(t *testing.T) {
			run := func(t *testing.T, p *platform, keep bool, values map[string]any) (op.Status, map[string]any, bool, error) {
				return k.call(t.Context(), newClient(t, p), keep, values)
			}
			t.Run("create", func(t *testing.T) {
				p := &platform{response: k.response}
				status, meta, _, err := run(t, p, false, k.change)
				require.NoError(t, err)
				assert.Equal(t, op.StatusCreated, status)
				assert.Equal(t, false, meta["found"])
				assert.Equal(t, []string{k.created}, p.sent)
			})
			t.Run("unchanged", func(t *testing.T) {
				for _, values := range []map[string]any{k.same, nil} {
					p := &platform{found: []string{k.object}}
					status, meta, _, err := run(t, p, false, values)
					require.NoError(t, err)
					assert.Equal(t, op.StatusSkipped, status)
					assert.Equal(t, true, meta["found"])
					assert.Empty(t, p.sent)
				}
			})
			t.Run("update", func(t *testing.T) {
				p := &platform{found: []string{k.object}}
				status, meta, _, err := run(t, p, false, k.change)
				require.NoError(t, err)
				assert.Equal(t, op.StatusUpdated, status)
				assert.Equal(t, true, meta["found"])
				assert.Equal(t, []string{k.updated}, p.sent)
			})
			t.Run("keep existing", func(t *testing.T) {
				p := &platform{found: []string{k.object}}
				status, _, _, err := run(t, p, true, k.change)
				require.NoError(t, err)
				assert.Equal(t, op.StatusSkipped, status)
				assert.Empty(t, p.sent)
			})
			t.Run("lookup error", func(t *testing.T) {
				for _, code := range []int{http.StatusInternalServerError, http.StatusForbidden} {
					p := &platform{lookupStatus: code}
					status, _, _, err := run(t, p, false, k.change)
					assert.Error(t, err)
					assert.Equal(t, op.StatusFailed, status)
					assert.Empty(t, p.sent)
				}
			})
			t.Run("contradiction", func(t *testing.T) {
				if k.conflicting == nil {
					t.Skip("the key comes from the body")
				}
				p := &platform{found: []string{k.object}}
				_, _, _, err := run(t, p, false, k.conflicting)
				assert.ErrorContains(t, err, "another")
				assert.Empty(t, p.sent)
				assert.Empty(t, p.lookups)
			})
			t.Run("conflict, then found", func(t *testing.T) {
				p := &platform{conflict: true, raced: []string{k.object}}
				status, meta, _, err := run(t, p, false, k.change)
				require.NoError(t, err)
				assert.Equal(t, op.StatusUpdated, status)
				assert.Equal(t, true, meta["found"])
				assert.Equal(t, []string{k.created, k.updated}, p.sent)
			})
			t.Run("conflict, still not found", func(t *testing.T) {
				p := &platform{conflict: true}
				status, _, _, err := run(t, p, false, k.change)
				assert.ErrorIs(t, err, api.ErrConflict)
				assert.Equal(t, op.StatusFailed, status)
				assert.Len(t, p.sent, 1)
			})
			t.Run("dry run", func(t *testing.T) {
				for _, found := range [][]string{nil, {k.object}} {
					p := &platform{found: found}
					_, meta, dry, err := k.call(api.WithDryRun(t.Context(), true), newClient(t, p), false, k.change)
					require.NoError(t, err)
					assert.True(t, dry)
					assert.Equal(t, found != nil, meta["found"])
					assert.Empty(t, p.sent)
					assert.NotEmpty(t, p.lookups)
				}
			})
			t.Run("deferred", func(t *testing.T) {
				p := &platform{}
				client := newClient(t, p)
				_, _, _, err := k.call(api.WithDeferredExecution(t.Context(), true), client, false, k.change)
				require.NoError(t, err)
				assert.Empty(t, p.sent)
				assert.Empty(t, p.lookups)
			})
		})
	}
}

func TestKeyedUpsertAmbiguous(t *testing.T) {
	for _, k := range kases {
		if k.name != "retentionrules" && k.name != "applications" && k.name != "remoteaccess" && k.name != "tenants" {
			continue // the platform finds one by its name
		}
		t.Run(k.name, func(t *testing.T) {
			p := &platform{found: []string{k.object, strings.Replace(k.object, `"id":"`, `"id":"9`, 1)}}
			_, _, _, err := k.call(t.Context(), newClient(t, p), false, k.change)
			assert.True(t, api.IsAmbiguous(err), "%v", err)
			assert.Empty(t, p.sent)
		})
	}
}

// Nothing is created or updated for a key which is not exact.
func TestKeyedUpsertRefused(t *testing.T) {
	type call = func(context.Context, *api.Client) (op.Status, map[string]any, bool, error)
	user := func(name string) call {
		return func(ctx context.Context, c *api.Client) (op.Status, map[string]any, bool, error) {
			return done(c.Users.Upsert(ctx, name, users.UpsertOptions{}))
		}
	}
	group := func(name string) call {
		return func(ctx context.Context, c *api.Client) (op.Status, map[string]any, bool, error) {
			return done(c.UserGroups.Upsert(ctx, name, usergroups.UpsertOptions{}))
		}
	}
	option := func(category, key string) call {
		return func(ctx context.Context, c *api.Client) (op.Status, map[string]any, bool, error) {
			return done(c.Tenants.Options.Upsert(ctx, category, key, tenantoptions.UpsertOptions{}))
		}
	}
	rule := func(body map[string]any) call {
		return func(ctx context.Context, c *api.Client) (op.Status, map[string]any, bool, error) {
			return done(c.RetentionRules.Upsert(ctx, retentionrules.UpsertOptions{Body: body}))
		}
	}
	app := func(ref string, body map[string]any) call {
		return func(ctx context.Context, c *api.Client) (op.Status, map[string]any, bool, error) {
			return done(c.Applications.Upsert(ctx, ref, applications.UpsertOptions{Body: body}))
		}
	}
	config := func(device, name string, body map[string]any) call {
		return func(ctx context.Context, c *api.Client) (op.Status, map[string]any, bool, error) {
			return done(c.RemoteAccess.Configurations.Upsert(ctx, device, name, configurations.UpsertOptions{Body: body}))
		}
	}
	profile := func(ref string, body map[string]any) call {
		return func(ctx context.Context, c *api.Client) (op.Status, map[string]any, bool, error) {
			return done(c.DeviceProfiles.Upsert(ctx, ref, deviceprofiles.UpsertOptions{Body: body}))
		}
	}
	ssh := map[string]any{"protocol": "SSH"}

	for _, tt := range []struct {
		name  string
		call  call
		found []string
		want  string
	}{
		{name: "empty user", call: user(" "), want: "user name"},
		{name: "user wildcard", call: user("a*"), want: "wildcard"},
		{name: "user in another case", call: user("Ada"), found: []string{`{"id":"ada","userName":"ada"}`}, want: "another user"},
		{name: "empty group", call: group("name:"), want: "user group name"},
		{name: "group id", call: group("id:5"), want: "id cannot be used"},
		{name: "group wildcard", call: group("o*"), want: "wildcard"},
		{name: "group in another case", call: group("Ops"), found: []string{`{"id":5,"name":"ops"}`}, want: "another group"},
		{name: "empty category", call: option("", "k"), want: "category"},
		{name: "empty key", call: option("c", " "), want: "key"},
		{name: "another option", call: option("c", "K"), found: []string{`{"category":"c","key":"k"}`}, want: "another option"},
		{name: "rule without a data type", call: rule(map[string]any{"maximumAge": 1}), want: "dataType is required"},
		{name: "rule with an empty type", call: rule(map[string]any{"dataType": "EVENT", "type": ""}), want: "type is empty"},
		{name: "rule with a null source", call: rule(map[string]any{"dataType": "EVENT", "source": nil}), want: "source is empty"},
		{name: "application id", call: app("5", nil), want: "name:"},
		{name: "application wildcard", call: app("name:a*", nil), want: "wildcard"},
		{name: "application without a name", call: app("name:", nil), want: "application name"},
		{name: "new application without a key", call: app("name:a", map[string]any{"type": "HOSTED"}), want: "a name, a key and a type"},
		{name: "new application without a type", call: app("name:a", map[string]any{"key": "k"}), want: "a name, a key and a type"},
		{name: "application of another tenant", call: app("name:a", map[string]any{"key": "k"}), found: []string{`{"id":"3","name":"a","owner":{"tenant":{"id":"t0"}}}`}, want: "a name, a key and a type"},
		{name: "configuration without a device", call: config("", "n", ssh), want: "device is required"},
		{name: "configuration device wildcard", call: config("name:d*", "n", ssh), want: "wildcard"},
		{name: "configuration without a name", call: config("9", "", ssh), want: "configuration name"},
		{name: "configuration without a protocol", call: config("9", "n", nil), want: "protocol"},
		{name: "profile with another type", call: profile("name:p", map[string]any{"type": "other"}), want: "c8y_Profile"},
		{name: "profile wildcard", call: profile("name:p*", nil), want: "wildcard"},
		{name: "empty profile", call: profile("", nil), want: "upsert"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := &platform{found: tt.found}
			_, _, _, err := tt.call(t.Context(), newClient(t, p))
			assert.ErrorContains(t, err, tt.want)
			assert.Empty(t, p.sent)
		})
	}
}

// Values which the platform does not return are sent each time they are given.
func TestKeyedUpsertSecrets(t *testing.T) {
	p := &platform{found: []string{`{"id":"3","name":"a","type":"HOSTED","owner":{"tenant":{"id":"t1"}}}`}}
	res := newClient(t, p).Applications.Upsert(t.Context(), "name:a", applications.UpsertOptions{Body: map[string]any{"resourcesPassword": "s"}})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusUpdated, res.Status)

	p = &platform{found: []string{`{"category":"c","key":"credentials.k","value":"s"}`}}
	option := newClient(t, p).Tenants.Options.Upsert(t.Context(), "c", "credentials.k", tenantoptions.UpsertOptions{Body: map[string]any{"value": "s"}})
	require.NoError(t, option.Err)
	assert.Equal(t, op.StatusUpdated, option.Status)

	for _, body := range []map[string]any{
		{"protocol": "SSH", "password": "s"},
		{"protocol": "SSH", "privateKey": "s"},
		{"protocol": "SSH", "credentials": map[string]any{"password": "s"}},
	} {
		p = &platform{found: []string{`{"id":"2","name":"n","protocol":"SSH","credentials":{"password":"s"},"password":"s","privateKey":"s"}`}}
		config := newClient(t, p).RemoteAccess.Configurations.Upsert(t.Context(), "9", "n", configurations.UpsertOptions{Body: body})
		require.NoError(t, config.Err)
		assert.Equal(t, op.StatusUpdated, config.Status)
	}
}

// The platform adds a property to the customProperties of each user.
func TestUserUpsertIgnoresUserOrigin(t *testing.T) {
	for want, properties := range map[op.Status]map[string]any{
		op.StatusSkipped: {"a": "1"},
		op.StatusUpdated: {"b": "1"},
	} {
		p := &platform{found: []string{`{"id":"u","userName":"u","customProperties":{"a":"1","userOrigin":"BASIC"}}`}}
		res := newClient(t, p).Users.Upsert(t.Context(), "u", users.UpsertOptions{Body: map[string]any{"customProperties": properties}})
		require.NoError(t, res.Err)
		assert.Equal(t, want, res.Status)
	}
}

// The platform does not accept an update without the password or key.
func TestRemoteAccessUpsertNeedsTheSecret(t *testing.T) {
	cases := map[string]struct {
		current string // the credentials type of the existing configuration
		body    map[string]any
		want    op.Status // empty for an error
	}{
		"password missing":      {"USER_PASS", map[string]any{"port": 23}, ""},
		"password empty":        {"USER_PASS", map[string]any{"port": 23, "password": ""}, ""},
		"key missing":           {"KEY_PAIR", map[string]any{"port": 23}, ""},
		"new type, no password": {"NONE", map[string]any{"credentialsType": "USER_PASS"}, ""},
		"password given":        {"USER_PASS", map[string]any{"port": 23, "password": "s"}, op.StatusUpdated},
		"no change":             {"USER_PASS", map[string]any{"port": 22}, op.StatusSkipped},
		"secret not needed":     {"NONE", map[string]any{"port": 23}, op.StatusUpdated},
		"secret not needed now": {"USER_PASS", map[string]any{"credentialsType": "NONE"}, op.StatusUpdated},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := &platform{found: []string{`{"id":"2","name":"n","protocol":"SSH","port":22,"credentials":{"type":"` + tc.current + `","username":"u","password":"{cipher}1"}}`}}
			tc.body["protocol"] = "SSH"
			res := newClient(t, p).RemoteAccess.Configurations.Upsert(t.Context(), "9", "n", configurations.UpsertOptions{Body: tc.body})
			if tc.want == "" {
				require.Error(t, res.Err)
				assert.Empty(t, p.sent)
				return
			}
			require.NoError(t, res.Err)
			assert.Equal(t, tc.want, res.Status)
			for _, sent := range p.sent {
				assert.NotContains(t, sent, "{cipher}", "the encrypted value is not sent back")
				assert.Contains(t, sent, `"username":"u"`)
			}
		})
	}
}

// The rules and applications are read page by page.
func TestKeyedUpsertPages(t *testing.T) {
	var sent []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			sent = append(sent, r.Method+" "+r.URL.Path)
			_, _ = w.Write([]byte(`{"id":"1"}`))
			return
		}
		rule := `{"id":"1","dataType":"EVENT","fragmentType":"*","type":"*","source":"*"}`
		switch r.URL.Query().Get("currentPage") {
		case "", "1":
			_, _ = w.Write([]byte(`{"next":"` + server.URL + `/retention/retentions?currentPage=2","retentionRules":[` + rule + `]}`))
		case "2":
			_, _ = w.Write([]byte(`{"retentionRules":[` + strings.Replace(rule, `"id":"1"`, `"id":"2"`, 1) + `]}`))
		default:
			_, _ = w.Write([]byte(`{"retentionRules":[]}`))
		}
	}))
	defer server.Close()
	client, err := api.NewClient(api.ClientOptions{BaseURL: server.URL})
	require.NoError(t, err)
	res := client.RetentionRules.Upsert(t.Context(), retentionrules.UpsertOptions{Body: map[string]any{"dataType": "EVENT"}})
	assert.ErrorIs(t, res.Err, core.ErrAmbiguous)
	assert.Empty(t, sent)
}

func TestKeyedUpsertOfADeviceProfile(t *testing.T) {
	profile := `{"id":"4","name":"p","type":"c8y_Profile","c8y_Filter":{}}`
	call := func(p *platform, body map[string]any) (op.Status, error) {
		res := newClient(t, p).DeviceProfiles.Upsert(t.Context(), deviceprofiles.ByName("p"), deviceprofiles.UpsertOptions{Body: body})
		return res.Status, res.Err
	}

	p := &platform{}
	status, err := call(p, nil)
	require.NoError(t, err)
	assert.Equal(t, op.StatusCreated, status)
	assert.Equal(t, []string{`POST /inventory/managedObjects {"c8y_DeviceProfile":{},"c8y_Filter":{},"name":"p","type":"c8y_Profile"}`}, p.sent)

	p = &platform{found: []string{profile}}
	status, err = call(p, map[string]any{"type": "c8y_Profile"})
	require.NoError(t, err)
	assert.Equal(t, op.StatusSkipped, status)
	assert.Empty(t, p.sent)
}
