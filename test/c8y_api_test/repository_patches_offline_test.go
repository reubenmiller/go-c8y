package api_test

import (
	"bytes"
	"context"
	"io"
	"iter"
	"path"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// patchTree is the tree of the live probe of go-c8y PR #336 (run 50333381792):
// a firmware with the versions 1.0.0 (an uploaded binary) and 2.0.0 (a url) and
// the patch 1.0.1 (dependency 1.0.0, an uploaded binary), and a software with
// the versions 1.0.0 (an uploaded binary) and 2.0.0 and a software version
// 1.0.1 which has c8y_Patch.
type patchTree struct {
	FirmwareID, FirmwareName string
	V1, V2, P1               string
	SoftwareID, SoftwareName string
	SV1, SV2, SP1            string
	V1URL, P1URL, SV1URL     string
	binaryURLs               []string
}

func seedPatchTree(t *testing.T, client *api.Client) patchTree {
	t.Helper()
	ctx := context.Background()
	suffix := testingutils.RandomString(8)
	tree := patchTree{FirmwareName: "fw-" + suffix, SoftwareName: "sw-" + suffix}
	// The items go with ForceCascade, which removes the linked binaries. Delete
	// them by their id too, also when the seed stops early.
	t.Cleanup(func() {
		for _, id := range []string{tree.FirmwareID, tree.SoftwareID} {
			if id != "" {
				client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{ForceCascade: new(true)}).IgnoreNotFound()
			}
		}
		for _, url := range tree.binaryURLs {
			client.Binaries.Delete(ctx, path.Base(url), binaries.DeleteOptions{}).IgnoreNotFound()
		}
	})
	file := func(name string) core.UploadFileOptions {
		return core.UploadFileOptions{Name: name, ContentType: "application/octet-stream", Reader: bytes.NewReader([]byte("content of " + name))}
	}

	fw := client.Repository.Firmware.Items.Create(ctx, firmwareitems.CreateOptions{Name: tree.FirmwareName})
	require.NoError(t, fw.Err)
	tree.FirmwareID = fw.Data.ID()
	v1 := client.Repository.Firmware.Versions.Create(ctx, tree.FirmwareID, firmwareversions.CreateOptions{Version: "1.0.0", File: file("v1.bin")})
	require.NoError(t, v1.Err)
	v2 := client.Repository.Firmware.Versions.Create(ctx, tree.FirmwareID, firmwareversions.CreateOptions{Version: "2.0.0", URL: "https://example.com/v2.bin"})
	require.NoError(t, v2.Err)
	p1 := client.Repository.Firmware.Patches.Create(ctx, tree.FirmwareID, firmwarepatches.CreateOptions{Version: "1.0.1", DependencyVersion: "1.0.0", File: file("p1.bin")})
	require.NoError(t, p1.Err)
	tree.V1, tree.V2, tree.P1 = v1.Data.ID(), v2.Data.ID(), p1.Data.ID()
	tree.V1URL, tree.P1URL = v1.Data.URL(), p1.Data.URL()
	tree.binaryURLs = append(tree.binaryURLs, tree.V1URL, tree.P1URL)

	sw := client.Repository.Software.Items.Create(ctx, softwareitems.CreateOptions{Body: map[string]any{"name": tree.SoftwareName, "type": "c8y_Software", "softwareType": "apt"}})
	require.NoError(t, sw.Err)
	tree.SoftwareID = sw.Data.ID()
	sv1 := client.Repository.Software.Versions.Create(ctx, tree.SoftwareID, softwareversions.CreateOptions{Version: "1.0.0", File: file("sv1.bin")})
	require.NoError(t, sv1.Err)
	sv2 := client.Repository.Software.Versions.Create(ctx, tree.SoftwareID, softwareversions.CreateOptions{Version: "2.0.0", URL: "https://example.com/sv2.bin"})
	require.NoError(t, sv2.Err)
	// no SDK call makes a software patch: the platform accepts a software version with c8y_Patch
	sp1 := client.Repository.Software.Versions.Create(ctx, tree.SoftwareID, softwareversions.CreateOptions{
		Version:     "1.0.1",
		URL:         "https://example.com/sp1.bin",
		Annotations: []model.Fragment{model.Frag("c8y_Patch", map[string]any{"dependency": "1.0.0"})},
	})
	require.NoError(t, sp1.Err)
	tree.SV1, tree.SV2, tree.SP1 = sv1.Data.ID(), sv2.Data.ID(), sp1.Data.ID()
	tree.SV1URL = sv1.Data.URL()
	tree.binaryURLs = append(tree.binaryURLs, tree.SV1URL)
	return tree
}

