package certificateauthority

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

func testService(handler http.HandlerFunc) (*Service, func()) {
	ts := httptest.NewServer(handler)
	return newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)}), ts.Close
}

const fingerprintA = "0123456789abcdef0123456789abcdef01234567"

// TestGet verifies the CA lookup filters by certificateAuthority and does not
// leak the Tenant option into the query parameters.
func TestGet(t *testing.T) {
	var gotPath string
	var gotQuery url.Values
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"certificates":[{"fingerprint":"` + fingerprintA + `","name":"CA Certificate"}]}`))
	})
	defer closeFn()

	res := svc.Get(context.Background(), GetOptions{Tenant: "t123"})
	if res.Err != nil {
		t.Fatalf("Get: %v", res.Err)
	}
	if !strings.HasSuffix(gotPath, "/tenant/tenants/t123/trusted-certificates") {
		t.Errorf("path = %q, want .../tenant/tenants/t123/trusted-certificates", gotPath)
	}
	if got := gotQuery.Get("certificateAuthority"); got != "true" {
		t.Errorf("certificateAuthority query param = %q, want \"true\"", got)
	}
	if gotQuery.Has("Tenant") {
		t.Errorf("query = %q, Tenant must not leak into query parameters", gotQuery.Encode())
	}
	if res.Data.Fingerprint() != fingerprintA {
		t.Errorf("fingerprint = %q, want %q", res.Data.Fingerprint(), fingerprintA)
	}
}

// caServer answers the CA lookup with one certificate and records the other
// requests.
type caServer struct {
	requests []string
	bodies   []string
	conflict bool
}

func (c *caServer) handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodGet:
		_, _ = w.Write([]byte(`{"certificates":[{"fingerprint":"` + fingerprintA + `","status":"ENABLED","autoRegistrationEnabled":true}]}`))
		return
	case r.Method == http.MethodPost && c.conflict:
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"conflict","message":"exists"}`))
	case r.Method == http.MethodPost:
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"fingerprint":"` + fingerprintA + `","status":"ENABLED","autoRegistrationEnabled":true}`))
	default:
		_, _ = w.Write([]byte(`{"fingerprint":"` + fingerprintA + `","status":"DISABLED","autoRegistrationEnabled":false}`))
	}
	c.requests = append(c.requests, r.Method+" "+r.URL.Path)
	c.bodies = append(c.bodies, string(body))
}

func TestUpdate(t *testing.T) {
	ca := &caServer{}
	svc, closeFn := testService(ca.handler)
	defer closeFn()

	res := svc.Update(context.Background(), UpdateOptions{Tenant: "t123", Body: map[string]any{"status": "DISABLED"}})
	if res.Err != nil {
		t.Fatalf("Update: %v", res.Err)
	}
	if len(ca.requests) != 1 || ca.requests[0] != "PUT /tenant/tenants/t123/trusted-certificates/"+fingerprintA {
		t.Errorf("requests = %v", ca.requests)
	}
	if !strings.Contains(ca.bodies[0], `"status":"DISABLED"`) {
		t.Errorf("body = %s", ca.bodies[0])
	}
}

func TestCreate_AppliesSettingsThatDiffer(t *testing.T) {
	disabled := false
	ca := &caServer{}
	svc, closeFn := testService(ca.handler)

	res := svc.Create(context.Background(), CreateOptions{Tenant: "t123", AutoRegistrationEnabled: &disabled})
	closeFn()
	if res.Err != nil {
		t.Fatalf("Create: %v", res.Err)
	}
	want := []string{"POST /certificate-authority", "PUT /tenant/tenants/t123/trusted-certificates/" + fingerprintA}
	if strings.Join(ca.requests, ",") != strings.Join(want, ",") {
		t.Errorf("requests = %v, want %v", ca.requests, want)
	}
	if !strings.Contains(ca.bodies[1], `"autoRegistrationEnabled":false`) || strings.Contains(ca.bodies[1], "status") {
		t.Errorf("update body = %s", ca.bodies[1])
	}
}

// A 409 is an error (rule R10); the caller opts in with IgnoreConflict.
func TestCreate_ConflictIsAnError(t *testing.T) {
	ca := &caServer{conflict: true}
	svc, closeFn := testService(ca.handler)
	defer closeFn()

	res := svc.Create(context.Background(), CreateOptions{Tenant: "t123"})
	if res.Err == nil || res.HTTPStatus != http.StatusConflict {
		t.Fatalf("Create: err=%v status=%d, want the 409 error", res.Err, res.HTTPStatus)
	}
	if got := strings.Join(ca.requests, ","); got != "POST /certificate-authority" {
		t.Errorf("requests = %s, want only the create", got)
	}
	if ignored := res.IgnoreConflict(); ignored.Err != nil || ignored.Status != "Duplicate" {
		t.Errorf("IgnoreConflict: err=%v status=%s", ignored.Err, ignored.Status)
	}
}

// GetOrCreate returns the existing certificate authority after a 409, and
// applies the settings which differ.
func TestGetOrCreate_AppliesSettingsToTheExisting(t *testing.T) {
	disabled := false
	ca := &caServer{conflict: true}
	svc, closeFn := testService(ca.handler)
	defer closeFn()

	res := svc.GetOrCreate(context.Background(), CreateOptions{Tenant: "t123", AutoRegistrationEnabled: &disabled})
	if res.Err != nil {
		t.Fatalf("GetOrCreate: %v", res.Err)
	}
	want := []string{"POST /certificate-authority", "PUT /tenant/tenants/t123/trusted-certificates/" + fingerprintA}
	if strings.Join(ca.requests, ",") != strings.Join(want, ",") {
		t.Errorf("requests = %v, want %v", ca.requests, want)
	}
	if !strings.Contains(ca.bodies[1], `"autoRegistrationEnabled":false`) {
		t.Errorf("update body = %s", ca.bodies[1])
	}
}

func TestCreate_NoUpdateWhenSettingsMatch(t *testing.T) {
	enabled := true
	ca := &caServer{}
	svc, closeFn := testService(ca.handler)
	defer closeFn()

	res := svc.Create(context.Background(), CreateOptions{Status: "enabled", AutoRegistrationEnabled: &enabled})
	if res.Err != nil {
		t.Fatalf("Create: %v", res.Err)
	}
	if len(ca.requests) != 1 {
		t.Errorf("requests = %v, want only the POST", ca.requests)
	}
}

func TestGet_NotFoundIsAnAPIError(t *testing.T) {
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"certificates":[]}`))
	})
	defer closeFn()

	res := svc.Get(context.Background(), GetOptions{Tenant: "t123"})
	if !core.ErrHasStatus(res.Err, http.StatusNotFound) {
		t.Fatalf("Get without a CA: err = %#v, want a 404 core.Error", res.Err)
	}
	if !strings.Contains(res.Err.Error(), "no certificate authority found") {
		t.Errorf("message = %q", res.Err.Error())
	}
	if res.Status != op.StatusFailed || res.HTTPStatus != http.StatusNotFound || res.Retryable {
		t.Errorf("Status = %s, HTTPStatus = %d, Retryable = %v, want Failed, 404, false", res.Status, res.HTTPStatus, res.Retryable)
	}
	if res.Attempts != 1 {
		t.Errorf("Attempts = %d, want the attempts of the list call (1)", res.Attempts)
	}
}

