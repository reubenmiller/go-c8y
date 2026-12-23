package tenantoptions_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The editable flag is sent as a boolean, or the Body as it is.
func TestUpdateEditableFlagBody(t *testing.T) {
	var body []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"category":"c","key":"k"}`))
	}))
	defer ts.Close()
	client, err := api.NewClient(api.ClientOptions{BaseURL: ts.URL, Auth: authentication.Basic("t1", "u", "p")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	for _, tc := range []struct {
		opt  tenantoptions.UpdateEditableFlagOptions
		want string
	}{
		{tenantoptions.UpdateEditableFlagOptions{Editable: true}, `{"editable":true}`},
		{tenantoptions.UpdateEditableFlagOptions{Body: map[string]any{"editable": "true"}}, `{"editable":"true"}`},
		{tenantoptions.UpdateEditableFlagOptions{Body: map[string]any{}}, `{}`},
	} {
		res := client.Tenants.Options.UpdateEditableFlag(context.Background(), "c", "k", tc.opt)
		require.NoError(t, res.Err)
		assert.JSONEq(t, tc.want, string(body))
	}
}
