package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testclient"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
)

// tenantServer records the paths of the requests and answers every lookup with
// one user group and one trusted certificate.
func tenantServer(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/trusted-certificates") {
			_, _ = w.Write([]byte(`{"certificates":[{"name":"my-cert","fingerprint":"0123456789abcdef0123456789abcdef01234567"}],"statistics":{"currentPage":1,"pageSize":100}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"42","name":"mygroup"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), paths...)
	}
}

// TestResolveIDTenantFromContext checks that the resolvers which used a tenant
// parameter look the reference up in the tenant of the context (api.WithTenant)
// and in the tenant of the client when the context has none.
func TestResolveIDTenantFromContext(t *testing.T) {
	srv, paths := tenantServer(t)
	client := testclient.Must(api.ClientOptions{BaseURL: srv.URL, Auth: authentication.AuthOptions{Tenant: "t1", Username: "u", Password: "p", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}}})

	t.Run("user group", func(t *testing.T) {
		meta := map[string]any{}
		id, err := client.UserGroups.ResolveID(context.Background(), "name:mygroup", meta)
		if err != nil || id != "42" {
			t.Fatalf("ResolveID = %q, %v", id, err)
		}
		if meta["id"] != "42" || meta["name"] != "mygroup" || meta["source"] != "name" {
			t.Errorf("meta = %v", meta)
		}
		id, err = client.UserGroups.ResolveID(api.WithTenant(context.Background(), "t2"), "name:mygroup", nil)
		if err != nil || id != "42" {
			t.Fatalf("ResolveID in t2 = %q, %v", id, err)
		}
		got := paths()
		if len(got) != 2 || got[0] != "/user/t1/groupByName/mygroup" || got[1] != "/user/t2/groupByName/mygroup" {
			t.Errorf("paths = %v, want the client tenant t1 then the context tenant t2", got)
		}
	})

	t.Run("trusted certificate", func(t *testing.T) {
		before := len(paths())
		meta := map[string]any{}
		fp, err := client.TrustedCertificates.ResolveID(context.Background(), "name:my-cert", meta)
		if err != nil || fp != "0123456789abcdef0123456789abcdef01234567" {
			t.Fatalf("ResolveID = %q, %v", fp, err)
		}
		if meta["id"] != fp || meta["name"] != "my-cert" || meta["source"] != "name" {
			t.Errorf("meta = %v", meta)
		}
		if _, err := client.TrustedCertificates.ResolveID(api.WithTenant(context.Background(), "t2"), "my-cert", nil); err != nil {
			t.Fatalf("ResolveID in t2: %v", err)
		}
		got := paths()[before:]
		if len(got) != 2 || !strings.HasPrefix(got[0], "/tenant/tenants/t1/trusted-certificates") || !strings.HasPrefix(got[1], "/tenant/tenants/t2/trusted-certificates") {
			t.Errorf("paths = %v, want the client tenant t1 then the context tenant t2", got)
		}
	})

	t.Run("ids need no lookup", func(t *testing.T) {
		before := len(paths())
		if id, err := client.UserGroups.ResolveID(context.Background(), "77", nil); err != nil || id != "77" {
			t.Fatalf("user group id = %q, %v", id, err)
		}
		if id, err := client.TrustedCertificates.ResolveID(context.Background(), "id:abc", nil); err != nil || id != "abc" {
			t.Fatalf("certificate id = %q, %v", id, err)
		}
		if n := len(paths()) - before; n != 0 {
			t.Errorf("%d requests for plain ids, want 0", n)
		}
	})
}
