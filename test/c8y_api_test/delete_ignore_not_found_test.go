package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Calling IgnoreNotFound again on an already skipped delete keeps it skipped.
func TestManagedObject_Delete_IgnoreNotFound_Twice(t *testing.T) {
	client := testcore.CreateTestClient(t)
	result := client.ManagedObjects.Delete(context.Background(), "99999999", managedobjects.DeleteOptions{}).IgnoreNotFound()

	assert.NoError(t, result.Err)
	assert.Equal(t, op.StatusSkipped, result.Status)
	assert.Equal(t, http.StatusNotFound, result.HTTPStatus)
}

// Only 404 is ignored: other errors from a delete are still returned.
func TestManagedObject_Delete_KeepsOtherErrors(t *testing.T) {
	client := testcore.CreateTestClientNoAuth(t)
	result := client.ManagedObjects.Delete(context.Background(), "99999999", managedobjects.DeleteOptions{})

	assert.Error(t, result.Err)
	assert.Equal(t, http.StatusUnauthorized, result.HTTPStatus)
	assert.Equal(t, op.StatusFailed, result.Status)
}

// The not-found behaviour applies to the other services' deletes too.
func TestEvent_Delete_NotFound(t *testing.T) {
	client := testcore.CreateTestClient(t)
	result := client.Events.Delete(context.Background(), "99999999", events.DeleteOptions{})

	assert.Error(t, result.Err)
	assert.True(t, api.IsNotFound(result.Err))
	assert.Equal(t, http.StatusNotFound, result.HTTPStatus)

	// the caller opts in to an idempotent delete
	ignored := result.IgnoreNotFound()
	assert.NoError(t, ignored.Err)
	assert.Equal(t, op.StatusSkipped, ignored.Status)
	assert.Equal(t, http.StatusNotFound, ignored.HTTPStatus)
}

// compile-cost: op.IgnoreStatusCodes is the opt-in for any other status. It
// does what IgnoreNotFound does for the codes it is given, and leaves other
// errors alone.
func TestEvent_Update_IgnoreStatusCodes(t *testing.T) {
	client := testcore.CreateTestClient(t)
	failed := client.Events.Update(context.Background(), "99999999", events.UpdateOptions{Body: map[string]any{"text": "x"}})
	require.Error(t, failed.Err)
	assert.True(t, api.IsNotFound(failed.Err))
	assert.False(t, op.IsSuccess(failed))

	ignored := op.IgnoreStatusCodes(failed, http.StatusNotFound, http.StatusConflict)
	assert.NoError(t, ignored.Err)
	assert.Equal(t, http.StatusNotFound, ignored.HTTPStatus)
	assert.Equal(t, op.StatusSkipped, ignored.Status)
	assert.True(t, ignored.Idempotent)
	assert.True(t, op.IsSuccess(ignored))

	other := op.IgnoreStatusCodes(failed, http.StatusConflict)
	assert.Error(t, other.Err, "a status which is not listed stays an error")
	assert.Equal(t, op.StatusFailed, other.Status)
}

// compile-cost: a deferred result is not a success until it is executed.
func TestEvent_Delete_DeferredIsNotSuccess(t *testing.T) {
	client := testcore.CreateTestClient(t)
	prepared := client.Events.Delete(api.WithDeferredExecution(context.Background(), true), "99999999", events.DeleteOptions{})
	assert.True(t, op.IsDeferred(prepared))
	assert.False(t, op.IsSuccess(prepared))

	executed := prepared.Execute(api.WithDryRun(context.Background(), true))
	assert.False(t, op.IsDeferred(executed))
	assert.True(t, op.IsSuccess(executed))
}
