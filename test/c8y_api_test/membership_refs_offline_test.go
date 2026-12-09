package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	usersgroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	userrolesgroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/rolegroups"
	userrolesusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The membership calls take the group, the user and the role as references
// (an id, a self link, a name: group, a name with wildcards), and a reference
// which matches nothing stops the call before anything is sent.
func Test_Membership_References(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	groupName := "ci-group" + testingutils.RandomString(7)
	created := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{"name": groupName}})
	require.NoError(t, created.Err)
	t.Cleanup(func() { client.UserGroups.Delete(ctx, created.Data.ID(), usergroups.DeleteOptions{}) })
	byName := "name:" + groupName

	currentUser := client.Users.GetByUsername(ctx, client.Auth().Username, users.GetByUsernameOptions{})
	require.NoError(t, currentUser.Err)

	// the user is an id, the group a name reference
	assign := client.UserGroups.Users.AssignUser(ctx, byName, currentUser.Data.ID(), usersgroups.AssignUserOptions{})
	require.NoError(t, assign.Err)
	assert.Equal(t, 201, assign.HTTPStatus)

	list := client.UserGroups.Users.List(ctx, byName, usersgroups.ListOptions{})
	require.NoError(t, list.Err)
	members, err := list.Collect()
	require.NoError(t, err)
	assert.Len(t, members, 1)

	// a self link of the user reduces to the id to remove the member
	unassign := client.UserGroups.Users.UnassignUser(ctx, byName, currentUser.Data.Self(), usersgroups.UnassignUserOptions{})
	require.NoError(t, unassign.Err)
	assert.Equal(t, 204, unassign.HTTPStatus)

	// the roles of the group: a name reference, a role id
	assignRole := client.UserRoles.Groups.AssignRole(ctx, byName, "ROLE_ALARM_READ", userrolesgroups.AssignRoleOptions{})
	require.NoError(t, assignRole.Err)
	assert.Equal(t, 201, assignRole.HTTPStatus)
	roles, err := client.UserRoles.Groups.List(ctx, byName, userrolesgroups.ListOptions{}).Collect()
	require.NoError(t, err)
	assert.NotEmpty(t, roles)
	require.NoError(t, drain(client.UserRoles.Groups.ListAll(ctx, byName, userrolesgroups.ListOptions{})))
	require.NoError(t, client.UserRoles.Groups.UnassignRole(ctx, byName, "ROLE_ALARM_READ", userrolesgroups.UnassignRoleOptions{}).Err)

	// the roles of the user
	userRole := client.UserRoles.Users.AssignRole(ctx, currentUser.Data.ID(), "ROLE_ALARM_READ", userrolesusers.AssignRoleOptions{}).IgnoreConflict()
	require.NoError(t, userRole.Err)
	require.NoError(t, client.UserRoles.Users.List(ctx, currentUser.Data.ID(), userrolesusers.ListOptions{}).Err)
	require.NoError(t, drain(client.UserRoles.Users.ListAll(ctx, currentUser.Data.ID(), userrolesusers.ListOptions{})))
	require.NoError(t, client.UserRoles.Users.UnassignRole(ctx, currentUser.Data.ID(), "ROLE_ALARM_READ", userrolesusers.UnassignRoleOptions{}).Err)

	t.Run("a group which matches nothing stops every call", func(t *testing.T) {
		missing := "name:no-such-group" + testingutils.RandomString(7)
		assert.ErrorIs(t, client.UserGroups.Users.List(ctx, missing, usersgroups.ListOptions{}).Err, api.ErrNameNotFound)
		assert.Error(t, client.UserGroups.Users.AssignUser(ctx, missing, "u", usersgroups.AssignUserOptions{}).Err)
		assert.Error(t, client.UserGroups.Users.UnassignUser(ctx, missing, "u", usersgroups.UnassignUserOptions{}).Err)
		assert.Error(t, client.UserRoles.Groups.AssignRole(ctx, missing, "ROLE_ALARM_READ", userrolesgroups.AssignRoleOptions{}).Err)
		assert.Error(t, client.UserRoles.Groups.UnassignRole(ctx, missing, "ROLE_ALARM_READ", userrolesgroups.UnassignRoleOptions{}).Err)
	})

	t.Run("a role which matches nothing stops the call", func(t *testing.T) {
		assert.Error(t, client.UserRoles.Users.AssignRole(ctx, "u", "ROLE_NO_SUCH_*", userrolesusers.AssignRoleOptions{}).Err)
		assert.Error(t, client.UserRoles.Users.UnassignRole(ctx, "u", "ROLE_NO_SUCH_*", userrolesusers.UnassignRoleOptions{}).Err)
	})

	t.Run("the groups of a user", func(t *testing.T) {
		require.NoError(t, client.Users.ListGroupsWithUser(ctx, client.Auth().Username, users.ListGroupsWithUserOptions{}).Err)
		require.NoError(t, drain(client.Users.ListAllGroupsWithUser(ctx, client.Auth().Username, users.ListGroupsWithUserOptions{})))
	})
}

// drain reads every item of the iterator and returns its error.
func drain[T any](it *pagination.Iterator[T]) error {
	for _, err := range it.Items() {
		if err != nil {
			return err
		}
	}
	return nil
}
