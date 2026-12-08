package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// SetDebug and SetDebugWithAuth are safe to call while requests are in flight.
// Run with -race.
func TestSetDebugConcurrentWithRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"managedObjects":[]}`))
	}))
	t.Cleanup(srv.Close)

	client := mustNewClient(ClientOptions{
		BaseURL: srv.URL,
		Auth:    authentication.AuthOptions{Username: "u", Password: "p", Tenant: "t", AuthType: []authentication.AuthType{authentication.AuthTypeBasic}},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				res := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
				assert.NoError(t, res.Err)
				_ = client.HideSensitive()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 50; j++ {
			client.SetDebug(j%2 == 0)
			client.SetDebugWithAuth(j%2 == 1)
		}
	}()
	wg.Wait()

	client.SetDebug(true)
	require.True(t, client.debugEnabled.Load())
	assert.True(t, client.HideSensitive())
	client.SetDebugWithAuth(true)
	assert.False(t, client.HideSensitive())
	client.SetDebug(false)
	assert.False(t, client.debugEnabled.Load())
}
