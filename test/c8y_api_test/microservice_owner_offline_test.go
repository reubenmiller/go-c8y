package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/plugins"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A microservice of another tenant with the same name is not the microservice
// of the deploy: a new one is created and nothing is uploaded to the other one.
func Test_Microservices_DeployOnlyFindsTheOwnMicroservice(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	other, _ := srv.Applications.Create(json.RawMessage(`{"name":"shared-ms","key":"shared-ms","type":"MICROSERVICE","owner":{"tenant":{"id":"t99999"}}}`), srv.URL()+"/application/applications")

	file := filepath.Join(t.TempDir(), "shared-ms.zip")
	require.NoError(t, os.WriteFile(file, []byte("PK\x03\x04 dummy zip"), 0o600))
	srv.ResetRequests()

	res := client.Microservices.Deploy(context.Background(), "", "", microservices.DeployOptions{File: file, SkipSubscription: true})
	require.NoError(t, res.Err)
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.NotEqual(t, other, res.Data.ID())
	for _, r := range srv.Requests() {
		assert.NotContains(t, r.Path, "/applications/"+other, "%s %s", r.Method, r.Path)
	}
	var lookups []string
	for _, r := range srv.Requests() {
		if r.Method == http.MethodGet && r.Path == "/application/applications" {
			lookups = append(lookups, r.RawQuery)
		}
	}
	require.NotEmpty(t, lookups)
	assert.Contains(t, lookups[0], "owner=t12345")

	// the own microservice is found again
	again := client.Microservices.Deploy(context.Background(), "", "", microservices.DeployOptions{File: file, SkipSubscription: true})
	require.NoError(t, again.Err)
	assert.Equal(t, op.StatusUpdated, again.Status)
	assert.Equal(t, res.Data.ID(), again.Data.ID())
}

// A name selects the plugin of the current tenant, also when another tenant
// shares one with the same name. A shared plugin is used when there is no own
// one, and a private plugin of another tenant is never used.
func Test_UIPlugins_NameSelectsTheOwnPluginFirst(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	ctx := context.Background()
	plugin := func(name, contextPath, availability, tenant string) string {
		t.Helper()
		doc, err := json.Marshal(map[string]any{
			"name": name, "key": name + tenant, "type": "HOSTED", "contextPath": contextPath, "availability": availability,
			"owner":               map[string]any{"tenant": map[string]any{"id": tenant}},
			"applicationVersions": []any{map[string]any{"version": "1.0.0"}},
		})
		require.NoError(t, err)
		id, _ := srv.Applications.Create(doc, srv.URL()+"/application/applications")
		return id
	}
	foreign := plugin("plug", "plug", "SHARED", "t99999")
	own := plugin("plug", "own-path", "PRIVATE", "t12345")
	shared := plugin("only-shared", "shared-path", "SHARED", "t99999")
	plugin("only-private", "private-path", "PRIVATE", "t99999")

	for ref, want := range map[string]string{
		"name:plug":         own,
		"name:own-path":     own,
		"name:only-shared":  shared,
		"name:shared-path":  shared,
		"name:only-private": "",
	} {
		got, err := client.UIPlugins.ResolveID(ctx, ref, nil)
		if want == "" {
			assert.True(t, api.IsNotFound(err), "%s: got %q, %v", ref, got, err)
			continue
		}
		require.NoError(t, err, ref)
		assert.Equal(t, want, got, ref)
	}

	require.NoError(t, client.UIPlugins.Delete(ctx, "name:plug", plugins.DeleteOptions{}).Err)
	_, ownLeft := srv.Applications.Get(own)
	_, foreignLeft := srv.Applications.Get(foreign)
	assert.False(t, ownLeft, "the own plugin is deleted")
	assert.True(t, foreignLeft, "the plugin of the other tenant stays")
}
