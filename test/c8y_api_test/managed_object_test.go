package api_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ManagedObjectCreation(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	result := client.ManagedObjects.Create(context.Background(), managedobjects.CreateOptions{Body: map[string]any{
		"name": testingutils.RandomString(16),
	}})
	require.NoError(t, result.Err)
	assert.Equal(t, result.Data.Length(), 1)

	// decode to custom model
	mo, err := result.Data.Decode[model.ManagedObject]()
	require.NoError(t, err)
	assert.Equal(t, mo.ID, result.Data.ID())

	// Delete object
	result2 := client.ManagedObjects.Delete(context.Background(), result.Data.ID(), managedobjects.DeleteOptions{})
	assert.NoError(t, result2.Err)
}

func Test_ManagedObjectList(t *testing.T) {
	client := testcore.CreateTestClient(t)
	// client.SetDebug(true)

	result := client.ManagedObjects.List(context.Background(), managedobjects.ListOptions{})
	assert.NoError(t, result.Err)
	assert.GreaterOrEqual(t, result.Data.Length(), 1)

	// iterate over the jsondocs
	for item := range result.Data.Iter() {
		fmt.Printf("id=%s, %s\n", item.Get("id").String(), item.Bytes())
	}

	// iterate over items but decode them into a custom object
	for item := range jsondoc.DecodeIter[model.ManagedObject](result.Data.Iter()) {
		fmt.Printf("id=%s, %s\n", item.ID, item.CreationTime)
	}

	// paginate over all items
	count := 0
	it := client.ManagedObjects.ListAll(context.Background(), managedobjects.ListOptions{
		Type: "thin-edge.io",
	})
	for item := range it.Items() {
		fmt.Printf("count=%d | id=%s, type=%s\n", count, item.ID(), item.Type())
		count += 1
		if count > 3000 {
			break
		}
	}
	if err := it.Err(); err != nil {
		t.Fatalf("pagination error: %v", err)
	}

	// paginate over first N items
	count = 0
	it2 := client.ManagedObjects.ListAll(context.Background(), managedobjects.ListOptions{
		Type: "thin-edge.io",
		PaginationOptions: pagination.PaginationOptions{
			MaxItems: 10,
		},
	})
	for item := range it2.Items() {
		fmt.Printf("count=%d | id=%s, type=%s\n", count, item.ID(), item.Type())
	}
	if err := it2.Err(); err != nil {
		t.Fatalf("pagination error: %v", err)
	}
}

func Test_ManagedObjectCRUD(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	// Create
	name := testingutils.RandomString(16)
	createResult := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{
		"name":         name,
		"type":         "test_device",
		"c8y_IsDevice": map[string]any{},
	}})
	assert.NoError(t, createResult.Err)
	assert.Equal(t, "Created", string(createResult.Status))
	assert.NotEmpty(t, createResult.Data.ID())
	assert.Equal(t, name, createResult.Data.Name())

	id := createResult.Data.ID()

	// Get
	getResult := client.ManagedObjects.Get(ctx, id, managedobjects.GetOptions{})
	assert.NoError(t, getResult.Err)
	assert.Equal(t, "OK", string(getResult.Status))
	assert.Equal(t, id, getResult.Data.ID())
	assert.Equal(t, name, getResult.Data.Name())

	// Update
	newName := testingutils.RandomString(16)
	updateResult := client.ManagedObjects.Update(ctx, id, managedobjects.UpdateOptions{Body: map[string]any{
		"name": newName,
	}})
	assert.NoError(t, updateResult.Err)
	assert.Equal(t, "Updated", string(updateResult.Status))
	assert.Equal(t, id, updateResult.Data.ID())
	assert.Equal(t, newName, updateResult.Data.Name())

	// Delete
	deleteResult := client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{})
	assert.NoError(t, deleteResult.Err)

	// Verify deleted
	getAfterDelete := client.ManagedObjects.Get(ctx, id, managedobjects.GetOptions{})
	assert.Error(t, getAfterDelete.Err)
	assert.True(t, api.ErrHasStatus(getAfterDelete.Err, 404))
}

func Test_ManagedObjectDeleteWithPrompt(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	mo := testcore.CreateManagedObject(t, client)
	assert.NoError(t, mo.Err)

	ctx := context.Background()
	deferredCtx := api.WithDeferredExecution(ctx, true)
	req := client.ManagedObjects.Delete(deferredCtx, mo.Data.ID(), managedobjects.DeleteOptions{})

	if req.Request != nil {
		if api.IsDeferredExecution(req.Request.Context()) {
			fmt.Printf("Confirm deletion of %#v", req.Meta)
		}
	}

	result := req.Execute(ctx)
	assert.NoError(t, result.Err)
}

func Test_ManagedObjectGetByName(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	mo := testcore.CreateManagedObject(t, client)
	assert.NoError(t, mo.Err)

	ctx := context.Background()
	deferredCtx := api.WithDeferredExecution(ctx, true)
	name := mo.Data.Name()
	namePattern := name[0:len(name)-4] + "*"
	source := client.ManagedObjects.ByName(namePattern)
	req := client.ManagedObjects.Delete(deferredCtx, source, managedobjects.DeleteOptions{})

	if req.Request != nil {
		if api.IsDeferredExecution(req.Request.Context()) {
			fmt.Printf("Confirm deletion of %#v", req.Meta["name"])
		}
	}

	result := req.Execute(ctx)
	assert.NoError(t, result.Err)
}

func Test_ManagedObject_GetOrCreateByNameExists_Deferred(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	// Create a managed object
	mo := testcore.CreateManagedObject(t, client)
	assert.NoError(t, mo.Err)

	// It should retrieve the existing managed object instead of creating it
	deferredCtx := api.WithDeferredExecution(context.Background(), true)
	name := mo.Data.Name()
	namePattern := name[0:len(name)-4] + "*"
	req := client.ManagedObjects.GetOrCreate(deferredCtx, managedobjects.ByName(namePattern), managedobjects.CreateOptions{Body: map[string]any{
		"foo": "bar",
	}})

	assert.True(t, op.IsDeferred(req))
	assert.NotEmpty(t, req.Meta["operation"])

	result := req.Execute(context.Background())
	assert.NoError(t, result.Err)
	assert.False(t, result.Data.Exists("foo"))
	assert.Equal(t, mo.Data.ID(), result.Data.ID())
}

func Test_ManagedObject_GetOrCreateByNameNotExists_Deferred(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	// It should create a new managed object as an existing one matching the same name does not exist
	deferredCtx := api.WithDeferredExecution(context.Background(), true)
	name := testingutils.RandomString(16)
	req := client.ManagedObjects.GetOrCreate(deferredCtx, managedobjects.ByName(name), managedobjects.CreateOptions{Body: map[string]any{
		"foo": "bar",
	}})

	assert.True(t, op.IsDeferred(req))
	assert.NotEmpty(t, req.Meta["operation"])
	result := req.Execute(context.Background())
	t.Cleanup(func() {
		client.ManagedObjects.Delete(context.Background(), result.Data.ID(), managedobjects.DeleteOptions{})
	})
	assert.NoError(t, result.Err)
	assert.True(t, result.Data.Exists("foo"))
	assert.NotEmpty(t, result.Data.ID())
}