func idsOf[T interface {
	Iter() iter.Seq[jsondoc.JSONDoc]
}](t *testing.T, res op.Result[T]) []string {
	t.Helper()
	require.NoError(t, res.Err)
	var ids []string
	for item := range res.Data.Iter() {
		ids = append(ids, item.Get("id").String())
	}
	return ids
}

func idsOfAll[T interface{ ID() string }](t *testing.T, items func(yield func(T, error) bool)) []string {
	t.Helper()
	var ids []string
	for item, err := range items {
		require.NoError(t, err)
		ids = append(ids, item.ID())
	}
	return ids
}

func Test_Repository_FirmwareVersionLists_LeaveOutPatches(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)

	assert.ElementsMatch(t, []string{tree.V1, tree.V2}, idsOf(t, client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: tree.FirmwareID})))

	paged := firmwareversions.ListOptions{FirmwareID: tree.FirmwareID}
	paged.PageSize = 1
	assert.ElementsMatch(t, []string{tree.V1, tree.V2}, idsOfAll(t, client.Repository.Firmware.Versions.ListAll(ctx, paged).Items()))

	// the version filter: the number of a patch finds no version
	assert.Equal(t, []string{tree.V1}, idsOf(t, client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: tree.FirmwareID, Version: "1.0.0"})))
	assert.Empty(t, idsOf(t, client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: tree.FirmwareID, Version: "1.0.1"})))

	// a Query is added: it does not bring the patch back
	assert.ElementsMatch(t, []string{tree.V1, tree.V2}, idsOf(t, client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: tree.FirmwareID, Query: "has(c8y_Firmware)"})))

	// the patch service reads the patch only
	assert.Equal(t, []string{tree.P1}, idsOf(t, client.Repository.Firmware.Patches.List(ctx, firmwarepatches.ListOptions{FirmwareID: tree.FirmwareID})))
}

func Test_Repository_FirmwareVersionReference_WithTheNumberOfAPatch(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)
	ref := firmwareversions.ByVersion("1.0.1", tree.FirmwareID)
	byName := firmwareversions.ByVersionAndName("1.0.1", tree.FirmwareName)

	assert.True(t, api.IsNotFound(client.Repository.Firmware.Versions.Get(ctx, ref, firmwareversions.GetOptions{}).Err))
	assert.True(t, api.IsNotFound(client.Repository.Firmware.Versions.Get(ctx, byName, firmwareversions.GetOptions{}).Err))
	assert.True(t, api.IsNotFound(client.Repository.Firmware.Versions.Update(ctx, ref, firmwareversions.UpdateOptions{Body: map[string]any{"description": "x"}}).Err))
	assert.True(t, api.IsNotFound(client.Repository.Firmware.Versions.Delete(ctx, ref, firmwareversions.DeleteOptions{}).Err))
	_, err := client.Repository.Firmware.Versions.ResolveID(ctx, ref, nil)
	assert.True(t, api.IsNotFound(err))
	// the error names the version which was not found (go-c8y-cli reports it as
	// an unresolved name, as v2.59.0 did)
	resource, name, ok := core.NameNotFound(err)
	assert.True(t, ok)
	assert.Equal(t, "firmware version", resource)
	assert.Equal(t, "1.0.1", name)

	// the patch is unchanged
	patch := client.Repository.Firmware.Patches.Get(ctx, tree.P1, firmwarepatches.GetOptions{})
	require.NoError(t, patch.Err)
	assert.Equal(t, "1.0.1", patch.Data.Version())
	assert.Empty(t, patch.Data.Get("description").String())

	// the version 1.0.0 is found
	got := client.Repository.Firmware.Versions.Get(ctx, firmwareversions.ByVersion("1.0.0", tree.FirmwareID), firmwareversions.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, tree.V1, got.Data.ID())
}

