package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_UpsertOfAgentsAndGroups creates each kind once by its name and once by an
// external id, and only sends a change.
func Test_UpsertOfAgentsAndGroups(t *testing.T) {
	client := testcore.CreateTestClient(t)
	type upsert func(ctx context.Context, ref string, opt managedobjects.UpsertOptions) op.Result[jsonmodels.ManagedObject]
	for _, tt := range []struct {
		name   string
		upsert upsert
		other  upsert
		marker string
		body   map[string]any
	}{
		{"agent", client.Agents.Upsert, client.DeviceGroups.Upsert, "com_cumulocity_model_Agent", map[string]any{"ci_a": 1}},
		{"group", client.DeviceGroups.Upsert, client.SmartGroups.Upsert, "c8y_IsDeviceGroup", map[string]any{"type": devicegroups.TypeDeviceSubGroup}},
		{"smart group", client.SmartGroups.Upsert, client.Agents.Upsert, "c8y_IsDynamicGroup", map[string]any{"c8y_DeviceQueryString": "type eq 'ci'"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, by := range []func(string) string{managedobjects.ByName, func(name string) string { return managedobjects.ByExternalID("c8y_Serial", name) }} {
				name := "ci-upsert-" + testingutils.RandomString(16)
				ref := by(name)
				opt := managedobjects.UpsertOptions{Name: name, Body: tt.body}
				created := tt.upsert(t.Context(), ref, opt)
				require.NoError(t, created.Err)
				id := created.Data.ID()
				t.Cleanup(func() { client.ManagedObjects.Delete(context.Background(), id, managedobjects.DeleteOptions{}) })
				assert.Equal(t, op.StatusCreated, created.Status)
				assert.True(t, created.Data.Get(tt.marker).Exists())

				same := tt.upsert(t.Context(), ref, opt)
				require.NoError(t, same.Err)
				assert.Equal(t, op.StatusSkipped, same.Status)

				changed := tt.upsert(t.Context(), ref, managedobjects.UpsertOptions{Body: map[string]any{"ci_b": 2}})
				require.NoError(t, changed.Err)
				assert.Equal(t, op.StatusUpdated, changed.Status)
				assert.Equal(t, id, changed.Data.ID())
				for key, value := range tt.body {
					assert.EqualValues(t, value, changed.Data.Get(key).Value(), "%s keeps its value", key)
				}

				if ref == managedobjects.ByExternalID("c8y_Serial", name) {
					wrong := tt.other(t.Context(), ref, managedobjects.UpsertOptions{Body: map[string]any{"ci_b": 3}})
					assert.ErrorIs(t, wrong.Err, api.ErrWrongKind)
				}
			}
		})
	}

	res := client.SmartGroups.Upsert(t.Context(), managedobjects.ByName("ci-upsert-"+testingutils.RandomString(16)), managedobjects.UpsertOptions{})
	require.ErrorContains(t, res.Err, "needs a query")
}
