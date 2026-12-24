package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/source"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A reference without a name would find any object, so it sends nothing
func Test_ReferenceWithoutValue_IsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL})
	require.NoError(t, err)

	resolvers := map[string]func(ref string) (string, error){
		"managed object": func(ref string) (string, error) {
			return client.ManagedObjects.ResolveID(context.Background(), ref, nil)
		},
		"agent": func(ref string) (string, error) {
			return client.Agents.ResolveID(context.Background(), ref, nil)
		},
		"device group": func(ref string) (string, error) {
			return client.DeviceGroups.ResolveID(context.Background(), ref, nil)
		},
		"application": func(ref string) (string, error) {
			return client.Applications.ResolveID(context.Background(), ref, nil)
		},
	}
	for resource, resolve := range resolvers {
		for _, ref := range []string{"name:", "query:"} {
			_, err := resolve(ref)
			if resource == "application" && ref == "query:" {
				assert.Error(t, err)
				continue
			}
			assert.ErrorIs(t, err, core.ErrEmptyID, "%s %q", resource, ref)
		}
	}
	_, err = client.ManagedObjects.ResolveID(context.Background(), "devicename:", nil)
	assert.ErrorIs(t, err, core.ErrEmptyID)
}

func Test_ParseRef_KeepsBlankValue(t *testing.T) {
	assert.Equal(t, "devicename: ", source.ParseRef("devicename: "))
	assert.Equal(t, "name: ", source.ParseRef(" name: "))
	assert.Equal(t, "name:dev", source.ParseRef(" name:dev "))
	assert.Equal(t, "", source.ParseRef("   "))
}
