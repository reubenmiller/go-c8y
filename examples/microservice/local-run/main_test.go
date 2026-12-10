package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The recipe of the README: the service runs against the fake server with the
// environment of a microservice container, and handles a request.
func TestRunsAgainstTheFakeServer(t *testing.T) {
	fs, err := fakeserver.NewServer("")
	require.NoError(t, err)
	t.Cleanup(fs.Server.Close)

	t.Setenv("C8Y_BASEURL", fs.URL())
	t.Setenv("C8Y_BOOTSTRAP_TENANT", "t12345")
	t.Setenv("C8Y_BOOTSTRAP_USER", "servicebootstrap_local")
	t.Setenv("C8Y_BOOTSTRAP_PASSWORD", "bootstrap-pass")

	handler, err := newHandler(context.Background())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/devices", nil)
	req.SetBasicAuth("t12345/admin", "admin-pass")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Tenant  string   `json:"tenant"`
		Devices []string `json:"devices"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "t12345", body.Tenant)
	assert.NotNil(t, body.Devices)

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	assert.Equal(t, http.StatusOK, health.Code)
}
