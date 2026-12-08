package managedobjects

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
)

// pageServer answers the pages of a managed object list: two items on the
// first page, one on the second and none after it. It records the query of
// every request.
func pageServer(t *testing.T) (*Service, func() []string, func()) {
	t.Helper()
	var mu sync.Mutex
	var queries []string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.RawQuery)
		n := len(queries)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch n {
		case 1:
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"1"},{"id":"2"}],"statistics":{"currentPage":1,"pageSize":2}}`))
		case 2:
			_, _ = w.Write([]byte(`{"managedObjects":[{"id":"3"}],"statistics":{"currentPage":1,"pageSize":2}}`))
		default:
			_, _ = w.Write([]byte(`{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":2}}`))
		}
	})
	get := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), queries...)
	}
	return svc, get, closeFn
}

// ListAll follows the _id keyset: the second page asks for the ids after the
// last id of the first page.
func TestListAll_KeysetAddsTheCursor(t *testing.T) {
	svc, queries, closeFn := pageServer(t)
	defer closeFn()

	opt := ListOptions{}
	opt.PageSize = 2
	items, err := svc.ListAll(context.Background(), opt).Collect()
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	q := queries()
	if len(q) < 2 {
		t.Fatalf("requests = %q, want at least two pages", q)
	}
	if strings.Contains(q[0], "_id+gt+%272%27") {
		t.Errorf("the first page has no cursor of the last id: %q", q[0])
	}
	if !strings.Contains(q[1], "_id+gt+%272%27") {
		t.Errorf("the second page asks for the ids after 2: %q", q[1])
	}
}

// With the offset strategy the pages have no cursor in the query.
func TestListAll_OffsetHasNoCursor(t *testing.T) {
	svc, queries, closeFn := pageServer(t)
	defer closeFn()

	opt := ListOptions{}
	opt.Strategy, opt.PageSize = pagination.StrategyOffset, 2
	if _, err := svc.ListAll(context.Background(), opt).Collect(); err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	for _, q := range queries() {
		if strings.Contains(q, "_id") {
			t.Errorf("an offset page has no _id cursor: %q", q)
		}
	}
}

// A strategy which does not apply to the inventory is an error, and no request is sent.
func TestListAll_RejectsTheTimeKeyset(t *testing.T) {
	svc, queries, closeFn := pageServer(t)
	defer closeFn()

	opt := ListOptions{}
	opt.Strategy = pagination.StrategyTimeKeyset
	if _, err := svc.ListAll(context.Background(), opt).Collect(); err == nil {
		t.Fatal("want an error for the time keyset")
	}
	if n := len(queries()); n != 0 {
		t.Errorf("%d requests sent, want none", n)
	}
}
