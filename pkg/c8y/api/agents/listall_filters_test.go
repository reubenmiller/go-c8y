package agents

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"resty.dev/v3"
)

// ListAll with a Type pages with the _id keyset inside the scoped query, also
// with the strategy id. Before, the plain parameter Type made the strategy id
// fail and auto fall back to offset.
func TestListAll_TypeKeepsTheKeyset(t *testing.T) {
	for _, strategy := range []pagination.StrategyKind{pagination.StrategyIDKeyset, pagination.StrategyAuto} {
		t.Run(string(strategy), func(t *testing.T) {
			var mu sync.Mutex
			var queries []map[string]string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				queries = append(queries, map[string]string{"query": r.URL.Query().Get("query"), "type": r.URL.Query().Get("type"), "currentPage": r.URL.Query().Get("currentPage")})
				n := len(queries)
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if n == 1 {
					_, _ = w.Write([]byte(`{"managedObjects":[{"id":"1"},{"id":"2"}],"statistics":{"pageSize":2}}`))
					return
				}
				_, _ = w.Write([]byte(`{"managedObjects":[{"id":"3"}],"statistics":{"pageSize":2}}`))
			}))
			defer ts.Close()
			svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})

			opt := ListOptions{Type: "c8y_Linux"}
			opt.Strategy, opt.PageSize = strategy, 2
			items, err := svc.ListAll(context.Background(), opt).Collect()
			require.NoError(t, err)
			assert.Len(t, items, 3)

			require.Len(t, queries, 2)
			assert.Contains(t, queries[1]["query"], "_id gt '2'")
			assert.Contains(t, queries[1]["query"], "type eq 'c8y_Linux'")
			assert.Empty(t, queries[1]["type"])
			assert.Empty(t, queries[1]["currentPage"])
		})
	}
}