// Without a CA, Delete is the not-found error of the lookup, with the Failed
// status, and the caller opts in with IgnoreNotFound.
func TestDelete_NoCAIsNotFound(t *testing.T) {
	var requests []string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"certificates":[]}`))
	})
	defer closeFn()

	res := svc.Delete(context.Background(), DeleteOptions{Tenant: "t123"})
	if !core.ErrHasStatus(res.Err, http.StatusNotFound) || res.Status != op.StatusFailed || res.HTTPStatus != http.StatusNotFound {
		t.Fatalf("Delete without a CA: err = %v, Status = %s, HTTPStatus = %d", res.Err, res.Status, res.HTTPStatus)
	}
	if res.Attempts != 1 {
		t.Errorf("Attempts = %d, want 1", res.Attempts)
	}
	ignored := res.IgnoreNotFound()
	if ignored.Err != nil || ignored.Status != op.StatusSkipped {
		t.Errorf("IgnoreNotFound: err = %v, Status = %s, want Skipped", ignored.Err, ignored.Status)
	}
	if len(requests) != 1 {
		t.Errorf("requests = %v, want only the lookup", requests)
	}
}

// With a CA, Delete removes it by its fingerprint.
func TestDelete_ByFingerprint(t *testing.T) {
	var requests []string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"certificates":[{"fingerprint":"` + fingerprintA + `"}]}`))
	})
	defer closeFn()

	res := svc.Delete(context.Background(), DeleteOptions{Tenant: "t123"})
	if res.Err != nil {
		t.Fatalf("Delete: %v", res.Err)
	}
	want := "DELETE /tenant/tenants/t123/trusted-certificates/" + fingerprintA
	if len(requests) != 2 || requests[1] != want {
		t.Errorf("requests = %v, want the lookup and %q", requests, want)
	}
}
