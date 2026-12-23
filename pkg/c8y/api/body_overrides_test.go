package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A value with another JSON type than the field can be sent as it is.
func TestBodyValuesKeepTheirType(t *testing.T) {
	var body []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1"}`))
	}))
	defer ts.Close()
	client, err := api.NewClient(api.ClientOptions{BaseURL: ts.URL, Auth: authentication.Basic("t1", "u", "p")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	res := client.Tenants.Options.UpdateEditableFlag(ctx, "c", "k", tenantoptions.UpdateEditableFlagOptions{Body: map[string]any{"editable": "true"}})
	require.NoError(t, res.Err)
	assert.JSONEq(t, `{"editable":"true"}`, string(body))

	patch := client.Repository.Firmware.Patches.Create(ctx, "1", firmwarepatches.CreateOptions{Version: "1", Dependency: 3, URL: "u"})
	require.NoError(t, patch.Err)
	assert.Contains(t, string(body), `"c8y_Patch":{"dependency":3}`)
}
