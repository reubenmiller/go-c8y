package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childdevices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// recheckServer answers every request with body(request) and records the
// requests as "METHOD path?query body"
func recheckServer(t *testing.T, body func(r *http.Request) string) (*api.Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tenant/oauth/token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		data, _ := io.ReadAll(r.Body)
		query := r.URL.Query().Get("query") + r.URL.Query().Get("q")
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+" "+query+" "+string(data))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body(r)))
	}))
	t.Cleanup(server.Close)
	client, err := api.NewClient(api.ClientOptions{BaseURL: server.URL, Auth: authentication.AuthOptions{Tenant: "t1", Username: "u", Password: "p"}})
	require.NoError(t, err)
	return client, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func Test_DeviceResolveID_OnlyMatchesDevices(t *testing.T) {
	client, requests := recheckServer(t, func(r *http.Request) string {
		if strings.Contains(r.URL.Query().Get("query"), "c8y_IsDevice") {
			return `{"managedObjects":[]}`
		}
		return `{"managedObjects":[{"id":"1","name":"x"}]}`
	})
	ctx := context.Background()

	for _, ref := range []string{"pump", "name:pump", managedobjects.ByDeviceName("pump")} {
		_, err := client.Devices.ResolveID(ctx, ref, nil)
		require.Error(t, err, ref)
	}
	id, err := client.Devices.ResolveID(ctx, "123", nil)
	require.NoError(t, err)
	assert.Equal(t, "123", id)
	for _, request := range requests() {
		assert.Contains(t, request, "(name eq 'pump') and has(c8y_IsDevice) $orderby=name,creationTime")
	}
}

func Test_ChildAssign_ReturnsTheChild(t *testing.T) {
	client, _ := recheckServer(t, func(r *http.Request) string {
		return `{"managedObject":{"id":"2","self":"https://example.com/inventory/managedObjects/2"},"self":"ref"}`
	})
	result := client.ManagedObjects.ChildDevices.Assign(context.Background(), "1", childdevices.AssignOptions{ChildID: "2"})
	require.NoError(t, result.Err)
	assert.Equal(t, "2", result.Data.ID())
	// the whole reference is kept, for callers which print the response
	assert.Equal(t, "ref", gjson.GetBytes(result.RawBody().Raw, "self").String())
}

func Test_UpdateTFA_ReturnsTheSettings(t *testing.T) {
	client, _ := recheckServer(t, func(r *http.Request) string { return `{"strategy":"TOTP"}` })
	result := client.Tenants.UpdateTFA(context.Background(), "t1", tenants.UpdateTFAOptions{Body: map[string]any{"strategy": "TOTP"}})
	require.NoError(t, result.Err)
	assert.Equal(t, `{"strategy":"TOTP"}`, string(result.Data.Bytes()))
}

func Test_SoftwareListAll_IDKeyset(t *testing.T) {
	client, requests := recheckServer(t, func(r *http.Request) string {
		if strings.Contains(r.URL.Query().Get("query"), "_id gt '0'") {
			return `{"managedObjects":[{"id":"1"},{"id":"2"}]}`
		}
		return `{"managedObjects":[{"id":"3"}]}`
	})
	opt := softwareitems.ListOptions{}
	opt.PageSize = 2
	opt.MaxItems = 100
	opt.Strategy = pagination.StrategyIDKeyset
	count := 0
	for _, err := range client.Repository.Software.Items.ListAll(context.Background(), opt).Items() {
		require.NoError(t, err)
		count++
	}
	assert.Equal(t, 3, count)
	seen := requests()
	require.Len(t, seen, 2)
	assert.Contains(t, seen[0], "_id gt '0'")
	assert.Contains(t, seen[0], "$orderby=_id asc")
	assert.NotContains(t, seen[0], "$orderby=name")
	assert.Contains(t, seen[1], "_id gt '2'")
}

func Test_EventBinaryCreate_SendsTheFileOnly(t *testing.T) {
	client, requests := recheckServer(t, func(r *http.Request) string { return `{}` })
	result := client.Events.Binaries.Create(context.Background(), "1", eventbinaries.CreateOptions{Reader: strings.NewReader("x"), Name: "f.txt"})
	require.NoError(t, result.Err)
	assert.Contains(t, requests()[0], `name="file"`)
	assert.NotContains(t, requests()[0], `name="object"`)
}
