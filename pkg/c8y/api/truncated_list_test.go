package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// closeDelimited answers with body and no length, so that the client can only
// tell the end of the body by the end of the connection.
func closeDelimited(t *testing.T, w http.ResponseWriter, body string) {
	conn, buf, err := w.(http.Hijacker).Hijack()
	require.NoError(t, err)
	defer conn.Close()
	_, _ = io.WriteString(buf, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nConnection: close\r\n\r\n"+body)
	_ = buf.Flush()
}

// A list which was cut off is an error, not a shorter list.
func TestList_TruncatedPageIsAnError(t *testing.T) {
	const whole = `{"managedObjects":[{"id":"1"},{"id":"2"}],"next":"x","statistics":{"currentPage":1,"pageSize":2}}`
	const half = `{"managedObjects":[{"id":"3"},{"id":"4"},{"i`

	for name, pages := range map[string][]string{
		"first page":  {half},
		"second page": {whole, half},
		"empty body":  {""},
	} {
		t.Run(name, func(t *testing.T) {
			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := pages[min(requests, len(pages)-1)]
				requests++
				closeDelimited(t, w, body)
			}))
			defer srv.Close()
			c, err := api.NewClient(api.ClientOptions{BaseURL: srv.URL, Retry: &api.RetryOptions{Count: api.RetryNone, WaitMin: time.Millisecond}})
			require.NoError(t, err)

			opt := managedobjects.ListOptions{PaginationOptions: pagination.PaginationOptions{PageSize: 2}}
			var ids []string
			var errs []error
			for item, err := range c.ManagedObjects.ListAll(context.Background(), opt).Items() {
				if err != nil {
					errs = append(errs, err)
					continue
				}
				ids = append(ids, item.ID())
			}
			require.Len(t, errs, 1, "ids: %v", ids)
			assert.ErrorIs(t, errs[0], core.ErrInvalidResponse)
			assert.Len(t, ids, 2*(len(pages)-1))

			if len(pages) == 1 {
				assert.ErrorIs(t, c.ManagedObjects.List(context.Background(), opt).Err, core.ErrInvalidResponse)
			}
		})
	}
}

// An answer without a body on purpose is not a cut off list: a write without an
// Accept header, 204, and a length of 0.
func TestList_EmptyAnswerIsNotAnError(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		call   func(c *api.Client) error
	}{
		"write without Accept": {http.StatusCreated, func(c *api.Client) error {
			ctx := api.WithNoAccept(context.Background(), true)
			return c.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []any{}}}).Err
		}},
		"list with 204": {http.StatusNoContent, func(c *api.Client) error {
			return c.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err
		}},
		"list with a length of 0": {http.StatusOK, func(c *api.Client) error {
			return c.ManagedObjects.List(context.Background(), managedobjects.ListOptions{}).Err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()
			c, err := api.NewClient(api.ClientOptions{BaseURL: srv.URL})
			require.NoError(t, err)
			require.NoError(t, tc.call(c))
		})
	}
}