func Test_Repository_FirmwareGetOrCreate_ByTheNumberOfAPatch(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)
	create := firmwareversions.CreateVersionOptions{FirmwareID: tree.FirmwareID, Version: "1.0.1", URL: "https://example.com/v101.bin"}

	first := client.Repository.Firmware.Versions.GetOrCreate(ctx, firmwareversions.ByVersion("1.0.1", tree.FirmwareID), create)
	require.NoError(t, first.Err)
	assert.Equal(t, op.StatusCreated, first.Status)
	assert.Equal(t, false, first.Meta["found"])
	assert.NotEqual(t, tree.P1, first.Data.ID())

	second := client.Repository.Firmware.Versions.GetOrCreate(ctx, firmwareversions.ByVersion("1.0.1", tree.FirmwareID), create)
	require.NoError(t, second.Err)
	assert.Equal(t, first.Data.ID(), second.Data.ID())
	assert.Equal(t, true, second.Meta["found"])

	// a version and a patch with one number: the strict lookup returns the version
	strict := client.Repository.Firmware.Versions.Get(ctx, firmwareversions.ByVersion("1.0.1", tree.FirmwareID), firmwareversions.GetOptions{})
	require.NoError(t, strict.Err)
	assert.Equal(t, first.Data.ID(), strict.Data.ID())
	// and the patch lookup returns the patch
	patch := client.Repository.Firmware.Patches.Get(ctx, firmwarepatches.ByVersion("1.0.1", tree.FirmwareID), firmwarepatches.GetOptions{})
	require.NoError(t, patch.Err)
	assert.Equal(t, tree.P1, patch.Data.ID())
}

func Test_Repository_FirmwareUpsert_ByTheNumberOfAPatch(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)

	res := client.Repository.Firmware.Versions.Upsert(ctx, firmwareversions.ByVersion("1.0.1", tree.FirmwareID), firmwareversions.CreateVersionOptions{FirmwareID: tree.FirmwareID, Version: "1.0.1", URL: "https://example.com/v101.bin"})
	require.NoError(t, res.Err)
	assert.Equal(t, false, res.Meta["found"])
	assert.NotEqual(t, tree.P1, res.Data.ID())
	assert.Equal(t, "https://example.com/v101.bin", res.Data.URL())
	patch := client.Repository.Firmware.Patches.Get(ctx, tree.P1, firmwarepatches.GetOptions{})
	require.NoError(t, patch.Err)
	assert.Equal(t, tree.P1URL, patch.Data.URL())
}

func Test_Repository_PatchService_ReturnsOnlyPatches(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)
	patches := client.Repository.Firmware.Patches

	assert.Equal(t, []string{tree.P1}, idsOf(t, patches.List(ctx, firmwarepatches.ListOptions{FirmwareID: tree.FirmwareID})))
	assert.True(t, api.IsNotFound(patches.Get(ctx, firmwarepatches.ByVersion("1.0.0", tree.FirmwareID), firmwarepatches.GetOptions{}).Err))
	assert.True(t, api.IsNotFound(patches.Get(ctx, firmwarepatches.ByVersion("2.0.0", tree.FirmwareID), firmwarepatches.GetOptions{}).Err))
	got := patches.Get(ctx, firmwarepatches.ByVersion("1.0.1", tree.FirmwareID), firmwarepatches.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, tree.P1, got.Data.ID())
	got = patches.Get(ctx, firmwarepatches.ByVersionAndDependency("1.0.1", "1.0.0", tree.FirmwareID), firmwarepatches.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, tree.P1, got.Data.ID())
	assert.True(t, api.IsNotFound(patches.Get(ctx, firmwarepatches.ByVersionAndDependency("1.0.1", "9.9.9", tree.FirmwareID), firmwarepatches.GetOptions{}).Err))
}

