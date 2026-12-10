package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childdevices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	usersgroups "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups/groupusers"
	userrolesusers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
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

// Live check of D3 of the change types-docs-and-logs: bygroupid(<id>) returns the
// direct children of the object (child assets, child additions and child
// devices), not the whole subtree. The docs of the child packages and the fake
// server say so; this test fails when the platform does something else.
//
// Group G holds the subgroup S, the device d1 and the addition addG. S holds
// the device d2 and the addition addS. d1 has the child device cd.
func TestLive_ByGroupIDScope(t *testing.T) {
	testcore.SkipOffline(t, "the scope of bygroupid is a platform behavior")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	suffix := testingutils.RandomString(10)

	create := func(name string, fragments map[string]any) string {
		t.Helper()
		body := map[string]any{"name": name}
		for k, v := range fragments {
			body[k] = v
		}
		res := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: body})
		require.NoError(t, res.Err)
		id := res.Data.ID()
		t.Cleanup(func() {
			client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
		})
		return id
	}
	group := map[string]any{"c8y_IsDeviceGroup": map[string]any{}}
	device := map[string]any{"c8y_IsDevice": map[string]any{}}
	addition := map[string]any{"c8y_ByGroupIDAddition": map[string]any{}}

	g := create("ci_bg_g_"+suffix, group)
	s := create("ci_bg_s_"+suffix, group)
	d1 := create("ci_bg_d1_"+suffix, device)
	d2 := create("ci_bg_d2_"+suffix, device)
	cd := create("ci_bg_cd_"+suffix, device)
	addG := create("ci_bg_addg_"+suffix, addition)
	addS := create("ci_bg_adds_"+suffix, addition)

	for _, link := range []struct{ res op.Result[core.NoContent] }{
		{client.ManagedObjects.ChildAssets.Assign(ctx, g, childassets.AssignOptions{ChildID: s})},
		{client.ManagedObjects.ChildAssets.Assign(ctx, g, childassets.AssignOptions{ChildID: d1})},
		{client.ManagedObjects.ChildAdditions.Assign(ctx, g, childadditions.AssignOptions{ChildID: addG})},
		{client.ManagedObjects.ChildAssets.Assign(ctx, s, childassets.AssignOptions{ChildID: d2})},
		{client.ManagedObjects.ChildAdditions.Assign(ctx, s, childadditions.AssignOptions{ChildID: addS})},
		{client.ManagedObjects.ChildDevices.Assign(ctx, d1, childdevices.AssignOptions{ChildID: cd})},
	} {
		require.NoError(t, link.res.Err)
	}
	testcore.SleepIfLive(3 * time.Second)

	list := func(query string) []string {
		t.Helper()
		var ids []string
		for item, err := range client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: query}).Items() {
			require.NoError(t, err)
			ids = append(ids, item.ID())
		}
		return ids
	}
	assert.ElementsMatch(t, []string{s, d1, addG}, list("bygroupid("+g+")"))
	assert.ElementsMatch(t, []string{d2, addS}, list("bygroupid("+s+")"))
	assert.ElementsMatch(t, []string{cd}, list("bygroupid("+d1+")"))
	assert.ElementsMatch(t, []string{d1}, list("bygroupid("+g+") and has(c8y_IsDevice)"))
}
