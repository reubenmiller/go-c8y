package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The typed fields of the options of Create and Update go over the Body.
func Test_ManagedObject_TypedOptions(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	name := testingutils.RandomString(16)
	created := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{
		Body:      map[string]any{"name": "overridden", "c8y_Keep": map[string]any{"a": 1}},
		Name:      name,
		Type:      "test_typed_options",
		Fragments: []model.Fragment{model.Frag("c8y_IsDevice", map[string]any{})},
	})
	require.NoError(t, created.Err)
	assert.Equal(t, name, created.Data.Name())
	assert.Equal(t, "test_typed_options", created.Data.Type())
	assert.True(t, created.Data.Exists("c8y_IsDevice"))
	assert.True(t, created.Data.Exists("c8y_Keep"))
	t.Cleanup(func() {
		_ = client.ManagedObjects.Delete(ctx, created.Data.ID(), managedobjects.DeleteOptions{})
	})

	updated := client.ManagedObjects.Update(ctx, created.Data.ID(), managedobjects.UpdateOptions{
		Name:      name + "-renamed",
		Fragments: []model.Fragment{model.Frag("c8y_Extra", map[string]any{"b": 2})},
	})
	require.NoError(t, updated.Err)
	assert.Equal(t, name+"-renamed", updated.Data.Name())
	assert.True(t, updated.Data.Exists("c8y_Extra"))
}

// GetOrCreate reads the managed object a reference names, and creates one when
// the id does not exist.
func Test_ManagedObject_GetOrCreateByRefs(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	name := testingutils.RandomString(16)
	first := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByName(name), managedobjects.CreateOptions{Name: name, Type: "test_by_refs"})
	require.NoError(t, first.Err)
	assert.Equal(t, op.StatusCreated, first.Status)
	id := first.Data.ID()
	t.Cleanup(func() {
		_ = client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{})
	})

	byID := client.ManagedObjects.GetOrCreate(ctx, id, managedobjects.CreateOptions{Name: "not created"})
	require.NoError(t, byID.Err)
	assert.Equal(t, id, byID.Data.ID())
	assert.Equal(t, true, byID.Meta["found"])

	byQuery := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByQuery("name eq '"+name+"'"), managedobjects.CreateOptions{Name: "not created"})
	require.NoError(t, byQuery.Err)
	assert.Equal(t, id, byQuery.Data.ID())

	byName := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByName(name), managedobjects.CreateOptions{Name: name, Type: "test_by_refs"})
	require.NoError(t, byName.Err)
	assert.Equal(t, id, byName.Data.ID())
	assert.Equal(t, true, byName.Meta["found"])
}
