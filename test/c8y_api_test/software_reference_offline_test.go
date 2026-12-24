package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_Offline_SoftwareReferences resolves a software item by each kind of reference.
func Test_Offline_SoftwareReferences(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		query := r.URL.Query().Get("query")
		switch {
		case strings.HasSuffix(r.URL.Path, "/c8y_Serial/software"):
			_, _ = io.WriteString(w, `{"managedObject":{"id":"44"}}`)
		case strings.HasSuffix(r.URL.Path, "/c8y_Serial/device"):
			_, _ = io.WriteString(w, `{"managedObject":{"id":"11"}}`)
		case strings.HasSuffix(r.URL.Path, "/managedObjects/44"):
			_, _ = io.WriteString(w, `{"id":"44","type":"c8y_Software"}`)
		case strings.HasSuffix(r.URL.Path, "/managedObjects/11"):
			_, _ = io.WriteString(w, `{"id":"11","c8y_IsDevice":{}}`)
		case strings.Contains(query, "'fail'"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"security/Forbidden","message":"Access is denied"}`)
		case strings.Contains(query, "'two'"):
			_, _ = io.WriteString(w, `{"managedObjects":[{"id":"44"},{"id":"45"}]}`)
		case strings.Contains(query, "'one'"):
			_, _ = io.WriteString(w, `{"managedObjects":[{"id":"44"}]}`)
		default:
			_, _ = io.WriteString(w, `{"managedObjects":[]}`)
		}
	}))
	defer server.Close()
	client, err := api.NewClient(api.ClientOptions{BaseURL: server.URL, Auth: authentication.Basic("t1", "u", "p")})
	require.NoError(t, err)
	defer client.Close()
	items := client.Repository.Software.Items

	for _, ref := range []string{"44", "id:44", "ext:c8y_Serial:software", softwareitems.ByName("one"), softwareitems.ByQuery("name eq 'one'")} {
		id, err := items.ResolveID(t.Context(), ref, map[string]any{})
		require.NoError(t, err, ref)
		assert.Equal(t, "44", id, ref)
	}

	_, err = items.ResolveID(t.Context(), "ext:c8y_Serial:device", nil)
	require.ErrorIs(t, err, api.ErrWrongKind)
	assert.False(t, api.IsNotFound(err), "a get-or-create would create a second object")
	for _, ref := range []string{softwareitems.ByName("none"), softwareitems.ByQuery("name eq 'none'")} {
		_, err = items.ResolveID(t.Context(), ref, nil)
		assert.True(t, api.IsNotFound(err), "%s: %v", ref, err)
	}
	for _, ref := range []string{softwareitems.ByQuery("name eq 'two'"), softwareitems.ByQuery("name eq 'fail'"), softwareitems.ByName("fail")} {
		_, err = items.ResolveID(t.Context(), ref, nil)
		require.Error(t, err, ref)
		assert.False(t, api.IsNotFound(err), "%s: %v", ref, err)
	}

	// a reference without a value sends no request
	requests = nil
	for _, ref := range []string{"", "id:", "id: ", "ext:", "ext:c8y_Serial:", "query:", "query: "} {
		_, err = items.ResolveID(t.Context(), ref, nil)
		require.Error(t, err, "%q", ref)
	}
	assert.Empty(t, requests)
}
