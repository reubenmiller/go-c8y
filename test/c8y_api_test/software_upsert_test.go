package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_SoftwareUpsertByName_Create(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	name := testingutils.RandomString(16)
	softwareType := "application"

	body := map[string]any{
		"name":         name,
		"type":         "c8y_Software",
		"softwareType": softwareType,
		"description":  "Initial description",
	}

	// First upsert should create
	result1 := client.Repository.Software.Items.Upsert(ctx, softwareitems.ByName(name, softwareType), softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: body}})
	assert.NoError(t, result1.Err)
	assert.Equal(t, "Created", string(result1.Status))
	assert.False(t, result1.Meta["found"].(bool))

	id1 := result1.Data.ID()

	// Second upsert with same name/type should update
	body["description"] = "Updated description"
	result2 := client.Repository.Software.Items.Upsert(ctx, softwareitems.ByName(name, softwareType), softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: body}})
	assert.NoError(t, result2.Err)
	assert.Equal(t, "Updated", string(result2.Status))
	assert.True(t, result2.Meta["found"].(bool))

	id2 := result2.Data.ID()
	assert.Equal(t, id1, id2, "Should update same software item")

	// Verify description was updated
	fetchResult := client.Repository.Software.Items.Get(ctx, id2, softwareitems.GetOptions{})
	assert.NoError(t, fetchResult.Err)
	assert.Equal(t, "Updated description", fetchResult.Data.Description())

	// Cleanup
	_ = client.Repository.Software.Items.Delete(ctx, id1, softwareitems.DeleteOptions{})
}

func Test_SoftwareUpsertWith_ArchitectureSupport(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	name := testingutils.RandomString(16)
	softwareType := "apt"
	arch := "arm64"

	body := map[string]any{
		"name":         name,
		"type":         "c8y_Software",
		"softwareType": softwareType,
		"description":  "ARM64 package",
		"deviceType":   arch,
	}

	query := "name eq '" + name + "' and softwareType eq '" + softwareType + "' and deviceType eq '" + arch + "'"

	// an upsert by query only updates: a created item would not have to match it
	missing := client.Repository.Software.Items.Upsert(ctx, softwareitems.ByQuery(query), softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: body}})
	assert.True(t, api.IsNotFound(missing.Err), "%v", missing.Err)

	created := client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByQuery(query), softwareitems.CreateOptions{Body: body})
	require.NoError(t, created.Err)
	id1 := created.Data.ID()
	t.Cleanup(func() {
		client.Repository.Software.Items.Delete(context.Background(), id1, softwareitems.DeleteOptions{})
	})

	body["description"] = "Updated ARM64 package"
	updated := client.Repository.Software.Items.Upsert(ctx, softwareitems.ByQuery(query), softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: body}})
	require.NoError(t, updated.Err)
	assert.Equal(t, op.StatusUpdated, updated.Status)
	assert.Equal(t, id1, updated.Data.ID(), "Should update same software item")

	// Verify description and deviceType
	fetchResult := client.Repository.Software.Items.Get(ctx, id1, softwareitems.GetOptions{})
	assert.NoError(t, fetchResult.Err)
	assert.Equal(t, "Updated ARM64 package", fetchResult.Data.Description())
	assert.Equal(t, arch, fetchResult.Data.Get("deviceType").String())
}

func Test_SoftwareUpsertByName_MetadataUpdate(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	name := testingutils.RandomString(16)
	softwareType := "firmware"

	// Create with initial metadata
	body1 := map[string]any{
		"name":         name,
		"type":         "c8y_Software",
		"softwareType": softwareType,
		"description":  "Version 1.0",
		"custom_field": "value1",
	}

	result1 := client.Repository.Software.Items.Upsert(ctx, softwareitems.ByName(name, softwareType), softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: body1}})
	assert.NoError(t, result1.Err)
	assert.Equal(t, "Created", string(result1.Status))

	id := result1.Data.ID()

	// Update with new metadata
	body2 := map[string]any{
		"name":         name,
		"type":         "c8y_Software",
		"softwareType": softwareType,
		"description":  "Version 2.0",
		"custom_field": "value2",
		"new_field":    "new_value",
	}

	result2 := client.Repository.Software.Items.Upsert(ctx, softwareitems.ByName(name, softwareType), softwareitems.UpsertOptions{CreateOptions: softwareitems.CreateOptions{Body: body2}})
	assert.NoError(t, result2.Err)
	assert.Equal(t, "Updated", string(result2.Status))
	assert.Equal(t, id, result2.Data.ID())

	// Verify metadata was updated
	fetchResult := client.Repository.Software.Items.Get(ctx, id, softwareitems.GetOptions{})
	assert.NoError(t, fetchResult.Err)
	assert.Equal(t, "Version 2.0", fetchResult.Data.Description())

	// Cleanup
	_ = client.Repository.Software.Items.Delete(ctx, id, softwareitems.DeleteOptions{})
}
