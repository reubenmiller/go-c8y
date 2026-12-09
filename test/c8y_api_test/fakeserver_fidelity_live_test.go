package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	usersgroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	userrolesusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Live check of D3 of the change fake-server-fidelity: how deep withSourceAssets
// and withSourceDevices follow the hierarchy of the source. The fake server
// follows all levels; this test fails when the platform counts fewer, and then
// the fake follows what the platform does.
//
// A group has a device (an alarm on it) and a sub-group, the sub-group has a
// device (an alarm on it), both devices are child assets. The test writes what
// it measured to the step summary.
func TestLive_AlarmCountWithSourceAssets(t *testing.T) {
	testcore.SkipOffline(t, "the depth of withSourceAssets is a platform behavior")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	suffix := testingutils.RandomString(10)

	root := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "ci_sa_group_" + suffix, "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, root.Err)
	t.Cleanup(func() {
		client.ManagedObjects.Delete(ctx, root.Data.ID(), managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
	})
	rootID := root.Data.ID()
	direct := client.ManagedObjects.ChildAssets.Create(ctx, rootID, childassets.CreateOptions{Body: map[string]any{"name": "ci_sa_direct_" + suffix, "c8y_IsDevice": map[string]any{}}})
	require.NoError(t, direct.Err)
	subGroup := client.ManagedObjects.ChildAssets.Create(ctx, rootID, childassets.CreateOptions{Body: map[string]any{"name": "ci_sa_sub_" + suffix, "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, subGroup.Err)
	deep := client.ManagedObjects.ChildAssets.Create(ctx, subGroup.Data.ID(), childassets.CreateOptions{Body: map[string]any{"name": "ci_sa_deep_" + suffix, "c8y_IsDevice": map[string]any{}}})
	require.NoError(t, deep.Err)

	for _, device := range []string{direct.Data.ID(), deep.Data.ID()} {
		res := client.Alarms.Create(ctx, alarms.CreateOptions{Body: map[string]any{
			"source": map[string]any{"id": device}, "type": "ci_sa_alarm_" + suffix, "severity": "MAJOR", "text": "ci", "time": time.Now().UTC().Format(time.RFC3339Nano),
		}})
		require.NoError(t, res.Err)
	}
	testcore.SleepIfLive(3 * time.Second)

	count := func(opt alarms.CountOptions) string {
		opt.Source = rootID
		opt.Type = []string{"ci_sa_alarm_" + suffix}
		res := client.Alarms.Count(ctx, opt)
		if res.Err != nil {
			return "ERR " + res.Err.Error()
		}
		return fmt.Sprint(res.Data)
	}
	none := count(alarms.CountOptions{})
	assetsOnly := count(alarms.CountOptions{WithSourceAssets: true})
	devicesOnly := count(alarms.CountOptions{WithSourceDevices: true})
	both := count(alarms.CountOptions{WithSourceAssets: true, WithSourceDevices: true})
	testcore.StepSummary(t, "### Alarm count with a group as source\n\n"+
		"A group with a child asset device (1 alarm) and a sub-group with a child asset device (1 alarm).\n\n"+
		"| Flags | Count |\n|---|---|\n"+
		"| none | "+none+" |\n| withSourceAssets | "+assetsOnly+" |\n| withSourceDevices | "+devicesOnly+" |\n| both | "+both+" |\n\n")

	assert.Equal(t, "0", none, "without the flags only the alarms of the group itself")
	assert.Equal(t, "2", both, "the fake follows all levels (direct device and the device of the sub-group)")
	assert.Equal(t, "2", assetsOnly, "the fake follows child assets through all levels")
}

// Live check of D5 of the change fake-server-fidelity: the status of the
// platform for an assignment that exists already: 201 for a role assigned twice,
// 409 for a user added twice to a group. The fake answers the same (constant
// duplicateMemberStatus); this test fails when the platform changes.
func TestLive_DuplicateAssignments(t *testing.T) {
	testcore.SkipOffline(t, "the answer to a duplicate assignment is a platform behavior")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	tenant := client.Auth().Tenant

	name := "ci-dup-user" + testingutils.RandomString(7)
	user := client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{
		"userName": name, "password": testingutils.RandomPassword(32), "email": name + "@example.com", "enabled": true,
	}})
	require.NoError(t, user.Err)
	t.Cleanup(func() {
		client.Users.Delete(ctx, users.ByID(user.Data.ID()), users.DeleteOptions{Tenant: tenant})
	})
	group := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{"name": "ci-dup-group" + testingutils.RandomString(7)}})
	require.NoError(t, group.Err)
	t.Cleanup(func() {
		client.UserGroups.Delete(ctx, usergroups.ByID(group.Data.ID()), usergroups.DeleteOptions{Tenant: tenant})
	})

	status := func(httpStatus int, err error) string {
		if httpStatus == 0 && err != nil {
			return "ERR " + err.Error()
		}
		return fmt.Sprint(httpStatus)
	}

	role1 := client.UserRoles.Users.AssignRole(ctx, name, "ROLE_ALARM_READ", userrolesusers.AssignRoleOptions{Tenant: tenant})
	require.NoError(t, role1.Err)
	role2 := client.UserRoles.Users.AssignRole(ctx, name, "ROLE_ALARM_READ", userrolesusers.AssignRoleOptions{Tenant: tenant})

	member1 := client.UserGroups.Users.AssignUser(ctx, group.Data.ID(), name, usersgroups.AssignUserOptions{Tenant: tenant})
	require.NoError(t, member1.Err)
	member2 := client.UserGroups.Users.AssignUser(ctx, group.Data.ID(), name, usersgroups.AssignUserOptions{Tenant: tenant})

	roleStatus := status(role2.HTTPStatus, role2.Err)
	memberStatus := status(member2.HTTPStatus, member2.Err)
	testcore.StepSummary(t, "### Duplicate assignments\n\n| Assignment | Status of the second one |\n|---|---|\n"+
		"| role of a user | "+roleStatus+" |\n| user in a group | "+memberStatus+" |\n\n")

	assert.Equal(t, fmt.Sprint(http.StatusCreated), roleStatus, "the fake answers 201 to a role that is assigned already")
	assert.Equal(t, fmt.Sprint(http.StatusConflict), memberStatus, "the fake answers 409 to a user that is in the group already")
}

