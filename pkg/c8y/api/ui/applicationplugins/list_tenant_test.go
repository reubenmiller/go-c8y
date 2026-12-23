package applicationplugins_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/applicationplugins"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// With a tenant, the own plugins are listed with the tenant filter, as
// go-c8y-cli v2.60.0 did.
func TestListPluginsTenantFilter(t *testing.T) {
	var queries []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/application/applications" {
			queries = append(queries, r.URL.RawQuery)
			_, _ = w.Write([]byte(`{"applications":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"1","config":{}}`))
	}))
	defer ts.Close()
	client, err := api.NewClient(api.ClientOptions{BaseURL: ts.URL, Auth: authentication.Basic("t1", "u", "p")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	res := client.UIApplicationPlugins.ListPlugins(context.Background(), "1", applicationplugins.ListPluginsOptions{Tenant: "t1"})
	require.NoError(t, res.Err)
	require.NotEmpty(t, queries)
	assert.Contains(t, queries[0], "tenant=t1")
	assert.NotContains(t, queries[0], "type=")
}