func Test_Repository_SoftwareVersions_LeaveOutASoftwarePatch(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)
	versions := client.Repository.Software.Versions

	assert.ElementsMatch(t, []string{tree.SV1, tree.SV2}, idsOf(t, versions.List(ctx, softwareversions.ListOptions{SoftwareID: tree.SoftwareID})))
	assert.ElementsMatch(t, []string{tree.SV1, tree.SV2}, idsOfAll(t, versions.ListAll(ctx, softwareversions.ListOptions{SoftwareID: tree.SoftwareID}).Items()))
	assert.Empty(t, idsOf(t, versions.List(ctx, softwareversions.ListOptions{SoftwareID: tree.SoftwareID, Version: "1.0.1"})))
	// all software
	all := idsOf(t, versions.List(ctx, softwareversions.ListOptions{}))
	assert.NotContains(t, all, tree.SP1)
	assert.Contains(t, all, tree.SV1)

	assert.True(t, api.IsNotFound(versions.Get(ctx, softwareversions.ByVersion("1.0.1", tree.SoftwareID), softwareversions.GetOptions{}).Err))
	assert.True(t, api.IsNotFound(versions.Get(ctx, softwareversions.ByVersionAndName("1.0.1", tree.SoftwareName), softwareversions.GetOptions{}).Err))
	got := versions.Get(ctx, softwareversions.ByVersion("1.0.0", tree.SoftwareID), softwareversions.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, tree.SV1, got.Data.ID())
}

// binaryIDs lists the ids of the binaries of the tenant.
func binaryIDs(t *testing.T, client *api.Client) []string {
	t.Helper()
	return idsOfAll(t, client.Binaries.ListAll(context.Background(), binaries.ListOptions{}).Items())
}

func binaryOf(url string) string { return path.Base(url) }

func Test_Repository_FakeServer_StoresPatchesAsThePlatformDoes(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)

	query := func(extra string) []string {
		res := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: "$filter=bygroupid(" + tree.FirmwareID + ") and type eq 'c8y_FirmwareBinary'" + extra})
		return idsOf(t, res)
	}
	assert.ElementsMatch(t, []string{tree.P1, tree.V1, tree.V2}, query(""))
	assert.ElementsMatch(t, []string{tree.V1, tree.V2}, query(" and not(has(c8y_Patch))"))
	assert.ElementsMatch(t, []string{tree.P1}, query(" and has(c8y_Patch)"))
	assert.Empty(t, query(" and has(c8y_Patch) and c8y_Patch.dependency eq '9.9.9'"))
	assert.ElementsMatch(t, []string{tree.P1}, query(" and has(c8y_Patch) and c8y_Patch.dependency eq '1.0.0'"))
	assert.Empty(t, query(" and c8y_Firmware.version eq '1.0.1' and not(has(c8y_Patch))"))

	// the SDK links the uploaded binary to the version and to the patch
	for id, url := range map[string]string{tree.V1: tree.V1URL, tree.P1: tree.P1URL} {
		children := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: "$filter=bygroupid(" + id + ")"})
		assert.Equal(t, []string{binaryOf(url)}, idsOf(t, children), "child additions of %s", id)
	}

	// so a cascade delete of the item removes the binaries
	before := binaryIDs(t, client)
	require.Contains(t, before, binaryOf(tree.V1URL))
	require.Contains(t, before, binaryOf(tree.P1URL))
	del := client.Repository.Firmware.Items.Delete(ctx, tree.FirmwareID, firmwareitems.DeleteOptions{ForceCascade: new(true)})
	require.NoError(t, del.Err)
	assert.True(t, api.IsNotFound(client.Repository.Firmware.Versions.Get(ctx, tree.V1, firmwareversions.GetOptions{}).Err))
	assert.True(t, api.IsNotFound(client.Repository.Firmware.Patches.Get(ctx, tree.P1, firmwarepatches.GetOptions{}).Err))
	after := binaryIDs(t, client)
	assert.NotContains(t, after, binaryOf(tree.V1URL))
	assert.NotContains(t, after, binaryOf(tree.P1URL))
}

