package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_SoftwareItemUpsert_ByName keeps one item per name and software type.
func Test_SoftwareItemUpsert_ByName(t *testing.T) {
	client := testcore.CreateTestClient(t)
	items := client.Repository.Software.Items
	name := "ci-upsert-" + testingutils.RandomString(16)
	upsert := func(softwareType string, body map[string]any) (string, op.Status) {
		res := items.Upsert(t.Context(), softwareitems.ByName(name, softwareType), softwareitems.UpsertOptions{
			CreateOptions:   softwareitems.CreateOptions{Body: body},
			CreateFragments: []model.Fragment{model.Frag("c8y_Global", map[string]any{})},
		})
		require.NoError(t, res.Err)
		if res.Status == op.StatusCreated {
			id := res.Data.ID()
			t.Cleanup(func() { items.Delete(context.Background(), id, softwareitems.DeleteOptions{}) })
		}
		return res.Data.ID(), res.Status
	}

	id, status := upsert("apt", map[string]any{"description": "one"})
	assert.Equal(t, op.StatusCreated, status)
	got := items.Get(t.Context(), id, softwareitems.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, softwareitems.FragmentSoftware, got.Data.Get("type").String())
	assert.Equal(t, "apt", got.Data.Get("softwareType").String())

	same, status := upsert("apt", map[string]any{"description": "one"})
	assert.Equal(t, op.StatusSkipped, status)
	assert.Equal(t, id, same)

	changed, status := upsert("apt", map[string]any{"description": "two"})
	assert.Equal(t, op.StatusUpdated, status)
	assert.Equal(t, id, changed)

	other, status := upsert("rpm", nil)
	assert.Equal(t, op.StatusCreated, status)
	assert.NotEqual(t, id, other)
}

// Test_FirmwareItemUpsert_ByExternalID creates the item with its external id.
func Test_FirmwareItemUpsert_ByExternalID(t *testing.T) {
	client := testcore.CreateTestClient(t)
	items := client.Repository.Firmware.Items
	name := "ci-upsert-" + testingutils.RandomString(16)
	ref := managedobjects.ByExternalID("ci_Upsert", name)
	opt := firmwareitems.UpsertOptions{CreateOptions: firmwareitems.CreateOptions{Name: name, Description: "one", DeviceType: "c8y_Linux"}}

	created := items.Upsert(t.Context(), ref, opt)
	require.NoError(t, created.Err)
	id := created.Data.ID()
	t.Cleanup(func() { items.Delete(context.Background(), id, firmwareitems.DeleteOptions{}) })
	assert.Equal(t, op.StatusCreated, created.Status)

	same := items.Upsert(t.Context(), ref, opt)
	require.NoError(t, same.Err)
	assert.Equal(t, op.StatusSkipped, same.Status)
	assert.Equal(t, id, same.Data.ID())

	opt.Description = "two"
	kept := opt
	kept.KeepExisting = true
	res := items.Upsert(t.Context(), ref, kept)
	require.NoError(t, res.Err)
	assert.Equal(t, "one", res.Data.Description())

	changed := items.Upsert(t.Context(), ref, opt)
	require.NoError(t, changed.Err)
	assert.Equal(t, op.StatusUpdated, changed.Status)
	assert.Equal(t, "two", changed.Data.Description())

	// the external id is one of a firmware item
	wrong := client.Repository.Software.Items.Upsert(t.Context(), ref, softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: map[string]any{"name": name}}})
	assert.ErrorIs(t, wrong.Err, core.ErrWrongKind)
}

// Test_ConfigurationUpsert_WithFile uploads the file each time, and nothing for
// an existing configuration which is kept.
func Test_ConfigurationUpsert_WithFile(t *testing.T) {
	client := testcore.CreateTestClient(t)
	items := client.Repository.Configuration
	name := "ci-upsert-" + testingutils.RandomString(16)
	ref := managedobjects.ByExternalID("ci_Upsert", name)
	upsert := func(content string, keep bool) (string, string, op.Status) {
		res := items.Upsert(t.Context(), ref, configuration.UpsertOptions{
			KeepExisting: keep,
			CreateOptions: configuration.CreateOptions{
				Name:              name,
				ConfigurationType: "ci_Upsert",
				File:              configuration.UploadFileOptions{Name: name + ".toml", Reader: strings.NewReader(content)},
			},
		})
		require.NoError(t, res.Err)
		if res.Status == op.StatusCreated {
			id := res.Data.ID()
			t.Cleanup(func() {
				forceCascade := true
				items.Delete(context.Background(), id, configuration.DeleteOptions{ForceCascade: &forceCascade})
			})
		}
		return res.Data.ID(), res.Data.URL(), res.Status
	}

	id, url, status := upsert("a=1", false)
	assert.Equal(t, op.StatusCreated, status)
	assert.Contains(t, url, "/inventory/binaries/")

	_, keptURL, status := upsert("a=2", true)
	assert.Equal(t, op.StatusSkipped, status)
	assert.Equal(t, url, keptURL)

	changed, newURL, status := upsert("a=2", false)
	assert.Equal(t, op.StatusUpdated, status)
	assert.Equal(t, id, changed)
	assert.NotEqual(t, url, newURL)

	// the binary which was replaced is still a child of the configuration, so
	// the delete with forceCascade removes it too
}
