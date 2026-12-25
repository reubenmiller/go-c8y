package firmwareitems

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"resty.dev/v3"
)

func testService(handler http.HandlerFunc) (*Service, func()) {
	ts := httptest.NewServer(handler)
	return newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)}), ts.Close
}

// TestCreateRawPassesBodyThrough verifies CreateRaw POSTs the pre-built body to
// the managed objects endpoint unchanged.
func TestCreateRawPassesBodyThrough(t *testing.T) {
	var gotBody map[string]any
	var gotPath, gotMethod string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotMethod = r.Method
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1","type":"c8y_Firmware","name":"linux"}`))
	})
	defer closeFn()

	body := map[string]any{"type": "c8y_Firmware", "name": "linux", "c8y_Global": map[string]any{}}
	res := svc.Create(context.Background(), CreateOptions{Body: body})
	if res.Err != nil {
		t.Fatalf("Create: %v", res.Err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/inventory/managedObjects" {
		t.Errorf("path = %q, want /inventory/managedObjects", gotPath)
	}
	if gotBody["name"] != "linux" || gotBody["type"] != "c8y_Firmware" {
		t.Errorf("body = %v, want name/type passthrough", gotBody)
	}
	if res.Data.ID() != "1" {
		t.Errorf("id = %q, want 1", res.Data.ID())
	}
}

// TestListForwardsQueryAndGetOptions verifies the extra raw Query filter is
// ANDed with the firmware type/name scoping and the GetOptions detail flags
// reach the request.
func TestListForwardsQueryAndGetOptions(t *testing.T) {
	var rawQuery, withChildren string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		rawQuery, _ = url.QueryUnescape(r.URL.RawQuery)
		withChildren = r.URL.Query().Get("withChildren")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"managedObjects":[]}`))
	})
	defer closeFn()

	opt := ListOptions{Name: "linux", DeviceType: "c8y_Linux", Query: "has(c8y_Firmware)"}
	opt.WithChildren = true
	if res := svc.List(context.Background(), opt); res.Err != nil {
		t.Fatalf("List: %v", res.Err)
	}
	for _, want := range []string{"type eq 'c8y_Firmware'", "name eq 'linux'", "c8y_Filter.type eq 'c8y_Linux'", "has(c8y_Firmware)"} {
		if !strings.Contains(rawQuery, want) {
			t.Errorf("query = %q, want it to contain %q", rawQuery, want)
		}
	}
	if withChildren != "true" {
		t.Errorf("withChildren = %q, want true", withChildren)
	}
}

// TestCreateBodyWithTypedFields verifies a Body is sent as it is (no type or
// c8y_Global added) and the typed fields which are set go over it.
func TestCreateBodyWithTypedFields(t *testing.T) {
	var bodies []map[string]any
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1"}`))
	})
	defer closeFn()

	if res := svc.Create(context.Background(), CreateOptions{Body: map[string]any{"name": "linux"}}); res.Err != nil {
		t.Fatalf("Create: %v", res.Err)
	}
	if len(bodies[0]) != 1 || bodies[0]["name"] != "linux" {
		t.Errorf("body = %v, want exactly the Body", bodies[0])
	}

	opt := CreateOptions{Body: json.RawMessage(`{"name":"linux"}`), Description: "d", DeviceType: "c8y_Linux"}
	if res := svc.Create(context.Background(), opt); res.Err != nil {
		t.Fatalf("Create: %v", res.Err)
	}
	if bodies[1]["description"] != "d" || bodies[1]["name"] != "linux" || bodies[1]["c8y_Filter"] == nil {
		t.Errorf("body = %v, want the typed fields over the Body", bodies[1])
	}
}

// TestUpsertLinksUploadedBinaryAsChildAddition verifies that the upsert of an
// existing firmware item with a file assigns the uploaded binary to the item
// as a child addition (an existing managed object), and does not create a new
// managed object from the binary id.
func TestUpsertLinksUploadedBinaryAsChildAddition(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fw.bin")
	if err := os.WriteFile(file, []byte("firmware"), 0o600); err != nil {
		t.Fatal(err)
	}

	var calls []string
	var additionBody string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/inventory/managedObjects/10":
			_, _ = w.Write([]byte(`{"id":"10","type":"c8y_Firmware","name":"linux"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/inventory/binaries":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"77","self":"https://example.com/inventory/binaries/77"}`))
		case r.URL.Path == "/inventory/managedObjects/10/childAdditions":
			b, _ := io.ReadAll(r.Body)
			additionBody = string(b)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPut && r.URL.Path == "/inventory/managedObjects/10":
			_, _ = w.Write([]byte(`{"id":"10","type":"c8y_Firmware","name":"linux"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	defer closeFn()

	res := svc.Upsert(context.Background(), "10", UpsertOptions{CreateOptions: CreateOptions{Name: "linux", File: UploadFileOptions{FilePath: file}}})
	if res.Err != nil {
		t.Fatalf("Upsert: %v", res.Err)
	}
	if want := "POST /inventory/managedObjects/10/childAdditions"; !slices.Contains(calls, want) {
		t.Fatalf("calls = %v, want %q", calls, want)
	}
	if !strings.Contains(additionBody, `"id":"77"`) {
		t.Errorf("childAdditions body = %q, want a reference to the binary id 77", additionBody)
	}
	if slices.Contains(calls, "POST /inventory/managedObjects") {
		t.Errorf("a managed object was created from the binary id: %v", calls)
	}
}
