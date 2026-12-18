package api_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLive_RepositoryVersionsWithoutPatches checks on the platform what the
// offline tests check on the fake server (change versions-without-patches-and-docs,
// task 11a.9): a version list and a version reference leave out patches, the
// patch service reads patches only, and a software version with c8y_Patch is
// left out of the software lists. The probe tree is the one of go-c8y PR #336;
// seedPatchTree deletes its items and their uploaded binaries (a delete of an
// item leaves the binaries, so each is deleted through the binaries API).
func TestLive_RepositoryVersionsWithoutPatches(t *testing.T) {
	testcore.SkipOffline(t, "the version queries and the binaries are platform behavior")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)
	testcore.SleepIfLive(2 * time.Second)

	versions := client.Repository.Firmware.Versions
	assert.ElementsMatch(t, []string{tree.V1, tree.V2}, idsOf(t, versions.List(ctx, firmwareversions.ListOptions{FirmwareID: tree.FirmwareID})))
	paged := firmwareversions.ListOptions{FirmwareID: tree.FirmwareID}
	paged.PageSize = 1
	assert.ElementsMatch(t, []string{tree.V1, tree.V2}, idsOfAll(t, versions.ListAll(ctx, paged).Items()))
	assert.Empty(t, idsOf(t, versions.List(ctx, firmwareversions.ListOptions{FirmwareID: tree.FirmwareID, Version: "1.0.1"})))
	assert.Equal(t, []string{tree.P1}, idsOf(t, client.Repository.Firmware.Patches.List(ctx, firmwarepatches.ListOptions{FirmwareID: tree.FirmwareID})))

	assert.True(t, api.IsNotFound(versions.Get(ctx, firmwareversions.ByVersion("1.0.1", tree.FirmwareID), firmwareversions.GetOptions{}).Err))
	assert.True(t, api.IsNotFound(versions.Delete(ctx, firmwareversions.ByVersion("1.0.1", tree.FirmwareID), firmwareversions.DeleteOptions{}).Err))
	got := versions.Get(ctx, firmwareversions.ByVersion("1.0.0", tree.FirmwareID), firmwareversions.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, tree.V1, got.Data.ID())

	patch := client.Repository.Firmware.Patches.Get(ctx, firmwarepatches.ByVersion("1.0.1", tree.FirmwareID), firmwarepatches.GetOptions{})
	require.NoError(t, patch.Err)
	assert.Equal(t, tree.P1, patch.Data.ID())
	assert.True(t, api.IsNotFound(client.Repository.Firmware.Patches.Get(ctx, firmwarepatches.ByVersion("1.0.0", tree.FirmwareID), firmwarepatches.GetOptions{}).Err))

	// the patch is still there: the delete by its number found no version
	still := client.Repository.Firmware.Patches.Get(ctx, tree.P1, firmwarepatches.GetOptions{})
	require.NoError(t, still.Err)

	sw := client.Repository.Software.Versions
	assert.ElementsMatch(t, []string{tree.SV1, tree.SV2}, idsOf(t, sw.List(ctx, softwareversions.ListOptions{SoftwareID: tree.SoftwareID})))
	assert.True(t, api.IsNotFound(sw.Get(ctx, softwareversions.ByVersion("1.0.1", tree.SoftwareID), softwareversions.GetOptions{}).Err))

	testcore.StepSummary(t, fmt.Sprintf("### Versions without patches\n\nFirmware %s: versions %s, %s listed, patch %s left out. Software %s: versions %s, %s listed, software patch %s left out.\n\n",
		tree.FirmwareID, tree.V1, tree.V2, tree.P1, tree.SoftwareID, tree.SV1, tree.SV2, tree.SP1))
}
