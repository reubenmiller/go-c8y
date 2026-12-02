package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_UserGroups_ResolveID resolves a group by name in the tenant of the
// client and of the context, and uses a name reference with Update and Delete.
func Test_UserGroups_ResolveID(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	groupName := "ci-resolve-" + testingutils.RandomString(7)
	created := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{"name": groupName}})
	require.NoError(t, created.Err)
	groupID := created.Data.ID()
	t.Cleanup(func() {
		client.UserGroups.Delete(ctx, groupID, usergroups.DeleteOptions{Tenant: client.Auth().Tenant})
	})

	meta := map[string]any{}
	id, err := client.UserGroups.ResolveID(ctx, usergroups.ByName(groupName), meta)
	require.NoError(t, err)
	assert.Equal(t, groupID, id)
	assert.Equal(t, groupID, meta["id"])
	assert.Equal(t, groupName, meta["name"])
	assert.Equal(t, "name", meta["source"])

	// the tenant of the context is the tenant of the lookup
	id, err = client.UserGroups.ResolveID(api.WithTenant(ctx, client.Auth().Tenant), usergroups.ByName(groupName), nil)
	require.NoError(t, err)
	assert.Equal(t, groupID, id)

	// an id is used as it is
	id, err = client.UserGroups.ResolveID(ctx, groupID, nil)
	require.NoError(t, err)
	assert.Equal(t, groupID, id)

	_, err = client.UserGroups.ResolveID(ctx, usergroups.ByName("nosuch-"+testingutils.RandomString(7)), nil)
	require.Error(t, err)
	assert.True(t, core.IsLookupError(err))
	assert.True(t, errors.Is(err, core.ErrNameNotFound))

	// Update and Delete accept a name reference
	updated := client.UserGroups.Update(ctx, usergroups.ByName(groupName), usergroups.UpdateOptions{Tenant: client.Auth().Tenant, Body: map[string]any{"name": groupName, "description": "resolved by name"}})
	require.NoError(t, updated.Err)

	deleted := client.UserGroups.Delete(ctx, usergroups.ByName(groupName), usergroups.DeleteOptions{Tenant: client.Auth().Tenant})
	require.NoError(t, deleted.Err)
}
