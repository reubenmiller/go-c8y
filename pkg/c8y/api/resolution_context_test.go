package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A request hook can tell the lookup of a name from the request of the call
func Test_IsResolutionContext_InRequestHook(t *testing.T) {
	var mu sync.Mutex
	lookups := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(`{"managedObjects":[{"id":"12"}]}`))
	}))
	defer server.Close()

	ctx := WithRequestHook(context.Background(), func(req *http.Request) error {
		mu.Lock()
		defer mu.Unlock()
		lookups[req.Method] = IsResolutionContext(req.Context())
		return nil
	})
	client, err := NewClient(ClientOptions{BaseURL: server.URL})
	require.NoError(t, err)
	res := client.Events.DeleteMany(ctx, events.DeleteManyOptions{Source: "name:device01"})
	require.NoError(t, res.Err)

	assert.Equal(t, map[string]bool{http.MethodGet: true, http.MethodDelete: false}, lookups)
	assert.False(t, IsResolutionContext(ctx))
	assert.True(t, IsResolutionContext(ResolutionContext(ctx)))
}
