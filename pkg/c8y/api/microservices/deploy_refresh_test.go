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

// TestDeployReturnsTheUploadedVersion verifies that the result of a deploy
// with a zip file is the microservice after the upload, and that a failure to
// read it does not turn a finished deployment into an error.
func TestDeployReturnsTheUploadedVersion(t *testing.T) {
	const (
		existing = `{"applications":[{"id":"5","name":"my-svc","type":"MICROSERVICE"}]}`
		missing  = `{"applications":[]}`
		before   = `{"id":"5","name":"my-svc","activeVersionId":"100","manifest":{"version":"0.15.0"}}`
		after    = `{"id":"5","name":"my-svc","activeVersionId":"101","manifest":{"version":"0.15.1"}}`
	)
	cases := []struct {
		name        string
		listBody    string
		failRefresh bool
		wantStatus  op.Status
		wantVersion string
		wantActive  string
		wantGets    int
	}{
		{name: "existing", listBody: existing, wantStatus: op.StatusUpdated, wantVersion: "0.15.1", wantActive: "101", wantGets: 2},
		{name: "new", listBody: missing, wantStatus: op.StatusCreated, wantVersion: "0.15.1", wantActive: "101", wantGets: 1},
		{name: "existing, refresh fails", listBody: existing, failRefresh: true, wantStatus: op.StatusUpdated, wantVersion: "0.15.0", wantActive: "100", wantGets: 2},
		{name: "new, refresh fails", listBody: missing, failRefresh: true, wantStatus: op.StatusCreated, wantGets: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "my-svc.zip")
			if err := os.WriteFile(file, []byte("PK\x03\x04 dummy zip"), 0o600); err != nil {
				t.Fatal(err)
			}
			gets := 0
			uploaded := false
			svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/application/applications":
					_, _ = w.Write([]byte(tc.listBody))
				case r.Method == http.MethodGet && r.URL.Path == "/application/applications/5":
					gets++
					switch {
					case uploaded && tc.failRefresh:
						w.WriteHeader(http.StatusForbidden)
						_, _ = w.Write([]byte(`{"error":"security/Forbidden","message":"Access is denied"}`))
					case uploaded:
						_, _ = w.Write([]byte(after))
					default:
						_, _ = w.Write([]byte(before))
					}
				case r.Method == http.MethodPost && r.URL.Path == "/application/applications":
					w.WriteHeader(http.StatusCreated)
					_, _ = w.Write([]byte(`{"id":"5","name":"my-svc"}`))
				case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/binaries"):
					uploaded = true
					_, _ = w.Write([]byte(`{"id":"101"}`))
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			})
			defer closeFn()

			res := svc.Deploy(context.Background(), "", "", DeployOptions{File: file, SkipSubscription: true})
			if res.Err != nil {
				t.Fatalf("Deploy: %v", res.Err)
			}
			if !uploaded {
				t.Error("the binary was not uploaded")
			}
			if res.Status != tc.wantStatus {
				t.Errorf("status = %s, want %s", res.Status, tc.wantStatus)
			}
			if got := res.Data.Get("manifest.version").String(); got != tc.wantVersion {
				t.Errorf("manifest.version = %q, want %q", got, tc.wantVersion)
			}
			if got := res.Data.Get("activeVersionId").String(); got != tc.wantActive {
				t.Errorf("activeVersionId = %q, want %q", got, tc.wantActive)
			}
			if gets != tc.wantGets {
				t.Errorf("get requests = %d, want %d", gets, tc.wantGets)
			}
		})
	}
}