func Test_Repository_Upsert_DeletesTheOldBinary(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tree := seedPatchTree(t, client)
	reader := func(s string) core.UploadFileOptions {
		return core.UploadFileOptions{Name: "up.bin", ContentType: "application/octet-stream", Reader: bytes.NewReader([]byte(s))}
	}

	t.Run("a version with a reader twice leaves one binary", func(t *testing.T) {
		ref := firmwareversions.ByVersion("1.0.0", tree.FirmwareID)
		opt := firmwareversions.CreateVersionOptions{FirmwareID: tree.FirmwareID, Version: "1.0.0"}
		opt.File = reader("first")
		first := client.Repository.Firmware.Versions.Upsert(ctx, ref, opt)
		require.NoError(t, first.Err)
		opt.File = reader("second")
		second := client.Repository.Firmware.Versions.Upsert(ctx, ref, opt)
		require.NoError(t, second.Err)

		ids := binaryIDs(t, client)
		assert.NotContains(t, ids, binaryOf(tree.V1URL), "the binary of the seed is replaced")
		assert.NotContains(t, ids, binaryOf(first.Data.URL()), "the first upload is replaced")
		assert.Contains(t, ids, binaryOf(second.Data.URL()))
	})

	t.Run("a software version with a reader replaces the binary", func(t *testing.T) {
		ref := softwareversions.ByVersion("1.0.0", tree.SoftwareID)
		opt := softwareversions.CreateVersionOptions{SoftwareID: tree.SoftwareID, Version: "1.0.0"}
		opt.File = reader("new")
		res := client.Repository.Software.Versions.Upsert(ctx, ref, opt)
		require.NoError(t, res.Err)
		ids := binaryIDs(t, client)
		assert.NotContains(t, ids, binaryOf(tree.SV1URL))
		assert.Contains(t, ids, binaryOf(res.Data.URL()))
	})

	t.Run("a patch with its own url keeps its binary", func(t *testing.T) {
		ref := firmwarepatches.ByVersion("1.0.1", tree.FirmwareID)
		res := client.Repository.Firmware.Patches.Upsert(ctx, ref, firmwarepatches.CreatePatchOptions{FirmwareID: tree.FirmwareID, Version: "1.0.1", DependencyVersion: "1.0.0", URL: tree.P1URL})
		require.NoError(t, res.Err)
		assert.Equal(t, tree.P1URL, res.Data.URL())
		assert.Contains(t, binaryIDs(t, client), binaryOf(tree.P1URL))
	})

	t.Run("a failed upload keeps the old binary and the old url", func(t *testing.T) {
		ref := firmwarepatches.ByVersion("1.0.1", tree.FirmwareID)
		res := client.Repository.Firmware.Patches.Upsert(ctx, ref, firmwarepatches.CreatePatchOptions{
			FirmwareID: tree.FirmwareID, Version: "1.0.1", DependencyVersion: "1.0.0",
			File: core.UploadFileOptions{Name: "broken.bin", ContentType: "application/octet-stream", Reader: io.NopCloser(failingReader{})},
		})
		require.Error(t, res.Err)
		assert.Contains(t, binaryIDs(t, client), binaryOf(tree.P1URL))
		patch := client.Repository.Firmware.Patches.Get(ctx, tree.P1, firmwarepatches.GetOptions{})
		require.NoError(t, patch.Err)
		assert.Equal(t, tree.P1URL, patch.Data.URL())
	})
}
