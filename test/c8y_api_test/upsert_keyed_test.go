package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deviceprofiles"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/configurations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/retentionrules"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requireUpsert fails when the upsert did not end with the status.
func requireUpsert[T any](t *testing.T, want op.Status, result op.Result[T]) op.Result[T] {
	t.Helper()
	require.NoError(t, result.Err)
	require.Equal(t, want, result.Status)
	return result
}

func Test_UsersUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	userName := "ci_upsert_" + strings.ToLower(testingutils.RandomString(12))
	// disabled and without a password, so no email is sent
	opt := users.UpsertOptions{Body: map[string]any{
		"enabled":          false,
		"firstName":        "Ada",
		"customProperties": map[string]any{"ci": "1"},
	}}

	created := requireUpsert(t, op.StatusCreated, client.Users.Upsert(ctx, userName, opt))
	t.Cleanup(func() { client.Users.Delete(context.Background(), created.Data.ID(), users.DeleteOptions{}) })

	// fails when the platform adds or changes a property
	requireUpsert(t, op.StatusSkipped, client.Users.Upsert(ctx, userName, opt))

	updated := requireUpsert(t, op.StatusUpdated, client.Users.Upsert(ctx, userName, users.UpsertOptions{
		Body: map[string]any{"firstName": "Grace"},
	}))
	assert.Equal(t, "Grace", updated.Data.FirstName())
	got := client.Users.GetByUsername(ctx, userName, users.GetByUsernameOptions{})
	require.NoError(t, got.Err)
	assert.False(t, got.Data.Enabled(), "a value which is not given is kept")
	assert.Equal(t, "1", got.Data.Get("customProperties.ci").String())

	// does the platform find a user by its name in another case?
	other := client.Users.GetByUsername(ctx, strings.ToUpper(userName), users.GetByUsernameOptions{})
	t.Logf("userByName in upper case: status=%d userName=%q err=%v", other.HTTPStatus, other.Data.Username(), other.Err)
	if other.Err == nil {
		assert.Error(t, client.Users.Upsert(ctx, strings.ToUpper(userName), opt).Err)
	}

	require.NoError(t, client.Users.Delete(ctx, created.Data.ID(), users.DeleteOptions{}).Err)
}

func Test_UserGroupsUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	name := "ci_upsert_" + testingutils.RandomString(12)
	ref := usergroups.ByName(name)
	opt := usergroups.UpsertOptions{Body: map[string]any{"description": "first"}}

	created := requireUpsert(t, op.StatusCreated, client.UserGroups.Upsert(ctx, ref, opt))
	t.Cleanup(func() {
		client.UserGroups.Delete(context.Background(), created.Data.ID(), usergroups.DeleteOptions{})
	})

	requireUpsert(t, op.StatusSkipped, client.UserGroups.Upsert(ctx, ref, opt))

	requireUpsert(t, op.StatusUpdated, client.UserGroups.Upsert(ctx, ref, usergroups.UpsertOptions{
		Body: map[string]any{"description": "second"},
	}))
	got := client.UserGroups.Get(ctx, created.Data.ID(), usergroups.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, name, got.Data.Name(), "an update without the name keeps it")
	assert.Equal(t, "second", got.Data.Get("description").String())

	other := client.UserGroups.GetByName(ctx, strings.ToUpper(name), usergroups.GetByNameOptions{})
	t.Logf("groupByName in upper case: status=%d name=%q err=%v", other.HTTPStatus, other.Data.Name(), other.Err)

	require.NoError(t, client.UserGroups.Delete(ctx, created.Data.ID(), usergroups.DeleteOptions{}).Err)
}

