package managedobjects

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// upsertServer answers like an inventory with the objects of the arguments. A
// lookup by name or query returns list, the identity "c8y_Serial/known" is the
// object 5 and any other identity does not exist.
func upsertServer(object, list string) func(seen) (int, string) {
	return func(s seen) (int, string) {
		switch {
		case s.method == "GET" && strings.HasPrefix(s.path, "/identity/externalIds/"):
			if strings.HasSuffix(s.path, "/known") {
				return 200, `{"externalId":"known","type":"c8y_Serial","managedObject":{"id":"5"}}`
			}
			return 404, `{"error":"identity/Not Found","message":"no identity"}`
		case s.method == "GET" && s.path == "/inventory/managedObjects":
			return 200, `{"managedObjects":` + list + `}`
		case s.method == "GET" && s.path == "/inventory/managedObjects/5":
			return 200, object
		case s.method == "GET":
			return 404, `{"error":"inventory/Not Found","message":"gone"}`
		case s.method == "PUT":
			return 200, `{"id":"5","updated":true}`
		}
		return 201, `{"id":"9"}`
	}
}

func writes(rec *recorder) (out []seen) {
	for _, s := range rec.seen {
		if s.method != "GET" {
			out = append(out, s)
		}
	}
	return out
}

func TestUpsert(t *testing.T) {
	const device = `{"id":"5","name":"dev01","type":"t1","c8y_IsDevice":{},"c8y_Hardware":{"model":"m1","serialNumber":"s1"},"count":1}`
	const group = `{"id":"5","name":"dev01","c8y_IsDeviceGroup":{}}`
	const one = `[{"id":"5","name":"dev01"}]`

	tests := []struct {
		name   string
		ref    string
		opt    UpsertOptions
		object string
		list   string

		status  op.Status
		write   string // method and path of the only write, or ""
		body    string
		wantErr string
		is      error
	}{
		{name: "created by external id in one request", ref: ByExternalID("c8y_Serial", "new"), list: `[]`,
			opt:    UpsertOptions{Name: "dev02", CreateFragments: []model.Fragment{model.Frag("c8y_IsDevice", map[string]any{})}},
			status: op.StatusCreated, write: "POST /inventory/managedObjects",
			body: `{"name":"dev02","c8y_IsDevice":{},"externalIds":[{"type":"c8y_Serial","externalId":"new"}]}`},
		{name: "updated by external id without the create fragments", ref: ByExternalID("c8y_Serial", "known"), object: device,
			opt:    UpsertOptions{Type: "t2", CreateFragments: []model.Fragment{model.Frag("c8y_IsDevice", map[string]any{})}},
			status: op.StatusUpdated, write: "PUT /inventory/managedObjects/5", body: `{"type":"t2"}`},
		{name: "renamed by external id", ref: ByExternalID("c8y_Serial", "known"), object: device,
			opt: UpsertOptions{Name: "other"}, status: op.StatusUpdated, write: "PUT /inventory/managedObjects/5", body: `{"name":"other"}`},
		{name: "created by name gets the name", ref: ByName("dev01"), list: `[]`,
			opt: UpsertOptions{Type: "t1"}, status: op.StatusCreated, write: "POST /inventory/managedObjects", body: `{"name":"dev01","type":"t1"}`},
		{name: "a value without a scheme is a name", ref: "dev01", list: `[]`,
			status: op.StatusCreated, write: "POST /inventory/managedObjects", body: `{"name":"dev01"}`},
		{name: "unchanged", ref: ByName("dev01"), object: device, list: one,
			opt:    UpsertOptions{Body: json.RawMessage(`{"name":"dev01","type":"t1","count":1.0,"c8y_Hardware":{"serialNumber":"s1","model":"m1"},"missing":null}`)},
			status: op.StatusSkipped},
		{name: "read only fields are no change", ref: ByName("dev01"), object: device, list: one,
			opt:    UpsertOptions{Body: map[string]any{"id": "77", "lastUpdated": "x", "type": "t1"}},
			status: op.StatusSkipped},
		{name: "a missing nested key is a change", ref: ByName("dev01"), object: device, list: one,
			opt:    UpsertOptions{Body: map[string]any{"c8y_Hardware": map[string]any{"model": "m1"}}},
			status: op.StatusUpdated, write: "PUT /inventory/managedObjects/5", body: `{"c8y_Hardware":{"model":"m1"}}`},
		{name: "null removes a fragment", ref: ByName("dev01"), object: device, list: one,
			opt:    UpsertOptions{Body: map[string]any{"c8y_Hardware": nil}},
			status: op.StatusUpdated, write: "PUT /inventory/managedObjects/5", body: `{"c8y_Hardware":null}`},
		{name: "keep existing", ref: ByName("dev01"), object: device, list: one,
			opt: UpsertOptions{Type: "t2", KeepExisting: true}, status: op.StatusSkipped},
		{name: "keep existing creates a missing one", ref: ByName("dev01"), list: `[]`,
			opt: UpsertOptions{KeepExisting: true}, status: op.StatusCreated, write: "POST /inventory/managedObjects", body: `{"name":"dev01"}`},
		{name: "updated by id", ref: "5", object: device,
			opt: UpsertOptions{Name: "other"}, status: op.StatusUpdated, write: "PUT /inventory/managedObjects/5", body: `{"name":"other"}`},

		// nothing is sent
		{name: "an unknown id is not created", ref: "12345", opt: UpsertOptions{Name: "x"}, wantErr: `upsert "12345"`},
		{name: "a query without a match is not created", ref: ByQuery("type eq 'x'"), list: `[]`, opt: UpsertOptions{Name: "x"}, wantErr: `upsert "query:`},
		{name: "another name", ref: ByName("dev01"), object: device, list: one, opt: UpsertOptions{Name: "dev02"}, wantErr: "another name (dev02)"},
		{name: "a null name", ref: ByName("dev01"), object: device, list: one, opt: UpsertOptions{Body: map[string]any{"name": nil}}, wantErr: "another name"},
		{name: "a wildcard", ref: ByName("dev*"), object: device, list: one, wantErr: "wildcard"},
		{name: "two matches", ref: ByName("dev01"), object: device, list: `[{"id":"5"},{"id":"6"}]`, opt: UpsertOptions{Type: "x"}, wantErr: "ambiguous"},
		{name: "empty", ref: " ", wantErr: "empty", is: core.ErrEmptyID},
		{name: "empty name", ref: "name:", wantErr: "empty", is: core.ErrEmptyID},
		{name: "blank name", ref: "name: ", wantErr: "empty", is: core.ErrEmptyID},
		{name: "empty id", ref: "id:", wantErr: "empty", is: core.ErrEmptyID},
		{name: "empty external id", ref: "ext:c8y_Serial: ", wantErr: "empty", is: core.ErrEmptyID},
		{name: "external id without a type", ref: "ext:abc", wantErr: "expected ext:type:externalId"},
		{name: "external id of a group", ref: ByDeviceExternalID("c8y_Serial", "known"), object: group,
			opt: UpsertOptions{Type: "x"}, wantErr: `upsert "ext:c8y_Serial:known"`, is: core.ErrWrongKind},
		{name: "the body is a list", ref: ByName("dev01"), opt: UpsertOptions{Body: json.RawMessage(`[]`)}, wantErr: "JSON object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &recorder{}
			svc, closeFn := testService(rec.handler(upsertServer(tt.object, tt.list)))
			defer closeFn()

			res := svc.Upsert(context.Background(), tt.ref, tt.opt)
			sent := writes(rec)
			if tt.wantErr != "" {
				require.ErrorContains(t, res.Err, tt.wantErr)
				if tt.is != nil {
					require.ErrorIs(t, res.Err, tt.is)
				}
				assert.Empty(t, sent, "nothing is changed")
				return
			}
			require.NoError(t, res.Err)
			assert.Equal(t, tt.status, res.Status)
			assert.Equal(t, tt.status != op.StatusCreated, res.Meta["found"])
			if tt.write == "" {
				assert.Empty(t, sent)
				assert.Equal(t, "5", res.Data.ID())
				return
			}
			require.Len(t, sent, 1)
			assert.Equal(t, tt.write, sent[0].method+" "+sent[0].path)
			assert.JSONEq(t, tt.body, string(sent[0].body))
		})
	}
}

