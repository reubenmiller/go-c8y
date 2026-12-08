package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func eventsListBody(t *testing.T, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return retryOptionsClient(t, srv, &RetryOptions{Count: RetryNone})
}

func TestTotals_PageWithoutTotals(t *testing.T) {
	client := eventsListBody(t, `{"events":[],"statistics":{"pageSize":5,"currentPage":1}}`)
	result := client.Events.List(context.Background(), events.ListOptions{})
	require.NoError(t, result.Err)

	n, ok := result.Meta.TotalElements()
	assert.False(t, ok)
	assert.Zero(t, n)
	n, ok = result.Meta.TotalPages()
	assert.False(t, ok)
	assert.Zero(t, n)
}

func TestTotals_PageWithATotalOfZero(t *testing.T) {
	client := eventsListBody(t, `{"events":[],"statistics":{"pageSize":5,"currentPage":1,"totalPages":0}}`)
	result := client.Events.List(context.Background(), events.ListOptions{})
	require.NoError(t, result.Err)

	n, ok := result.Meta.TotalPages()
	assert.True(t, ok)
	assert.Zero(t, n)
	_, ok = result.Meta.TotalElements()
	assert.False(t, ok)
}

func TestTotals_IteratorBeforeAndAfterThePreview(t *testing.T) {
	client := eventsListBody(t, `{"events":[],"statistics":{"pageSize":1,"currentPage":1,"totalElements":7,"totalPages":7}}`)
	it := client.Events.ListAll(context.Background(), events.ListOptions{})

	_, ok := it.TotalCount()
	assert.False(t, ok)

	require.NoError(t, it.Preview())
	n, ok := it.TotalCount()
	assert.True(t, ok)
	assert.Equal(t, int64(7), n)
}
