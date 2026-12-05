package smartresttemplates

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCreateNameTakenReturnsTheConflict verifies that when the name is already
// registered the new managed object is removed and the caller gets the 409
// error (rule R10), not the existing collection.
func TestCreateNameTakenReturnsTheConflict(t *testing.T) {
	existing := existingCollection("custom_devmgmt", nil, templates(responseTemplate("dm101", "name")))
	ts := newTestServer(existing)
	ts.identityConflict = true
	defer ts.server.Close()

	result := ts.service().Create(context.Background(), CreateOptions{
		Name:              "custom_devmgmt",
		ResponseTemplates: templates(responseTemplate("dm101", "name")),
	})
	require.Error(t, result.Err)
	assert.True(t, core.ErrHasStatus(result.Err, 409))
	assert.Equal(t, 409, result.HTTPStatus)
	assert.True(t, ts.deletedMO, "the new managed object is removed")

	// the caller opts in to an idempotent create
	ignored := result.IgnoreConflict()
	require.NoError(t, ignored.Err)
	assert.Equal(t, op.StatusDuplicate, ignored.Status)
}
