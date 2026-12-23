package configurations

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"resty.dev/v3"
)

func testService(handler http.HandlerFunc) (*Service, func()) {
	ts := httptest.NewServer(handler)
	return newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)}, nil), ts.Close
}

// TestList verifies the device-scoped collection path and that a plain JSON
// array body (as the remoteaccess microservice returns) is plucked into items.
func TestList(t *testing.T) {
	var gotMethod, gotPath string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"1","name":"telnet","protocol":"TELNET"},{"id":"2","name":"webssh","protocol":"SSH"}]`))
	})
	defer closeFn()

	res := svc.List(context.Background(), "d1", ListOptions{})
	if res.Err != nil {
		t.Fatalf("List: %v", res.Err)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method = %q, want GET", gotMethod)
	}
	if gotPath != "/service/remoteaccess/devices/d1/configurations" {
		t.Errorf("path = %q, want /service/remoteaccess/devices/d1/configurations", gotPath)
	}
	var n int
	for cfg, err := range res.Items() {
		if err != nil {
			t.Fatalf("Items: %v", err)
		}
		n++
		if cfg.ID() == "" || cfg.Name() == "" {
			t.Errorf("item %d missing id/name: %s", n, cfg.Raw())
		}
	}
	if n != 2 {
		t.Errorf("item count = %d, want 2", n)
	}
}

func TestGet(t *testing.T) {
	var gotMethod, gotPath string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"7","name":"telnet"}`))
	})
	defer closeFn()

	res := svc.Get(context.Background(), "d1", "7", GetOptions{})
	if res.Err != nil {
		t.Fatalf("Get: %v", res.Err)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method = %q, want GET", gotMethod)
	}
	if gotPath != "/service/remoteaccess/devices/d1/configurations/7" {
		t.Errorf("path = %q, want .../configurations/7", gotPath)
	}
	if got := res.Data.ID(); got != "7" {
		t.Errorf("id = %q, want 7", got)
	}
}

func TestCreatePassesBodyThrough(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"9","name":"telnet"}`))
	})
	defer closeFn()

	body := json.RawMessage(`{"name":"telnet","hostname":"127.0.0.1","port":23,"protocol":"TELNET"}`)
	res := svc.Create(context.Background(), "d1", CreateOptions{Body: body})
	if res.Err != nil {
		t.Fatalf("Create: %v", res.Err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/service/remoteaccess/devices/d1/configurations" {
		t.Errorf("path = %q, want .../configurations", gotPath)
	}
	if !strings.Contains(gotBody, `"protocol":"TELNET"`) || !strings.Contains(gotBody, `"name":"telnet"`) {
		t.Errorf("body not passed through verbatim: %q", gotBody)
	}
}

func TestUpdatePassesBodyThrough(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"7","name":"renamed"}`))
	})
	defer closeFn()

	body := json.RawMessage(`{"name":"renamed"}`)
	res := svc.Update(context.Background(), "d1", "7", UpdateOptions{Body: body})
	if res.Err != nil {
		t.Fatalf("Update: %v", res.Err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %q, want PUT", gotMethod)
	}
	if gotPath != "/service/remoteaccess/devices/d1/configurations/7" {
		t.Errorf("path = %q, want .../configurations/7", gotPath)
	}
	if !strings.Contains(gotBody, `"name":"renamed"`) {
		t.Errorf("body not passed through: %q", gotBody)
	}
}

func TestDelete(t *testing.T) {
	var gotMethod, gotPath string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	defer closeFn()

	res := svc.Delete(context.Background(), "d1", "7", DeleteOptions{})
	if res.Err != nil {
		t.Fatalf("Delete: %v", res.Err)
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotPath != "/service/remoteaccess/devices/d1/configurations/7" {
		t.Errorf("path = %q, want .../configurations/7", gotPath)
	}
}

// TestResolveIDPlainID verifies a plain id passes through with no HTTP call.
func TestResolveIDPlainID(t *testing.T) {
	var called bool
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	defer closeFn()

	got, err := svc.ResolveID(context.Background(), "d1", "42", nil)
	if err != nil {
		t.Fatalf("ResolveID: %v", err)
	}
	if got != "42" {
		t.Errorf("id = %q, want 42", got)
	}
	if called {
		t.Error("plain id should not trigger a list lookup")
	}
}

// TestResolveIDByName verifies a name reference lists the device's
// configurations and returns the id of the exact match, not of a configuration
// whose name differs only in the case.
func TestResolveIDByName(t *testing.T) {
	var listPath string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		listPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"1","name":"webssh"},{"id":"2","name":"WebSSH"},{"id":"3","name":"name:webssh"}]`))
	})
	defer closeFn()

	got, err := svc.ResolveID(context.Background(), "d1", "name:WebSSH", nil)
	if err != nil {
		t.Fatalf("ResolveID: %v", err)
	}
	if got != "2" {
		t.Errorf("id = %q, want 2", got)
	}
	if got, err := svc.ResolveID(context.Background(), "d1", "name:name:webssh", nil); err != nil || got != "3" {
		t.Errorf("name with a prefix: id = %q, %v, want 3", got, err)
	}
	if got, err := svc.ResolveID(context.Background(), "d1", "name:WEBSSH", nil); err == nil {
		t.Errorf("other case: id = %q, want an error", got)
	}
	if listPath != "/service/remoteaccess/devices/d1/configurations" {
		t.Errorf("list path = %q, want device-scoped configurations", listPath)
	}

	if _, err := svc.ResolveID(context.Background(), "d1", "name:missing", nil); err == nil {
		t.Error("expected error for an unknown configuration name")
	}
}
