package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/configurations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
)

func Test_RemoteAccess(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	ctx := context.Background()

	mo := testcore.CreateManagedObject(t, client)
	assert.NoError(t, mo.Err)

	client.ManagedObjects.Update(context.Background(), mo.Data.ID(), managedobjects.UpdateOptions{Body: map[string]any{
		"c8y_SupportedOperations": []string{
			"c8y_Command",
			"c8y_DeviceProfile",
			"c8y_DownloadConfigFile",
			"c8y_Firmware",
			"c8y_LogfileRequest",
			"c8y_RemoteAccessConnect",
			"c8y_Restart",
			"c8y_SoftwareUpdate",
			"c8y_UploadConfigFile",
		},
	}})

	// create
	createResult := client.RemoteAccess.Configurations.Create(ctx, mo.Data.ID(), configurations.CreateOptions{
		Body: map[string]any{
			"name":            "test",
			"hostname":        "127.0.0.1",
			"port":            22,
			"credentialsType": types.RemoteAccessCredentialsTypeNone,
			"protocol":        types.RemoteAccessProtocolPassthrough,
		},
	})
	assert.NoError(t, createResult.Err)
	assert.NotEmpty(t, createResult.Data.ID())

	// update
	updateResult := client.RemoteAccess.Configurations.Update(ctx, mo.Data.ID(), createResult.Data.ID(), configurations.UpdateOptions{Body: map[string]any{
		"name":            "test",
		"hostname":        "127.0.1.1",
		"port":            22,
		"credentialsType": types.RemoteAccessCredentialsTypeNone,
		"protocol":        types.RemoteAccessProtocolPassthrough,
	}})
	assert.NoError(t, updateResult.Err)
	assert.NotEmpty(t, updateResult.Data.ID())

	listResult := client.RemoteAccess.Configurations.List(context.Background(), mo.Data.ID(), configurations.ListOptions{})

	assert.NoError(t, listResult.Err)
	assert.GreaterOrEqual(t, listResult.Data.Length(), 1)
	for item := range op.Seq(listResult) {
		assert.NotEmpty(t, item.Hostname())
	}

	// delete
	deleteResult := client.RemoteAccess.Configurations.Delete(ctx, mo.Data.ID(), createResult.Data.ID(), configurations.DeleteOptions{})
	assert.NoError(t, deleteResult.Err)
}
