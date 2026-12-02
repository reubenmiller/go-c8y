package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users/currentuser"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
)

func Test_CurrentUser(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	// get
	currentUser := client.Users.Current.Get(context.Background(), currentuser.GetOptions{})
	assert.NoError(t, currentUser.Err)
	assert.NotNil(t, currentUser)
	assert.NotEmpty(t, currentUser.Data.ID())

	// update - don't modify the current test user
	// updatedUser, err := client.Users.Current.Update(context.Background(), model.User{
	// 	CustomProperties: map[string]any{
	// 		"ci_testing": testingutils.RandomString(16),
	// 	},
	// })
	// assert.NoError(t, err)
	// assert.NotNil(t, updatedUser)
}
