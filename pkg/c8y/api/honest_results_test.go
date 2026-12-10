package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingServer answers every request with the status and body of reply and
// records the requests it gets.
type recordingServer struct {
	mu       sync.Mutex
	requests []string
	reply    func(r *http.Request) (int, string)
}

func (s *recordingServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

func newRecordingClient(t *testing.T, reply func(r *http.Request) (int, string)) (*api.Client, *recordingServer) {
	t.Helper()
	rs := &recordingServer{reply: reply}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rs.mu.Lock()
		rs.requests = append(rs.requests, r.Method+" "+r.URL.Path)
		rs.mu.Unlock()
		status, body := rs.reply(r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: ts.URL,
		Auth: authentication.AuthOptions{
			Tenant: "t100", Username: "user", Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	require.NoError(t, err)
	return client, rs
}

// A dry run is pure (rule: result-semantics): nothing is sent, the result is
// Skipped, DryRun is true and Request holds the request. The value of a create
// has the placeholder id core.DryRunID, not an id of the platform.
func TestDryRunIsPure(t *testing.T) {
	client, srv := newRecordingClient(t, func(*http.Request) (int, string) {
		return http.StatusOK, `{"id":"real"}`
	})
	ctx := api.WithDryRun(context.Background(), true)

	created := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "dev01"}})
	require.NoError(t, created.Err)
	assert.Equal(t, op.StatusSkipped, created.Status)
	assert.Equal(t, core.DryRunID, created.Data.ID())
	assert.True(t, created.DryRun)
	require.NotNil(t, created.Request)
	assert.Equal(t, http.MethodPost, created.Request.Method)

	updated := client.ManagedObjects.Update(ctx, "5", managedobjects.UpdateOptions{Body: map[string]any{"name": "x"}})
	require.NoError(t, updated.Err)
	assert.Equal(t, op.StatusSkipped, updated.Status)
	assert.True(t, updated.DryRun)
	assert.Equal(t, http.MethodPut, updated.Request.Method)

	deleted := client.ManagedObjects.Delete(ctx, "5", managedobjects.DeleteOptions{})
	require.NoError(t, deleted.Err)
	assert.Equal(t, op.StatusSkipped, deleted.Status)
	assert.True(t, deleted.DryRun)
	assert.Equal(t, http.MethodDelete, deleted.Request.Method)

	listed := client.ManagedObjects.List(ctx, managedobjects.ListOptions{})
	require.NoError(t, listed.Err)
	assert.Equal(t, op.StatusSkipped, listed.Status)
	assert.True(t, listed.DryRun)
	assert.Zero(t, listed.Data.Length())
	assert.Equal(t, http.MethodGet, listed.Request.Method)

	assert.Empty(t, srv.seen(), "a dry run sends no request")
}

// Mock responses are a separate switch: with both, Data holds the mock
// response and the result is still marked as a dry run.
func TestDryRunWithMockResponses(t *testing.T) {
	client, srv := newRecordingClient(t, func(*http.Request) (int, string) {
		return http.StatusOK, `{}`
	})
	ctx := api.WithMockResponses(api.WithDryRun(context.Background(), true), true)

	created := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "dev01"}})
	require.NoError(t, created.Err)
	assert.NotEmpty(t, created.Data.ID(), "the mock response")
	assert.True(t, created.DryRun)
	assert.Equal(t, http.MethodPost, created.Request.Method)
	assert.Empty(t, srv.seen())
}

// A result of mock responses without a dry run is not a dry run.
func TestMockResponsesAlone(t *testing.T) {
	client, _ := newRecordingClient(t, func(*http.Request) (int, string) { return http.StatusOK, `{}` })
	res := client.ManagedObjects.Get(api.WithMockResponses(context.Background(), true), "5", managedobjects.GetOptions{})
	require.NoError(t, res.Err)
	assert.False(t, res.DryRun)
}

// Rule R10: a missing resource is an error, and the caller opts in to an
// idempotent delete.
func TestDeleteOfAMissingEvent(t *testing.T) {
	client, _ := newRecordingClient(t, func(*http.Request) (int, string) {
		return http.StatusNotFound, `{"error":"general/notFound","message":"gone"}`
	})

	res := client.Events.Delete(context.Background(), "999", events.DeleteOptions{})
	require.Error(t, res.Err)
	assert.True(t, api.IsNotFound(res.Err))
	assert.Equal(t, op.StatusFailed, res.Status)
	assert.Equal(t, http.StatusNotFound, res.HTTPStatus)

	ignored := client.Events.Delete(context.Background(), "999", events.DeleteOptions{}).IgnoreNotFound()
	require.NoError(t, ignored.Err)
	assert.Equal(t, op.StatusSkipped, ignored.Status)
	assert.Equal(t, http.StatusNotFound, ignored.HTTPStatus)
	assert.True(t, ignored.Idempotent)
}

// A reference which matches nothing is a lookup error, no DELETE is sent, and
// IgnoreNotFound accepts it too.
func TestDeleteByANameWhichMatchesNothing(t *testing.T) {
	client, srv := newRecordingClient(t, func(r *http.Request) (int, string) {
		if r.Method == http.MethodGet {
			return http.StatusOK, `{"managedObjects":[],"statistics":{"currentPage":1,"pageSize":5}}`
		}
		return http.StatusNoContent, ``
	})

	res := client.ManagedObjects.Delete(context.Background(), "name:gone", managedobjects.DeleteOptions{})
	require.Error(t, res.Err)
	assert.True(t, api.IsNotFound(res.Err))
	for _, r := range srv.seen() {
		assert.NotContains(t, r, "DELETE", "no DELETE is sent for a name which matches nothing")
	}

	ignored := res.IgnoreNotFound()
	require.NoError(t, ignored.Err)
	assert.Equal(t, op.StatusSkipped, ignored.Status)
}

// A 409 on create is an error, and IgnoreConflict gives a duplicate.
func TestIdentityCreateOfAnExistingExternalID(t *testing.T) {
	client, _ := newRecordingClient(t, func(*http.Request) (int, string) {
		return http.StatusConflict, `{"error":"general/conflict","message":"exists"}`
	})

	res := client.Identity.Create(context.Background(), "5", identity.CreateOptions{ExternalID: "ext1", Type: "c8y_Serial"})
	require.Error(t, res.Err)
	assert.Equal(t, http.StatusConflict, res.HTTPStatus)
	assert.True(t, api.IsConflict(res.Err))

	ignored := res.IgnoreConflict()
	require.NoError(t, ignored.Err)
	assert.Equal(t, op.StatusDuplicate, ignored.Status)
	assert.True(t, ignored.Idempotent)
}

// Any other status stays an error, whatever the caller ignores.
func TestIgnoreNotFoundKeepsOtherErrors(t *testing.T) {
	client, _ := newRecordingClient(t, func(*http.Request) (int, string) {
		return http.StatusForbidden, `{"error":"general/forbidden","message":"no"}`
	})
	res := client.Events.Delete(context.Background(), "1", events.DeleteOptions{}).IgnoreNotFound().IgnoreConflict()
	require.Error(t, res.Err)
	assert.Equal(t, http.StatusForbidden, res.HTTPStatus)
}
