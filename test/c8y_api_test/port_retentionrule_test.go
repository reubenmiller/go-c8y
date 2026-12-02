package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/retentionrules"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_CRUD_RetentionRule(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	// Create Retention rule
	createResult := client.RetentionRules.Create(ctx, retentionrules.CreateOptions{Body: map[string]any{
		"dataType":   "ALARM",
		"maximumAge": 10,
	}})

	require.NoError(t, createResult.Err)
	assert.Equal(t, 201, createResult.HTTPStatus)
	assert.NotEmpty(t, createResult.Data.ID(), "Retention Rule should have a non-empty id")

	retentionRuleID := createResult.Data.ID()

	t.Cleanup(func() {
		client.RetentionRules.Delete(ctx, retentionRuleID, retentionrules.DeleteOptions{})
	})

	// Get retention rule by id
	getResult := client.RetentionRules.Get(ctx, retentionRuleID, retentionrules.GetOptions{})

	require.NoError(t, getResult.Err)
	assert.Equal(t, 200, getResult.HTTPStatus)
	assert.Equal(t, retentionRuleID, getResult.Data.ID())

	// Get collection of data retention rules
	listResult := client.RetentionRules.List(ctx, retentionrules.ListOptions{})

	require.NoError(t, listResult.Err)
	assert.Equal(t, 200, listResult.HTTPStatus)

	rules, err := listResult.Collect()
	require.NoError(t, err)
	assert.Greater(t, len(rules), 0, "Should have at least 1 data retention rule")

	// Delete retention rule
	deleteResult := client.RetentionRules.Delete(ctx, retentionRuleID, retentionrules.DeleteOptions{})

	require.NoError(t, deleteResult.Err)
	assert.Equal(t, 204, deleteResult.HTTPStatus)
}