// Live check of D2 of the change names-types-and-docs: the items of a child
// list are references. The godoc of the child services says that ID(), Name()
// and Self() are set and that other fragments are not guaranteed; this test
// fails when the platform does something else, and then the docs follow the
// platform. (The first run showed that the platform fills a reference with the
// stored fragments of the child, so the docs do not promise that they are
// missing.)
func TestLive_ChildReferenceFields(t *testing.T) {
	testcore.SkipOffline(t, "the fields of a child reference are a platform behavior")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	suffix := testingutils.RandomString(10)

	group := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "ci_cr_group_" + suffix, "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, group.Err)
	t.Cleanup(func() {
		client.ManagedObjects.Delete(ctx, group.Data.ID(), managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
	})
	deviceName := "ci_cr_device_" + suffix
	device := client.ManagedObjects.ChildAssets.Create(ctx, group.Data.ID(), childassets.CreateOptions{Body: map[string]any{
		"name": deviceName, "c8y_IsDevice": map[string]any{}, "c8y_Hardware": map[string]any{"model": "ci"},
	}})
	require.NoError(t, device.Err)
	testcore.SleepIfLive(2 * time.Second)

	list := client.ManagedObjects.ChildAssets.List(ctx, group.Data.ID(), childassets.ListOptions{})
	require.NoError(t, list.Err)
	var found bool
	for item, err := range list.Items() {
		require.NoError(t, err)
		if item.ID() != device.Data.ID() {
			continue
		}
		found = true
		assert.Equal(t, deviceName, item.Name())
		assert.NotEmpty(t, item.Self())
		// the platform fills the reference with the stored fragments of the child
		assert.True(t, item.Exists("c8y_Hardware"), "the reference holds the stored fragments of the child")
	}
	require.True(t, found, "the device is one of the child assets")

	// The documented recipe reads the full objects.
	var full int
	for item, err := range client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: "bygroupid(" + group.Data.ID() + ")"}).Items() {
		require.NoError(t, err)
		if item.ID() == device.Data.ID() {
			full++
			assert.True(t, item.Exists("c8y_Hardware"), "the query returns the full object")
		}
	}
	assert.Equal(t, 1, full)
}
