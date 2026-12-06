package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
)

func Test_DeferredExecution_GetOrCreate_ByName(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	// Prepare a get-or-create operation
	prepared := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByName("test-device"), managedobjects.CreateOptions{Type: "c8y_Device", Body: map[string]any{
		"name": "test-device",
		"type": "c8y_Device",
	}})

	// Should be deferred
	assert.True(t, op.IsDeferred(prepared), "GetOrCreate should support deferred execution")

	// Metadata should indicate operation type
	assert.Equal(t, "getOrCreate", prepared.Meta["operation"])

	// Note: We don't execute it in this test to avoid creating test data
}

func Test_DeferredExecution_GetOrCreate_ByFragment(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	// Prepare a get-or-create operation
	prepared := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByQuery("has(c8y_IsDevice)"), managedobjects.CreateOptions{Body: map[string]any{
		"name":         "test-device",
		"c8y_IsDevice": map[string]any{},
	}})

	// Should be deferred
	assert.True(t, op.IsDeferred(prepared), "GetOrCreate should support deferred execution")

	// Metadata should indicate operation type
	assert.Equal(t, "getOrCreate", prepared.Meta["operation"])
}

func Test_DeferredExecution_GetOrCreate_ByQuery(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	// Prepare a get-or-create operation
	query := "name eq 'test-device' and type eq 'c8y_Device'"
	prepared := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByQuery(query), managedobjects.CreateOptions{Body: map[string]any{
		"name": "test-device",
		"type": "c8y_Device",
	}})

	// Should be deferred
	assert.True(t, op.IsDeferred(prepared), "GetOrCreate should support deferred execution")

	// Metadata should indicate operation type
	assert.Equal(t, "getOrCreate", prepared.Meta["operation"])
}

func Test_DeferredExecution_GetOrCreate_ByExternalID(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	// Prepare a get-or-create operation
	prepared := client.ManagedObjects.GetOrCreate(ctx, managedobjects.ByExternalID("c8y_Serial", "SERIAL-12345"), managedobjects.CreateOptions{Body: map[string]any{
		"name": "test-device",
		"type": "c8y_Device",
	}})

	// Should be deferred
	assert.True(t, op.IsDeferred(prepared), "GetOrCreate should support deferred execution")

	// Metadata should indicate operation type
	assert.Equal(t, "getOrCreate", prepared.Meta["operation"])
}