// Another client creates the object between the lookup and the create.
func TestUpsert_ExternalIDConflictUpdatesTheExisting(t *testing.T) {
	rec := &recorder{}
	lookups := 0
	svc, closeFn := testService(rec.handler(func(s seen) (int, string) {
		switch {
		case s.method == "GET" && strings.HasPrefix(s.path, "/identity/"):
			if lookups++; lookups == 1 {
				return 404, `{"error":"identity/Not Found"}`
			}
			return 200, `{"managedObject":{"id":"5"}}`
		case s.method == "POST":
			return 409, `{"error":"identity/Duplicate"}`
		case s.method == "PUT":
			return 200, `{"id":"5","type":"t2"}`
		}
		return 200, `{"id":"5","type":"t1"}`
	}))
	defer closeFn()

	res := svc.Upsert(context.Background(), ByExternalID("c8y_Serial", "A"), UpsertOptions{Type: "t2"})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusUpdated, res.Status)
	assert.Equal(t, 1, rec.count("PUT", "/inventory/managedObjects/5"))
}

func TestUpsert_FailedLookupSendsNothing(t *testing.T) {
	for _, ref := range []string{"name:a", "ext:t:a", "query:x eq 1", "5"} {
		rec := &recorder{}
		svc, closeFn := testService(rec.handler(func(seen) (int, string) {
			return 403, `{"error":"security/Forbidden","message":"no"}`
		}))
		res := svc.Upsert(context.Background(), ref, UpsertOptions{Type: "t"})
		closeFn()
		require.Error(t, res.Err, ref)
		assert.Empty(t, writes(rec), ref)
	}
}

func TestEqualJSON(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{`1`, `1.0`, true}, {`100`, `1e2`, true}, {`9007199254740993`, `9007199254740992`, false},
		{`"1"`, `1`, false}, {`{}`, `{}`, true}, {`{}`, `null`, false}, {`null`, `{}`, false}, {`[1,2]`, `[2,1]`, false},
		{`{"a":null}`, `{}`, false}, {`true`, `true`, true}, {`[{"a":1}]`, `[{"a":1.0}]`, true},
	} {
		a, err := decodeObject(json.RawMessage(`{"v":` + tt.a + `}`))
		require.NoError(t, err)
		b, err := decodeObject(json.RawMessage(`{"v":` + tt.b + `}`))
		require.NoError(t, err)
		assert.Equal(t, tt.want, equalJSON(a["v"], b["v"]), "%s and %s", tt.a, tt.b)
	}
}
