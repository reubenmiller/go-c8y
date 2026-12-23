package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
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
