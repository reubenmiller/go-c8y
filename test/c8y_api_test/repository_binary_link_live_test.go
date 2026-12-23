package api_test

import (
	"bytes"
	"context"
	"path"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLive_RepositoryUploadedBinaryIsLinked checks on the platform that the
// binary of a new version is linked to it and goes with a delete of the version
// with ForceCascade, and that names with a ":" find their own objects.
func TestLive_RepositoryUploadedBinaryIsLinked(t *testing.T) {
	testcore.SkipOffline(t, "what a delete does with a linked binary is platform behavior")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	name := "link:" + testingutils.RandomString(8)

	item := client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByName(name, "ci:link"), softwareitems.CreateOptions{
		Body: map[string]any{"type": "c8y_Software", "name": name, "softwareType": "ci:link"},
	})
	require.NoError(t, item.Err)
	t.Cleanup(func() {
		client.ManagedObjects.Delete(ctx, item.Data.ID(), managedobjects.DeleteOptions{ForceCascade: new(true)}).IgnoreNotFound()
	})

	version := client.Repository.Software.Versions.Create(ctx, item.Data.ID(), softwareversions.CreateOptions{
		Version: "1:2.0",
		File:    core.UploadFileOptions{Name: "link.bin", ContentType: "application/octet-stream", Reader: bytes.NewReader([]byte("link"))},
	})
	require.NoError(t, version.Err)
	binaryID := path.Base(version.Data.URL())
	t.Cleanup(func() { client.Binaries.Delete(ctx, binaryID, binaries.DeleteOptions{}).IgnoreNotFound() })
	testcore.SleepIfLive(2 * time.Second)

	found := client.Repository.Software.Versions.Get(ctx, softwareversions.ByVersionAndName("1:2.0", name, "ci:link"), softwareversions.GetOptions{})
	require.NoError(t, found.Err)
	assert.Equal(t, version.Data.ID(), found.Data.ID())

	children := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: "$filter=bygroupid(" + version.Data.ID() + ")"})
	assert.Equal(t, []string{binaryID}, idsOf(t, children))

	del := client.Repository.Software.Versions.Delete(ctx, version.Data.ID(), softwareversions.DeleteOptions{ForceCascade: new(true)})
	require.NoError(t, del.Err)
	testcore.SleepIfLive(2 * time.Second)
	assert.True(t, api.IsNotFound(client.ManagedObjects.Get(ctx, binaryID, managedobjects.GetOptions{}).Err), "the binary is gone")

	// a delete of the item removes the binaries of its versions too
	second := client.Repository.Software.Versions.Create(ctx, item.Data.ID(), softwareversions.CreateOptions{
		Version: "2.0",
		File:    core.UploadFileOptions{Name: "link2.bin", ContentType: "application/octet-stream", Reader: bytes.NewReader([]byte("link"))},
	})
	require.NoError(t, second.Err)
	secondBinaryID := path.Base(second.Data.URL())
	t.Cleanup(func() { client.Binaries.Delete(ctx, secondBinaryID, binaries.DeleteOptions{}).IgnoreNotFound() })
	testcore.SleepIfLive(2 * time.Second)
	require.NoError(t, client.Repository.Software.Items.Delete(ctx, item.Data.ID(), softwareitems.DeleteOptions{}).Err)
	testcore.SleepIfLive(2 * time.Second)
	assert.True(t, api.IsNotFound(client.ManagedObjects.Get(ctx, secondBinaryID, managedobjects.GetOptions{}).Err), "the binary of the other version is gone")
	testcore.StepSummary(t, "### Linked binaries\n\nThe binary "+binaryID+" of the version "+version.Data.ID()+" is its child addition. A delete with ForceCascade removed it.\n\n")
}
