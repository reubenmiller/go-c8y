package microservices

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// TestDeployAlreadySubscribed verifies that redeploying an already subscribed
// microservice succeeds: the subscribe step opts in to ignoring the 409.
func TestDeployAlreadySubscribed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "my-svc.zip")
	if err := os.WriteFile(file, []byte("PK\x03\x04 dummy zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	subscribes := 0
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/application/applications":
			_, _ = w.Write([]byte(`{"applications":[{"id":"5","name":"my-svc","type":"MICROSERVICE"}],"statistics":{"currentPage":1,"pageSize":1}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/application/applications/5":
			_, _ = w.Write([]byte(`{"id":"5","name":"my-svc","key":"my-svc","self":"https://x/application/applications/5"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/binaries"):
			_, _ = w.Write([]byte(`{"id":"bin1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/tenant/tenants/t100/applications":
			subscribes++
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"general/conflict","message":"already subscribed"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	defer closeFn()

	res := svc.Deploy(context.Background(), "", "", DeployOptions{File: file, Tenant: "t100"})
	if res.Err != nil {
		t.Fatalf("Deploy: %v", res.Err)
	}
	if res.Status != op.StatusUpdated {
		t.Errorf("status = %s, want %s", res.Status, op.StatusUpdated)
	}
	if subscribes != 1 {
		t.Errorf("subscribe requests = %d, want 1", subscribes)
	}
}

// TestSubscribeAndUnsubscribeReturnTheStatus verifies direct calls return the
// 409 and the 404 as errors (rule R10), and that the caller opts in with
// IgnoreConflict and IgnoreNotFound.
func TestSubscribeAndUnsubscribeReturnTheStatus(t *testing.T) {
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	defer closeFn()

	sub := svc.Subscribe(context.Background(), "t100", "https://x/application/applications/5")
	if sub.Err == nil || sub.HTTPStatus != http.StatusConflict {
		t.Errorf("Subscribe returned %v for 409, want an error", sub.Err)
	}
	if res := sub.IgnoreConflict(); res.Err != nil || res.Status != op.StatusDuplicate {
		t.Errorf("IgnoreConflict: err=%v status=%s", res.Err, res.Status)
	}
	unsub := svc.Unsubscribe(context.Background(), "t100", "5", UnsubscribeOptions{})
	if unsub.Err == nil {
		t.Error("Unsubscribe returned no error for 404")
	}
	if res := unsub.IgnoreNotFound(); res.Err != nil || res.Status != op.StatusSkipped {
		t.Errorf("IgnoreNotFound: err=%v status=%s", res.Err, res.Status)
	}
}
