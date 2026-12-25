package api_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_ManagedObjectUpsert_ByExternalID runs an upsert several times: the first
// one creates the device with its external id, and only a change is sent.
func Test_ManagedObjectUpsert_ByExternalID(t *testing.T) {
	client := testcore.CreateTestClient(t)
	externalID := "ci-upsert-" + testingutils.RandomString(16)
	ref := managedobjects.ByExternalID("c8y_Serial", externalID)
	opt := devices.UpsertOptions{
		Name: externalID,
		Type: "ci_Upsert",
		Body: map[string]any{
			"ci_Number": 1.0,
			"ci_Nested": map[string]any{"a": 1, "list": []any{"x", map[string]any{"y": true}}, "text": "ü ' \""},
		},
	}

	created := client.Devices.Upsert(t.Context(), ref, opt)
	require.NoError(t, created.Err)
	id := created.Data.ID()
	t.Cleanup(func() { client.ManagedObjects.Delete(context.Background(), id, managedobjects.DeleteOptions{}) })
	assert.Equal(t, op.StatusCreated, created.Status)
	assert.Equal(t, false, created.Meta["found"])
	assert.True(t, created.Data.Get("c8y_IsDevice").Exists())
	bound := client.Identity.Get(t.Context(), "c8y_Serial", externalID, identity.GetOptions{})
	require.NoError(t, bound.Err)
	assert.Equal(t, id, bound.Data.ManagedObjectID())

	unchanged := client.Devices.Upsert(t.Context(), ref, opt)
	require.NoError(t, unchanged.Err)
	assert.Equal(t, op.StatusSkipped, unchanged.Status, "the platform returns what was sent")
	assert.Equal(t, id, unchanged.Data.ID())

	kept := client.Devices.Upsert(t.Context(), ref, devices.UpsertOptions{Type: "ci_Other", KeepExisting: true})
	require.NoError(t, kept.Err)
	assert.Equal(t, "ci_Upsert", kept.Data.Type())

	changed := client.Devices.Upsert(t.Context(), ref, devices.UpsertOptions{
		Name: externalID + "-renamed",
		Body: map[string]any{"ci_Number": nil, "ci_Nested": map[string]any{"a": 2}},
	})
	require.NoError(t, changed.Err)
	assert.Equal(t, op.StatusUpdated, changed.Status)
	assert.Equal(t, true, changed.Meta["found"])

	got := client.ManagedObjects.Get(t.Context(), id, managedobjects.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, externalID+"-renamed", got.Data.Name())
	assert.Equal(t, "ci_Upsert", got.Data.Type(), "a field which is not given keeps its value")
	assert.False(t, got.Data.Get("ci_Number").Exists(), "null removes the fragment")
	assert.JSONEq(t, `{"a":2}`, got.Data.Get("ci_Nested").Raw, "a fragment is replaced as a whole")
	assert.True(t, got.Data.Get("c8y_IsDevice").Exists())
}

// Test_ManagedObjectUpsert_AtTheSameTime starts several get-or-create calls for
// one external id at once: one creates the device, and all return it.
func Test_ManagedObjectUpsert_AtTheSameTime(t *testing.T) {
	client := testcore.CreateTestClient(t)
	externalID := "ci-upsert-" + testingutils.RandomString(16)
	const callers = 8
	results := make([]op.Result[jsonmodels.ManagedObject], callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			<-start
			results[i] = client.Devices.Upsert(t.Context(), managedobjects.ByExternalID("c8y_Serial", externalID), devices.UpsertOptions{Name: externalID, KeepExisting: true})
		})
	}
	close(start)
	wg.Wait()

	created := 0
	ids := map[string]bool{}
	for _, res := range results {
		if !assert.NoError(t, res.Err) {
			continue
		}
		if res.Status == op.StatusCreated {
			created++
		}
		if id := res.Data.ID(); !ids[id] {
			ids[id] = true
			t.Cleanup(func() { client.ManagedObjects.Delete(context.Background(), id, managedobjects.DeleteOptions{}) })
		}
	}
	assert.Equal(t, 1, created)
	assert.Len(t, ids, 1, "each caller gets the same device")
}

// Test_ManagedObjectUpsert_ByName finds the object by its name.
func Test_ManagedObjectUpsert_ByName(t *testing.T) {
	client := testcore.CreateTestClient(t)
	name := "ci-upsert-" + testingutils.RandomString(16)
	marker := model.Frag("ci_CreatedBy", "upsert")

	created := client.ManagedObjects.Upsert(t.Context(), managedobjects.ByName(name), managedobjects.UpsertOptions{CreateFragments: []model.Fragment{marker}})
	require.NoError(t, created.Err)
	id := created.Data.ID()
	t.Cleanup(func() { client.ManagedObjects.Delete(context.Background(), id, managedobjects.DeleteOptions{}) })
	assert.Equal(t, op.StatusCreated, created.Status)
	assert.Equal(t, name, created.Data.Name())

	marker = model.Frag("ci_CreatedBy", "someone else")
	updated := client.ManagedObjects.Upsert(t.Context(), managedobjects.ByName(name), managedobjects.UpsertOptions{Type: "ci_Upsert", CreateFragments: []model.Fragment{marker}})
	require.NoError(t, updated.Err)
	assert.Equal(t, op.StatusUpdated, updated.Status)
	assert.Equal(t, id, updated.Data.ID())
	assert.Equal(t, "upsert", updated.Data.Get("ci_CreatedBy").String())

	byID := client.ManagedObjects.Upsert(t.Context(), id, managedobjects.UpsertOptions{Type: "ci_Upsert"})
	require.NoError(t, byID.Err)
	assert.Equal(t, op.StatusSkipped, byID.Status)

	// a missing device is created with KeepExisting too
	device := client.Devices.Upsert(t.Context(), managedobjects.ByName(name+"-other"), devices.UpsertOptions{KeepExisting: true})
	require.NoError(t, device.Err)
	t.Cleanup(func() {
		client.ManagedObjects.Delete(context.Background(), device.Data.ID(), managedobjects.DeleteOptions{})
	})
	assert.Equal(t, op.StatusCreated, device.Status)
}

// Test_ManagedObjectUpsert_Errors sends nothing for a reference which does not
// name one object, or which a created object would not match.
func Test_ManagedObjectUpsert_Errors(t *testing.T) {
	client := testcore.CreateTestClient(t)
	name := "ci-upsert-" + testingutils.RandomString(16)
	opt := managedobjects.UpsertOptions{Type: "ci_Upsert"}

	for _, ref := range []string{"999999999999", managedobjects.ByQuery("name eq '" + name + "'")} {
		res := client.ManagedObjects.Upsert(t.Context(), ref, opt)
		require.Error(t, res.Err, ref)
		assert.True(t, api.IsNotFound(res.Err), "%s: %v", ref, res.Err)
	}
	for _, ref := range []string{"", " ", "id:", "name:", "name:" + name + "*", "ext:" + name, "ext:c8y_Serial:"} {
		res := client.ManagedObjects.Upsert(t.Context(), ref, opt)
		require.Error(t, res.Err, ref)
		assert.Contains(t, res.Err.Error(), "upsert ")
	}
	res := client.ManagedObjects.Upsert(t.Context(), managedobjects.ByName(name), managedobjects.UpsertOptions{Name: strings.ToUpper(name)})
	require.ErrorContains(t, res.Err, "another name")
}
