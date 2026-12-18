package softwareversions

import (
	"context"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
)

// lookupRequest is the query and page size of one request of a service.
type lookupRequest struct{ query, pageSize string }

func record(into *[]lookupRequest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		*into = append(*into, lookupRequest{query: q.Get("query"), pageSize: q.Get("pageSize")})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"managedObjects":[]}`))
	}
}

// TestListQueryLeavesOutPatches pins the exact query of every list form:
// not(has(c8y_Patch)) follows the type term, and a Query is added, not
// replacing it.
func TestListQueryLeavesOutPatches(t *testing.T) {
	const head = "$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch))"
	const tail = " $orderby=c8y_Software.version,creationTime"
	tests := []struct {
		name string
		opt  ListOptions
		want string
	}{
		{"all software", ListOptions{}, head + tail},
		{"no version", ListOptions{SoftwareID: "12345"}, head + " and bygroupid(12345)" + tail},
		{"version", ListOptions{SoftwareID: "12345", Version: "1.0.0"}, head + " and (c8y_Software.version eq '1.0.0') and bygroupid(12345)" + tail},
		{"version and query", ListOptions{SoftwareID: "12345", Version: "1.0.0", Query: "(name eq 'x')"}, head + " and (c8y_Software.version eq '1.0.0') and (name eq 'x') and bygroupid(12345)" + tail},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []lookupRequest
			svc, closeFn := testService(record(&got))
			defer closeFn()
			if res := svc.List(context.Background(), tc.opt); res.Err != nil {
				t.Fatalf("List: %v", res.Err)
			}
			if len(got) != 1 || got[0].query != tc.want {
				t.Errorf("query = %+v, want %q", got, tc.want)
			}
		})
	}
}

// TestByVersionLookupLeavesOutPatches pins the lookup of a version number: the
// same query as the list with Version, with the page size of the lookup mode.
func TestByVersionLookupLeavesOutPatches(t *testing.T) {
	const want = "$filter=(type eq 'c8y_SoftwareBinary') and not(has(c8y_Patch)) and (c8y_Software.version eq '1.0.1') and bygroupid(12345) $orderby=c8y_Software.version,creationTime"
	for mode, pageSize := range map[types.NameLookup]string{types.NameLookupStrict: "2", types.NameLookupFirstMatch: "1"} {
		var got []lookupRequest
		svc, closeFn := testService(record(&got))
		defer closeFn()
		ctx := contexthelpers.WithNameLookup(context.Background(), mode)
		_, err := svc.ResolveID(ctx, ByVersion("1.0.1", "12345"), nil)
		if err == nil {
			t.Errorf("mode %v: a lookup with no match must fail", mode)
		}
		if len(got) != 1 || got[0].query != want || got[0].pageSize != pageSize {
			t.Errorf("mode %v: request = %+v, want query %q and pageSize %s", mode, got, want, pageSize)
		}
	}
}
