package configuration

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"resty.dev/v3"
)

// TestUpsertLinksUploadedBinaryAsChildAddition verifies that the upsert of an
// existing configuration with a file assigns the uploaded binary to the item
// as a child addition (an existing managed object), and does not create a new
// managed object from the binary id.
func TestUpsertLinksUploadedBinaryAsChildAddition(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(file, []byte("a=1"), 0o600))

	var calls []string
	var additionBody string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/inventory/managedObjects/10":
			_, _ = w.Write([]byte(`{"id":"10","type":"c8y_ConfigurationDump","name":"agent"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/inventory/binaries":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"77","self":"https://example.com/inventory/binaries/77"}`))
		case r.URL.Path == "/inventory/managedObjects/10/childAdditions":
			b, _ := io.ReadAll(r.Body)
			additionBody = string(b)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPut && r.URL.Path == "/inventory/managedObjects/10":
			_, _ = w.Write([]byte(`{"id":"10","type":"c8y_ConfigurationDump","name":"agent"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()
	svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})

	res := svc.Upsert(context.Background(), "10", UpsertOptions{CreateOptions: CreateOptions{Name: "agent", File: UploadFileOptions{FilePath: file}}})
	require.NoError(t, res.Err)
	assert.Contains(t, calls, "POST /inventory/managedObjects/10/childAdditions")
	assert.True(t, strings.Contains(additionBody, `"id":"77"`), "childAdditions body %q references the binary id", additionBody)
	assert.False(t, slices.Contains(calls, "POST /inventory/managedObjects"), "no managed object is created from the binary id: %v", calls)
}

// TestUpdateReportsAFailedLink verifies that an update whose binary could not be
// linked is not a success.
func TestUpdateReportsAFailedLink(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(file, []byte("a=1"), 0o600))
	for _, status := range []int{http.StatusCreated, http.StatusConflict, http.StatusForbidden} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/inventory/binaries":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":"77","self":"https://example.com/inventory/binaries/77"}`))
			case r.URL.Path == "/inventory/managedObjects/10/childAdditions":
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"error":"x","message":"m"}`))
			default:
				_, _ = w.Write([]byte(`{"id":"10","type":"c8y_ConfigurationDump","name":"agent"}`))
			}
		}))
		svc := newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)})
		res := svc.Update(context.Background(), "10", UpdateOptions{Body: map[string]any{"a": 1}, File: UploadFileOptions{FilePath: file}})
		ts.Close()
		assert.Equal(t, "10", res.Data.ID(), "the configuration was written")
		if status == http.StatusForbidden {
			require.Error(t, res.Err)
			assert.Equal(t, status, res.HTTPStatus)
		} else {
			require.NoError(t, res.Err, "a binary which is linked already is no error")
		}
	}
}
