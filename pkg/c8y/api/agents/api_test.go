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
