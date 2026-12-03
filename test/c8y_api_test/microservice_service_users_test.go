package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Microservices_ListServiceUsers(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	// Only the tenant that owns a microservice can read its bootstrap user.
	app, err := client.Microservices.FindFirst(ctx, microservices.ListOptions{Owner: client.Auth().Tenant})
	if err != nil || app.Owner() != client.Auth().Tenant {
		t.Skip("the tenant owns no microservice to read the service users of")
	}

	users := client.Microservices.ListServiceUsers(ctx, app.ID(), microservices.ListServiceUsersOptions{})
	require.NoError(t, users.Err)
	n := 0
	for user, err := range users.Items() {
		require.NoError(t, err)
		assert.NotEmpty(t, user.Get("tenant").String())
		n++
	}
	assert.Positive(t, n, "a microservice has at least the service user of its own tenant")

	byName := client.Microservices.ListServiceUsers(ctx, "name:"+app.Name(), microservices.ListServiceUsersOptions{})
	require.NoError(t, byName.Err, "the microservice can also be given by name")
}
