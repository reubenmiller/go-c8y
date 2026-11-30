package usergroups

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
)

// TestResolveID covers the forms of a group reference and the metadata of a
// lookup by name.
func TestResolveID(t *testing.T) {
	var lookups int
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/groupByName/nosuch") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"general/internalError","message":"not found"}`))
			return
		}
		lookups++
		_, _ = w.Write([]byte(`{"id":"42","name":"mygroup"}`))
	})
	defer closeFn()
	ctx := context.Background()

	for _, ref := range []string{"7", "id:7"} {
		meta := map[string]any{}
		got, err := svc.ResolveID(ctx, ref, meta)
		if err != nil || got != "7" || len(meta) != 0 || lookups != 0 {
			t.Errorf("ResolveID(%q) = %q, %v, meta=%v, lookups=%d, want 7 without a lookup", ref, got, err, meta, lookups)
		}
	}

	meta := map[string]any{}
	got, err := svc.ResolveID(ctx, "name:mygroup", meta)
	if err != nil || got != "42" {
		t.Fatalf("ResolveID(name) = %q, %v", got, err)
	}
	if meta["id"] != "42" || meta["name"] != "mygroup" || meta["source"] != "name" {
		t.Errorf("meta = %v", meta)
	}
	if got, err := svc.ResolveID(ctx, "name:mygroup", nil); err != nil || got != "42" {
		t.Errorf("ResolveID with nil meta = %q, %v", got, err)
	}

	_, err = svc.ResolveID(ctx, "name:nosuch", nil)
	var nameErr *core.NameNotFoundError
	if !errors.As(err, &nameErr) || nameErr.Resource != "user group" || nameErr.Name != "nosuch" || !core.IsLookupError(err) {
		t.Errorf("a name which matches nothing: err = %v", err)
	}

	for _, tc := range []struct{ ref, want string }{
		{"", "empty user group reference"},
		{"other:x", `unknown user group resolver scheme: "other"`},
	} {
		_, err := svc.ResolveID(ctx, tc.ref, nil)
		if err == nil || err.Error() != tc.want || !core.IsLookupError(err) {
			t.Errorf("ResolveID(%q) error = %v, want %q as a lookup error", tc.ref, err, tc.want)
		}
	}
}

// TestUpdateAndDeleteResolveNames verifies that Update and Delete accept a name
// reference, in the tenant of the options.
func TestUpdateAndDeleteResolveNames(t *testing.T) {
	var paths []string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(`{"id":"42","name":"mygroup"}`))
	})
	defer closeFn()
	ctx := context.Background()

	if res := svc.Update(ctx, UpdateOptions{Tenant: "t1", ID: ByName("mygroup")}, map[string]any{"description": "d"}); res.Err != nil {
		t.Fatalf("Update: %v", res.Err)
	}
	if res := svc.Delete(ctx, DeleteOptions{Tenant: "t1", ID: ByName("mygroup")}); res.Err != nil {
		t.Fatalf("Delete: %v", res.Err)
	}
	want := []string{
		"GET /user/t1/groupByName/mygroup", "PUT /user/t1/groups/42",
		"GET /user/t1/groupByName/mygroup", "DELETE /user/t1/groups/42",
	}
	if strings.Join(paths, "|") != strings.Join(want, "|") {
		t.Errorf("requests = %v, want %v", paths, want)
	}
}
