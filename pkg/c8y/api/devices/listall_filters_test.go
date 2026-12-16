package devices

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

// recordedPages serves two pages (two items, then one) and records the query
// of every request.
func recordedPages(t *testing.T) (*Service, func() []map[string]string) {
	t.Helper()
	var mu sync.Mutex
	var got []map[string]string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		params := map[string]string{}
		for k := range r.URL.Query() {
			params[k] = r.URL.Query().Get(k)
		}
		got = append(got, params)
		n := len(got)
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
	}))
	t.Cleanup(ts.Close)
	svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})
	return svc, func() []map[string]string {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]string(nil), got...)
	}
}

// ListAll with a device query (q) pages with the _id keyset inside q, as the
// CLI v2.59.0 did, with the strategy id and with auto. Before, the strategy id
// failed with "cannot be combined with plain filter parameters" because q
// counted as a plain filter.
func TestListAll_QueryPagesByKeyset(t *testing.T) {
	for _, strategy := range []pagination.StrategyKind{pagination.StrategyIDKeyset, pagination.StrategyAuto} {
		t.Run(string(strategy), func(t *testing.T) {
			svc, requests := recordedPages(t)
			opt := ListOptions{Query: "$filter=(name eq 'x')"}
			opt.Strategy, opt.PageSize = strategy, 2
			items, err := svc.ListAll(context.Background(), opt).Collect()
			require.NoError(t, err)
			assert.Len(t, items, 3)

			reqs := requests()
			require.GreaterOrEqual(t, len(reqs), 2)
			assert.Equal(t, "$filter=(_id gt '0' and (name eq 'x')) $orderby=_id asc", reqs[0]["q"])
			assert.Equal(t, "$filter=(_id gt '2' and (name eq 'x')) $orderby=_id asc", reqs[1]["q"])
			for _, r := range reqs {
				assert.NotContains(t, r, "currentPage", "the keyset sends no page number")
			}
		})
	}
}

// Type and FragmentType are folded into q by List, so the keyset keeps them.
func TestListAll_TypeAndFragmentTypeStayInTheKeysetQuery(t *testing.T) {
	svc, requests := recordedPages(t)
	opt := ListOptions{Query: "$filter=(name eq 'x')", Type: "c8y_Linux", FragmentType: "c8y_Fragment"}
	opt.Strategy, opt.PageSize = pagination.StrategyIDKeyset, 2
	_, err := svc.ListAll(context.Background(), opt).Collect()
	require.NoError(t, err)

	reqs := requests()
	require.GreaterOrEqual(t, len(reqs), 2)
	q := reqs[1]["q"]
	assert.Contains(t, q, "_id gt '2'")
	assert.Contains(t, q, "type eq 'c8y_Linux'")
	assert.Contains(t, q, "has(c8y_Fragment)")
	assert.NotContains(t, reqs[1], "type")
	assert.NotContains(t, reqs[1], "fragmentType")
}

// A single page with a q stays an offset page: no keyset in q.
func TestList_QueryStaysOnTheOffsetPage(t *testing.T) {
	svc, requests := recordedPages(t)
	opt := ListOptions{Query: "$filter=(name eq 'x') $orderby=name"}
	opt.PageSize, opt.CurrentPage = 2, 3
	require.NoError(t, svc.List(context.Background(), opt).Err)

	reqs := requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, "$filter=(name eq 'x') $orderby=name", reqs[0]["q"])
	assert.Equal(t, "3", reqs[0]["currentPage"])
}
