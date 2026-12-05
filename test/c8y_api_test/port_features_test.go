package api_test

import (
	"context"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/features"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_GetFeatures(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	// List features
	result := client.Features.List(ctx, features.ListOptions{})

	require.NoError(t, result.Err)
	assert.Equal(t, 200, result.HTTPStatus)

	featureList, err := result.Collect()
	require.NoError(t, err)
	assert.Greater(t, len(featureList), 0, "Feature array should not be empty")

	// Get single feature
	feature := featureList[0]
	getResult := client.Features.Get(ctx, feature.Key(), features.GetOptions{})

	require.NoError(t, getResult.Err)
	assert.Equal(t, 200, getResult.HTTPStatus)
	assert.Equal(t, feature.Key(), getResult.Data.Key())
	assert.Equal(t, feature.Phase(), getResult.Data.Phase())
	assert.Equal(t, feature.Active(), getResult.Data.Active())
	assert.Empty(t, getResult.Data.TenantID(), "Feature tenant id should not be set")
}
