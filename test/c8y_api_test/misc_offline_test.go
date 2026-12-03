package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices/currentmicroservice"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Tenants_CRUD(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	createRes := client.Tenants.Create(ctx, tenants.CreateOptions{Body: map[string]any{
		"company":    "Foo",
		"adminName":  "fooadmin",
		"adminEmail": "admin@example.com",
		"adminPass":  "secret",
		"domain":     "foo.cumulocity.com",
	}})
	require.NoError(t, createRes.Err)
	id := createRes.Data.ID()
	t.Cleanup(func() {
		client.Tenants.Delete(ctx, id, tenants.DeleteOptions{})
	})

	getRes := client.Tenants.Get(ctx, id, tenants.GetOptions{})
	require.NoError(t, getRes.Err)
	assert.Equal(t, id, getRes.Data.ID())

	updRes := client.Tenants.Update(ctx, id, tenants.UpdateOptions{Body: map[string]any{"company": "Bar"}})
	require.NoError(t, updRes.Err)

	listRes := client.Tenants.List(ctx, tenants.ListOptions{})
	require.NoError(t, listRes.Err)

	itAll := client.Tenants.ListAll(ctx, tenants.ListOptions{})
	require.NoError(t, itAll.Err())

	appRefRes := client.Tenants.ListApplicationReferences(ctx, "t12345", tenants.ListApplicationReferencesOptions{})
	require.NoError(t, appRefRes.Err)

	appRefAll := client.Tenants.ListAllApplicationReferences(ctx, "t12345", tenants.ListApplicationReferencesOptions{})
	require.NoError(t, appRefAll.Err())

	tfaRes := client.Tenants.GetTFA(ctx, "t12345", tenants.GetTFAOptions{})
	require.NoError(t, tfaRes.Err)

	updTFA := client.Tenants.UpdateTFA(ctx, "t12345", tenants.UpdateTFAOptions{Body: map[string]any{"strategy": "TOTP"}})
	require.NoError(t, updTFA.Err)
}

func Test_Devices_Registration_Lifecycle(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	createRes := client.Devices.Registration.Create(ctx, registration.CreateOptions{
		ID:   "device-001-" + t.Name(),
		Type: "c8y_Linux",
	})
	require.NoError(t, createRes.Err)
	id := createRes.Data.ID()

	getRes := client.Devices.Registration.Get(ctx, id, registration.GetOptions{})
	require.NoError(t, getRes.Err)

	listRes := client.Devices.Registration.List(ctx, registration.ListOptions{})
	require.NoError(t, listRes.Err)

	updRes := client.Devices.Registration.Update(ctx, id, registration.UpdateOptions{
		Status: "ACCEPTED",
	})
	require.NoError(t, updRes.Err)

	credRes := client.Devices.Registration.CreateCredentials(ctx, id, registration.CreateCredentialsOptions{})
	require.NoError(t, credRes.Err)

	delRes := client.Devices.Registration.Delete(ctx, id, registration.DeleteOptions{})
	require.NoError(t, delRes.Err)
}

// The body of a device request, an update and a credentials request is the
// Body with the typed fields written over it.
func Test_Devices_Registration_Body(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	deviceID := "device-body-" + t.Name()

	createRes := client.Devices.Registration.Create(ctx, registration.CreateOptions{
		Body: map[string]any{"id": "replaced", "extra": "kept"},
		ID:   deviceID,
		Type: "c8y_Linux",
	})
	require.NoError(t, createRes.Err)
	id := createRes.Data.ID()

	updRes := client.Devices.Registration.Update(ctx, id, registration.UpdateOptions{
		Body:   map[string]any{"status": "PENDING_ACCEPTANCE"},
		Status: "ACCEPTED",
	})
	require.NoError(t, updRes.Err)

	credRes := client.Devices.Registration.CreateCredentials(ctx, id, registration.CreateCredentialsOptions{
		Body: map[string]any{"securityToken": "ignored"},
	})
	require.NoError(t, credRes.Err)

	// a group reference in the body is resolved, and a failed lookup sends nothing
	missing := client.Devices.Registration.Create(ctx, registration.CreateOptions{
		Body: map[string]any{"id": deviceID + "-2", "groupId": "name:no-such-group"},
	})
	require.Error(t, missing.Err)
}

func Test_Devices_Registration_GeneratePassword(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	pw, err := client.Devices.Registration.GeneratePassword()
	require.NoError(t, err)
	assert.NotEmpty(t, pw)
}

func Test_Microservices_CurrentMicroservice(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	getRes := client.Microservices.Current.Get(ctx, currentmicroservice.GetOptions{})
	require.NoError(t, getRes.Err)

	users := client.Microservices.Current.ListUsers(ctx, currentmicroservice.ListUsersOptions{})
	require.NoError(t, users.Err)

	settings := client.Microservices.Current.ListSettings(ctx, currentmicroservice.ListSettingsOptions{})
	require.NoError(t, settings.Err)
}
