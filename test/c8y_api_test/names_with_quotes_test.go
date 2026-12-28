package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The platform wants a quote inside a value written twice. A backslash and a
// double quote need no escape. The offline run checks the fake server.
func TestNamesWithQuotes(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	base := "ci_quote_" + testingutils.RandomString(10)
	for _, name := range []string{base + "_it's", base + "_a''b", base + `_a\b`, base + `_"d"`} {
		created := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": name, "c8y_IsDevice": map[string]any{}}})
		require.NoError(t, created.Err)
		id := created.Data.ID()
		t.Cleanup(func() {
			client.ManagedObjects.Delete(context.Background(), id, managedobjects.DeleteOptions{})
		})

		found := []string{}
		list := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: model.NewInventoryQuery().AddFilterEqStr("name", name).Build()})
		require.NoError(t, list.Err, name)
		for item := range list.Data.Iter() {
			found = append(found, item.Get("id").String())
		}
		assert.Equal(t, []string{id}, found, name)

		got, err := client.Devices.ResolveID(ctx, managedobjects.ByName(name), nil)
		require.NoError(t, err, name)
		assert.Equal(t, id, got, name)
	}

	_, err := client.Devices.ResolveID(ctx, managedobjects.ByName(base+"_isn't"), nil)
	assert.True(t, api.IsNotFound(err), "a name with a quote which does not exist is not found, got %v", err)
}
