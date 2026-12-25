package devices

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"resty.dev/v3"
)

func newTestService() *Service {
	return newService(&httpcore.Service{
		Client: resty.New().SetBaseURL("https://example.cumulocity.com"),
	})
}

func TestCreateTokenB(t *testing.T) {
	t.Skip("Create a temp cert key pair")
	s := newTestService()
	s.svc.Client.SetCertificateFromFile("todo.crt", "todo.key")
	req := s.createAccessTokenB()

	certChain := req.Request.Header.Get(types.HeaderSSLCertificateChain)
	assert.NotEmpty(t, certChain)
	assert.Equal(t, "example.cumulocity.com:8443", req.URL().Host)
	assert.Equal(t, apiDeviceControlAccessToken, req.URL().Path)
}

// GetOrCreate creates a device with the c8y_IsDevice fragment, once.
func TestGetOrCreateAddsDeviceFragment(t *testing.T) {
	var posts []map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			posts = append(posts, body)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"3","name":"dev01"}`))
			return
		}
		_, _ = w.Write([]byte(`{"managedObjects":[]}`))
	}))
	defer ts.Close()
	s := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})

	opt := CreateOptions{Name: "dev01", Body: map[string]any{"c8y_Hardware": map[string]any{"serialNumber": "1"}}}
	res := s.GetOrCreate(context.Background(), managedobjects.ByName("dev01"), opt)
	assert.NoError(t, res.Err)
	assert.Len(t, posts, 1)
	assert.Equal(t, "dev01", posts[0]["name"])
	assert.Equal(t, map[string]any{}, posts[0]["c8y_IsDevice"])
	assert.NotNil(t, posts[0]["c8y_Hardware"])
	assert.Empty(t, opt.Fragments, "the options of the caller are not changed")
}

func TestUpsertOnlyMatchesDevices(t *testing.T) {
	var created map[string]any
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_ = json.NewDecoder(r.Body).Decode(&created)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"9"}`))
			return
		}
		query = r.URL.Query().Get("q") + r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"managedObjects":[]}`))
	}))
	defer server.Close()

	svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(server.URL)})
	result := svc.Upsert(context.Background(), "name:dev01", UpsertOptions{Type: "t1"})
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if result.Status != op.StatusCreated {
		t.Errorf("status: %s", result.Status)
	}
	if !strings.Contains(query, "c8y_IsDevice") {
		t.Errorf("the lookup is not limited to devices: %s", query)
	}
	if _, ok := created["c8y_IsDevice"]; !ok || created["name"] != "dev01" || created["type"] != "t1" {
		t.Errorf("created: %v", created)
	}
}
