package agents

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"resty.dev/v3"
)

func TestRefConstructors(t *testing.T) {
	if got := ByID("123"); got != "123" {
		t.Errorf("ByID = %q, want 123", got)
	}
	if got := ByName("My Agent"); got != "name:My Agent" {
		t.Errorf("ByName = %q, want name:My Agent", got)
	}
}

func TestScopeToAgents(t *testing.T) {
	tests := []struct {
		name   string
		filter string
		want   string
	}{
		{"empty", "", "$filter=has(com_cumulocity_model_Agent)"},
		{"with filter", "(name eq 'foo')", "$filter=has(com_cumulocity_model_Agent) and (name eq 'foo')"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScopeToAgents(tt.filter); got != tt.want {
				t.Errorf("ScopeToAgents(%q) = %q, want %q", tt.filter, got, tt.want)
			}
		})
	}
}

// Create adds the agent fragments to a map body, also when it is built from the
// typed fields of the options.
func TestCreateAddsAgentFragments(t *testing.T) {
	var posts []map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		posts = append(posts, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"3"}`))
	}))
	defer ts.Close()
	svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})

	for _, opt := range []CreateOptions{
		{Body: map[string]any{"name": "a1"}},
		{Name: "a1"},
	} {
		if res := svc.Create(context.Background(), opt); res.Err != nil {
			t.Fatalf("Create: %v", res.Err)
		}
	}
	for _, body := range posts {
		if body["name"] != "a1" || body[FragmentIsAgent] == nil || body[FragmentIsDevice] == nil {
			t.Errorf("body = %v, want name and the agent fragments", body)
		}
	}
}

// GetOrCreate with an ext: reference looks the external id up and, when it is
// not found, creates an agent (device and agent fragments) and binds the id.
func TestGetOrCreateExternalIDCreatesAnAgent(t *testing.T) {
	var created map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/identity/externalIds/c8y_Serial/A1":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"general/internalError","message":"not found"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/inventory/managedObjects":
			_ = json.NewDecoder(r.Body).Decode(&created)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"7","name":"A1"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer ts.Close()
	svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})

	res := svc.GetOrCreate(context.Background(), "ext:c8y_Serial:A1", CreateOptions{Name: "A1"})
	if res.Err != nil {
		t.Fatalf("GetOrCreate: %v", res.Err)
	}
	if res.Data.ID() != "7" {
		t.Errorf("id = %q, want 7", res.Data.ID())
	}
	for _, fragment := range []string{FragmentIsDevice, FragmentIsAgent} {
		if _, ok := created[fragment]; !ok {
			t.Errorf("created body %v has no %s", created, fragment)
		}
	}
	if ids, _ := created["externalIds"].([]any); len(ids) != 1 {
		t.Errorf("created body %v does not bind the external id", created)
	}
}
