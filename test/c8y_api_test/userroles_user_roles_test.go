package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/userroles/roleusers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_UserRoles_Users_List_DryRun(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithMockResponses(api.WithDryRun(context.Background(), true), true)

	result := client.UserRoles.Users.List(ctx, "user1", roleusers.ListOptions{
		Tenant: "t12345",
	})

	assert.NoError(t, result.Err)
	assert.Equal(t, http.StatusOK, result.HTTPStatus)
}

func Test_UserRoles_Users_List_RequestInspection(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDryRun(context.Background(), true)

	result := client.UserRoles.Users.List(ctx, "myuser", roleusers.ListOptions{
		Tenant: "t99999",
	})

	require.NotNil(t, result.Request)
	assert.Equal(t, http.MethodGet, result.Request.Method)
	assert.Contains(t, result.Request.URL.Path, "/user/t99999/users/myuser/roles")
	assert.NotEmpty(t, result.Request.Header.Get("Accept"))
}

func Test_UserRoles_Users_List_Pagination(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	opts := roleusers.ListOptions{
		Tenant: "t12345",
	}
	opts.PageSize = 5
	opts.WithTotalElements = true

	prepared := client.UserRoles.Users.List(ctx, "user1", opts)

	require.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Contains(t, prepared.Request.URL.RawQuery, "pageSize=5")
	assert.Contains(t, prepared.Request.URL.RawQuery, "withTotalElements=true")
}
