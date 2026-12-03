package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/loginoptions"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_LoginOptions_Lifecycle(t *testing.T) {
	testcore.SkipLive(t)
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	createRes := client.LoginOptions.Create(ctx, loginoptions.CreateOptions{Body: map[string]any{
		"type":                 "OAUTH2",
		"grantType":            "AUTHORIZATION_CODE",
		"userManagementSource": "INTERNAL",
		"visibleOnLoginPage":   true,
	}})
	require.NoError(t, createRes.Err)
	id := createRes.Data.ID()
	require.NotEmpty(t, id)

	getRes := client.LoginOptions.Get(ctx, id, loginoptions.GetOptions{})
	require.NoError(t, getRes.Err)
	assert.Equal(t, id, getRes.Data.ID())

	updRes := client.LoginOptions.Update(ctx, id, loginoptions.UpdateOptions{Body: map[string]any{
		"visibleOnLoginPage": false,
	}})
	require.NoError(t, updRes.Err)

	listRes := client.LoginOptions.List(ctx, loginoptions.ListOptions{})
	require.NoError(t, listRes.Err)

	itAll := client.LoginOptions.ListAll(ctx, loginoptions.ListOptions{})
	require.NoError(t, itAll.Err())

	noAuth := client.LoginOptions.ListNoAuth(ctx, loginoptions.ListNoAuthOptions{})
	require.NoError(t, noAuth.Err)

	restrictRes := client.LoginOptions.Restrict(ctx, id, loginoptions.RestrictOptions{
		OnlyManagementTenantAccess: true,
	})
	require.NoError(t, restrictRes.Err)

	updateAccessRes := client.LoginOptions.UpdateAccess(ctx, id, loginoptions.UpdateAccessOptions{
		TargetTenant: "t12345",
	})
	require.NoError(t, updateAccessRes.Err)

	bodyRes := client.LoginOptions.UpdateAccess(ctx, id, loginoptions.UpdateAccessOptions{
		Body:                       map[string]any{"onlyManagementTenantAccess": false},
		OnlyManagementTenantAccess: true,
	})
	require.NoError(t, bodyRes.Err)

	// a body which cannot be encoded fails before a request is sent
	badRes := client.LoginOptions.UpdateAccess(ctx, id, loginoptions.UpdateAccessOptions{
		Body:                       make(chan int),
		OnlyManagementTenantAccess: true,
	})
	require.Error(t, badRes.Err)

	delRes := client.LoginOptions.Delete(ctx, id, loginoptions.DeleteOptions{})
	require.NoError(t, delRes.Err)
}