func Test_TenantOptionsUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	category := "ci_upsert"
	key := "k" + testingutils.RandomString(12)
	value := func(v any) tenantoptions.UpsertOptions {
		return tenantoptions.UpsertOptions{Body: map[string]any{"value": v}}
	}

	requireUpsert(t, op.StatusCreated, client.Tenants.Options.Upsert(ctx, category, key, value("1")))
	t.Cleanup(func() {
		client.Tenants.Options.Delete(context.Background(), category, key, tenantoptions.DeleteOptions{})
	})

	requireUpsert(t, op.StatusSkipped, client.Tenants.Options.Upsert(ctx, category, key, value("1")))
	// the platform stores text
	requireUpsert(t, op.StatusSkipped, client.Tenants.Options.Upsert(ctx, category, key, value(1)))
	requireUpsert(t, op.StatusUpdated, client.Tenants.Options.Upsert(ctx, category, key, value("2")))
	got := client.Tenants.Options.Get(ctx, category, key, tenantoptions.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, "2", got.Data.Value())

	// does a second create overwrite, or is it a conflict?
	again := client.Tenants.Options.Create(ctx, tenantoptions.CreateOptions{Body: map[string]any{"category": category, "key": key, "value": "3"}})
	t.Logf("create of an existing option: status=%d err=%v", again.HTTPStatus, again.Err)

	require.NoError(t, client.Tenants.Options.Delete(ctx, category, key, tenantoptions.DeleteOptions{}).Err)

	secret := "credentials." + key
	requireUpsert(t, op.StatusCreated, client.Tenants.Options.Upsert(ctx, category, secret, value("s1")))
	t.Cleanup(func() {
		client.Tenants.Options.Delete(context.Background(), category, secret, tenantoptions.DeleteOptions{})
	})
	read := client.Tenants.Options.Get(ctx, category, secret, tenantoptions.GetOptions{})
	t.Logf("read of an encrypted option: status=%d value=%q", read.HTTPStatus, read.Data.Value())
	requireUpsert(t, op.StatusUpdated, client.Tenants.Options.Upsert(ctx, category, secret, value("s1")))
	require.NoError(t, client.Tenants.Options.Delete(ctx, category, secret, tenantoptions.DeleteOptions{}).Err)
}

func Test_RetentionRulesUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	// a type which no data has, so the rule deletes nothing
	ruleType := "ci_upsert_" + testingutils.RandomString(12)
	rule := func(maximumAge any) retentionrules.UpsertOptions {
		body := map[string]any{"dataType": "EVENT", "type": ruleType}
		if maximumAge != nil {
			body["maximumAge"] = maximumAge
		}
		return retentionrules.UpsertOptions{Body: body, CreateFragments: []model.Fragment{model.Frag("editable", true)}}
	}

	created := requireUpsert(t, op.StatusCreated, client.RetentionRules.Upsert(ctx, rule(30)))
	t.Cleanup(func() {
		client.RetentionRules.Delete(context.Background(), created.Data.ID(), retentionrules.DeleteOptions{})
	})
	t.Logf("created rule: %s", created.Data.Bytes())

	same := requireUpsert(t, op.StatusSkipped, client.RetentionRules.Upsert(ctx, rule(30)))
	assert.Equal(t, created.Data.ID(), same.Data.ID())
	requireUpsert(t, op.StatusSkipped, client.RetentionRules.Upsert(ctx, rule("30")))

	updated := requireUpsert(t, op.StatusUpdated, client.RetentionRules.Upsert(ctx, rule(60)))
	assert.Equal(t, created.Data.ID(), updated.Data.ID())
	got := client.RetentionRules.Get(ctx, created.Data.ID(), retentionrules.GetOptions{})
	require.NoError(t, got.Err)
	assert.EqualValues(t, 60, got.Data.MaximumAge())
	assert.Equal(t, ruleType, got.Data.Get("type").String(), "the rule applies to the same data")
	assert.Equal(t, "EVENT", got.Data.DataType())

	require.NoError(t, client.RetentionRules.Delete(ctx, created.Data.ID(), retentionrules.DeleteOptions{}).Err)
}

func Test_ApplicationsUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	name := "ci-upsert-" + strings.ToLower(testingutils.RandomString(12))
	ref := client.Applications.ByName(name, "EXTERNAL")
	opt := applications.UpsertOptions{Body: map[string]any{
		"key":         name + "-key",
		"externalUrl": "https://example.com",
	}}

	created := requireUpsert(t, op.StatusCreated, client.Applications.Upsert(ctx, ref, opt))
	t.Cleanup(func() {
		client.Applications.Delete(context.Background(), created.Data.ID(), applications.DeleteOptions{})
	})

	same := requireUpsert(t, op.StatusSkipped, client.Applications.Upsert(ctx, ref, opt))
	assert.Equal(t, created.Data.ID(), same.Data.ID())

	updated := requireUpsert(t, op.StatusUpdated, client.Applications.Upsert(ctx, "name:"+name, applications.UpsertOptions{
		Body: map[string]any{"externalUrl": "https://example.org"},
	}))
	assert.Equal(t, created.Data.ID(), updated.Data.ID())
	assert.Equal(t, "https://example.org", updated.Data.Get("externalUrl").String())

	require.NoError(t, client.Applications.Delete(ctx, created.Data.ID(), applications.DeleteOptions{}).Err)
}

func Test_RemoteAccessConfigurationsUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	device := testcore.CreateDevice(t, client).Data.ID()
	name := "ci-upsert-" + testingutils.RandomString(12)
	opt := func(body map[string]any) configurations.UpsertOptions {
		body["protocol"] = "PASSTHROUGH"
		return configurations.UpsertOptions{Body: body, CreateFragments: []model.Fragment{
			model.Frag("hostname", "127.0.0.1"),
		}}
	}

	created := requireUpsert(t, op.StatusCreated, client.RemoteAccess.Configurations.Upsert(ctx, device, name, opt(map[string]any{"port": 22, "credentialsType": "NONE"})))
	t.Cleanup(func() {
		client.RemoteAccess.Configurations.Delete(context.Background(), device, created.Data.ID(), configurations.DeleteOptions{})
	})
	requireUpsert(t, op.StatusSkipped, client.RemoteAccess.Configurations.Upsert(ctx, device, name, opt(map[string]any{"port": 22, "credentialsType": "NONE"})))
	updated := requireUpsert(t, op.StatusUpdated, client.RemoteAccess.Configurations.Upsert(ctx, device, name, opt(map[string]any{"port": 2222})))
	assert.Equal(t, created.Data.ID(), updated.Data.ID())
	got := client.RemoteAccess.Configurations.Get(ctx, device, created.Data.ID(), configurations.GetOptions{})
	require.NoError(t, got.Err)
	assert.Equal(t, 2222, got.Data.Port())
	assert.Equal(t, "127.0.0.1", got.Data.Hostname())

	// the platform does not return the password, so an update needs it again
	withPassword, password := name+"-password", testingutils.RandomString(16)
	stored := requireUpsert(t, op.StatusCreated, client.RemoteAccess.Configurations.Upsert(ctx, device, withPassword,
		opt(map[string]any{"port": 22, "credentialsType": "USER_PASS", "username": "ci", "password": password})))
	t.Cleanup(func() {
		client.RemoteAccess.Configurations.Delete(context.Background(), device, stored.Data.ID(), configurations.DeleteOptions{})
	})
	requireUpsert(t, op.StatusSkipped, client.RemoteAccess.Configurations.Upsert(ctx, device, withPassword, opt(map[string]any{"port": 22})))
	require.Error(t, client.RemoteAccess.Configurations.Upsert(ctx, device, withPassword, opt(map[string]any{"port": 23})).Err)
	requireUpsert(t, op.StatusUpdated, client.RemoteAccess.Configurations.Upsert(ctx, device, withPassword, opt(map[string]any{"port": 23, "password": password})))
	after := client.RemoteAccess.Configurations.Get(ctx, device, stored.Data.ID(), configurations.GetOptions{})
	require.NoError(t, after.Err)
	assert.Equal(t, 23, after.Data.Port())
	assert.Empty(t, after.Data.Get("password").String())

	require.NoError(t, client.RemoteAccess.Configurations.Delete(ctx, device, created.Data.ID(), configurations.DeleteOptions{}).Err)
}

func Test_DeviceProfilesUpsert(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := t.Context()
	name := "ci_upsert_" + testingutils.RandomString(12)
	ref := deviceprofiles.ByName(name)
	opt := deviceprofiles.UpsertOptions{Body: map[string]any{"c8y_Filter": map[string]any{"type": "ci_Device"}}}

	created := requireUpsert(t, op.StatusCreated, client.DeviceProfiles.Upsert(ctx, ref, opt))
	t.Cleanup(func() {
		client.DeviceProfiles.Delete(context.Background(), created.Data.ID(), deviceprofiles.DeleteOptions{})
	})
	assert.Equal(t, deviceprofiles.TypeProfile, created.Data.Type())

	requireUpsert(t, op.StatusSkipped, client.DeviceProfiles.Upsert(ctx, ref, opt))
	updated := requireUpsert(t, op.StatusUpdated, client.DeviceProfiles.Upsert(ctx, ref, deviceprofiles.UpsertOptions{
		Body: map[string]any{"c8y_Filter": map[string]any{"type": "ci_Other"}},
	}))
	assert.Equal(t, created.Data.ID(), updated.Data.ID())
	assert.Equal(t, "ci_Other", updated.Data.Get("c8y_Filter.type").String())

	require.NoError(t, client.DeviceProfiles.Delete(ctx, created.Data.ID(), deviceprofiles.DeleteOptions{}).Err)
}
