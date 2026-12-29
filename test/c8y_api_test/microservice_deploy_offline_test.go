package api_test

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	c8yapi "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Microservices_Deploy_Offline(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	name := "svc" + testingutils.RandomString(6)
	manifest := filepath.Join(t.TempDir(), "cumulocity.json")
	require.NoError(t, os.WriteFile(manifest, []byte(`{"name":"`+name+`","requiredRoles":["ROLE_INVENTORY_READ"],"roles":[]}`), 0o600))

	// A dry run looks the microservice up for real but sends nothing else
	dry := client.Microservices.Deploy(c8yapi.WithDryRun(ctx, true), "", name, microservices.DeployOptions{File: manifest})
	require.NoError(t, dry.Err)
	require.NotNil(t, dry.Request, "the dry run returns the prepared create request")
	assert.Equal(t, "POST", dry.Request.Method)
	_, err := client.Microservices.FindFirst(ctx, microservices.ListOptions{Name: name})
	assert.ErrorIs(t, err, op.ErrNotFound, "a dry run must not create the microservice")

	// A manifest (not a zip): the microservice is created and its roles set
	res := client.Microservices.Deploy(ctx, "", name, microservices.DeployOptions{File: manifest, SkipSubscription: true})
	require.NoError(t, res.Err)
	t.Cleanup(func() {
		client.Microservices.Delete(ctx, res.Data.ID(), microservices.DeleteOptions{Force: true})
	})
	assert.Equal(t, op.StatusCreated, res.Status)
	assert.Equal(t, name, res.Data.Name())
	assert.Equal(t, `["ROLE_INVENTORY_READ"]`, res.Data.Get("requiredRoles").Raw)

	// Deploying again updates the existing microservice
	again := client.Microservices.Deploy(ctx, "", name, microservices.DeployOptions{File: manifest, SkipSubscription: true})
	require.NoError(t, again.Err)
	assert.Equal(t, op.StatusUpdated, again.Status)
	assert.Equal(t, res.Data.ID(), again.Data.ID())
}

// The platform takes the manifest and the roles of a microservice from the
// uploaded zip file, and so does the fake server.
func Test_Microservices_Deploy_ManifestPatch_Offline(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	name := "svc" + testingutils.RandomString(6)
	file := filepath.Join(t.TempDir(), name+".zip")
	out, err := os.Create(file)
	require.NoError(t, err)
	archive := zip.NewWriter(out)
	for entry, content := range map[string]string{
		"cumulocity.json": `{"name":"` + name + `","version":"1.0.0","requiredRoles":["ROLE_INVENTORY_READ"],"resources":{"cpu":"1","memory":"1G"}}`,
		"image.tar":       "image",
	} {
		w, err := archive.Create(entry)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	require.NoError(t, out.Close())

	opt := microservices.DeployOptions{
		File:             file,
		SkipSubscription: true,
		ManifestPatch: map[string]any{
			"resources": microservices.Resources{CPU: "0.5"},
			"replicas":  2,
		},
	}
	dry := client.Microservices.Deploy(c8yapi.WithDryRun(ctx, true), "", "", opt)
	require.NoError(t, dry.Err)

	res := client.Microservices.Deploy(ctx, "", "", opt)
	require.NoError(t, res.Err)
	id := res.Data.ID()
	t.Cleanup(func() {
		client.Microservices.Delete(ctx, id, microservices.DeleteOptions{Force: true})
	})

	app := client.Microservices.Get(ctx, id, microservices.GetOptions{})
	require.NoError(t, app.Err)
	assert.JSONEq(t, `{"cpu":"0.5","memory":"1G"}`, app.Data.Get("manifest.resources").Raw)
	assert.Equal(t, int64(2), app.Data.Get("manifest.replicas").Int())
	assert.Equal(t, "1.0.0", app.Data.Get("manifest.version").String())
	assert.JSONEq(t, `["ROLE_INVENTORY_READ"]`, app.Data.Get("requiredRoles").Raw)
}
