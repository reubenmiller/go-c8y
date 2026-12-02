package managedobjects

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocument_BodyOnlyIsUnchanged(t *testing.T) {
	m := map[string]any{"name": "a", "c8y_X": map[string]any{"n": 1}}
	got, err := CreateOptions{Body: m}.Document()
	require.NoError(t, err)
	assert.Equal(t, m, got)

	raw := json.RawMessage(`{ "name" : "a" }`)
	got, err = UpdateOptions{Body: raw}.Document()
	require.NoError(t, err)
	assert.Equal(t, raw, got, "the raw body keeps its bytes")

	got, err = CreateOptions{}.Document()
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestDocument_TypedFieldsOverBody(t *testing.T) {
	frag := model.Frag("c8y_IsDevice", map[string]any{})

	base := map[string]any{"name": "old", "keep": 1}
	got, err := CreateOptions{Body: base, Name: "new", Type: "c8y_Device", Fragments: []model.Fragment{frag}}.Document()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"name": "new", "type": "c8y_Device", "keep": float64(1), "c8y_IsDevice": map[string]any{}}, got)
	assert.Equal(t, map[string]any{"name": "old", "keep": 1}, base, "the Body of the caller is not changed")

	got, err = CreateOptions{Name: "only"}.Document()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"name": "only"}, got)

	got, err = UpdateOptions{Body: json.RawMessage(`{"name":"old","c8y_A":{"a":1}}`), Name: "new",
		Fragments: []model.Fragment{model.Frag("c8y_A", map[string]any{"b": 2})}}.Document()
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"new","c8y_A":{"a":1,"b":2}}`, string(got.(json.RawMessage)))
}

type seen struct {
	method, path, query string
	body                []byte
}

// recorder answers the requests with the response of fn and records them.
type recorder struct {
	mu   sync.Mutex
	seen []seen
}

func (r *recorder) handler(fn func(s seen) (int, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		q, _ := url.QueryUnescape(req.URL.RawQuery)
		s := seen{req.Method, req.URL.Path, q, body}
		r.mu.Lock()
		r.seen = append(r.seen, s)
		r.mu.Unlock()
		status, resp := fn(s)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(resp))
	}
}

func (r *recorder) count(method, path string) int {
	n := 0
	for _, s := range r.seen {
		if s.method == method && s.path == path {
			n++
		}
	}
	return n
}

// Create and Update send the same requests as before: the body of the Body.
func TestCreateUpdate_RequestEquality(t *testing.T) {
	rec := &recorder{}
	svc, closeFn := testService(rec.handler(func(s seen) (int, string) { return 200, `{"id":"7","name":"n"}` }))
	defer closeFn()

	body := `{"name":"n","type":"t","c8y_Extra":{"a":[1,2]}}`
	require.NoError(t, svc.Create(context.Background(), CreateOptions{Body: json.RawMessage(body)}).Err)
	require.NoError(t, svc.Update(context.Background(), "7", UpdateOptions{Body: json.RawMessage(body)}).Err)

	require.Len(t, rec.seen, 2)
	assert.Equal(t, "POST", rec.seen[0].method)
	assert.Equal(t, "/inventory/managedObjects", rec.seen[0].path)
	assert.JSONEq(t, body, string(rec.seen[0].body))
	assert.Equal(t, "PUT", rec.seen[1].method)
	assert.Equal(t, "/inventory/managedObjects/7", rec.seen[1].path)
	assert.JSONEq(t, body, string(rec.seen[1].body))

	// typed fields
	require.NoError(t, svc.Create(context.Background(), CreateOptions{Name: "dev", Type: "c8y_Device"}).Err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(rec.seen[2].body, &got))
	assert.Equal(t, map[string]any{"name": "dev", "type": "c8y_Device"}, got)
}

func TestGetOrCreate_ByNameFound(t *testing.T) {
	rec := &recorder{}
	svc, closeFn := testService(rec.handler(func(s seen) (int, string) {
		return 200, `{"managedObjects":[{"id":"5","name":"dev01","type":"c8y_Device"}]}`
	}))
	defer closeFn()

	res := svc.GetOrCreate(context.Background(), ByName("dev01"), CreateOptions{Name: "dev01", Type: "c8y_Device"})
	require.NoError(t, res.Err)
	assert.Equal(t, "5", res.Data.ID())
	assert.Equal(t, true, res.Meta["found"])
	require.Len(t, rec.seen, 1, "nothing is created")
	assert.Equal(t, "GET", rec.seen[0].method)
	assert.Contains(t, rec.seen[0].query, "name eq 'dev01'")
	assert.Contains(t, rec.seen[0].query, "type eq 'c8y_Device'", "the type of the options narrows the lookup")
}

func TestGetOrCreate_NotFoundSendsOneCreate(t *testing.T) {
	rec := &recorder{}
	svc, closeFn := testService(rec.handler(func(s seen) (int, string) {
		if s.method == "POST" {
			return 201, `{"id":"9","name":"dev01"}`
		}
		return 200, `{"managedObjects":[]}`
	}))
	defer closeFn()

	res := svc.GetOrCreate(context.Background(), ByQuery("has(c8y_IsDevice)"), CreateOptions{Body: map[string]any{"name": "dev01"}})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.Equal(t, false, res.Meta["found"])
	assert.Equal(t, 1, rec.count("POST", "/inventory/managedObjects"))
	assert.JSONEq(t, `{"name":"dev01"}`, string(rec.seen[len(rec.seen)-1].body))
}

func TestGetOrCreate_ByIDAndErrors(t *testing.T) {
	rec := &recorder{}
	svc, closeFn := testService(rec.handler(func(s seen) (int, string) {
		switch {
		case s.method == "GET" && s.path == "/inventory/managedObjects/404":
			return 404, `{"error":"inventory/Not Found","message":"gone"}`
		case s.method == "GET" && s.path == "/inventory/managedObjects/500":
			return 500, `{"error":"general/internal","message":"boom"}`
		case s.method == "GET":
			return 200, `{"id":"12"}`
		}
		return 201, `{"id":"13"}`
	}))
	defer closeFn()
	ctx := context.Background()

	assert.Equal(t, "12", svc.GetOrCreate(ctx, "12", CreateOptions{}).Data.ID())

	created := svc.GetOrCreate(ctx, "404", CreateOptions{Name: "x"})
	require.NoError(t, created.Err)
	assert.Equal(t, "13", created.Data.ID())

	failed := svc.GetOrCreate(ctx, "500", CreateOptions{Name: "x"})
	require.Error(t, failed.Err, "a failed lookup does not create")
	assert.Equal(t, 1, rec.count("POST", "/inventory/managedObjects"), "only the 404 created")

	assert.Error(t, svc.GetOrCreate(ctx, "", CreateOptions{}).Err)
	assert.Error(t, svc.GetOrCreate(ctx, "ext:onlytype", CreateOptions{}).Err)
}
