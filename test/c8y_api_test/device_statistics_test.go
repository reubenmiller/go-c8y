package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/devicestatistics"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Monthly device statistics
// ---------------------------------------------------------------------------

func Test_DeviceStatistics_Monthly_DryRun(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithMockResponses(api.WithDryRun(context.Background(), true), true)

	result := client.Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListMonthlyOptions{
		Tenant: "t123",
		Date:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	})

	assert.NoError(t, result.Err)
	assert.Equal(t, http.StatusOK, result.HTTPStatus)
}

func Test_DeviceStatistics_Monthly_RequestInspection(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	prepared := client.Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListMonthlyOptions{
		Tenant: "t123",
		Date:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	})

	require.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Equal(t, http.MethodGet, prepared.Request.Method)
	assert.Contains(t, prepared.Request.URL.Path, "/tenant/statistics/device/t123/monthly/2024-01-01")

	// Execute with dry run to confirm full round-trip
	result := prepared.Execute(api.WithDryRun(context.Background(), true))
	assert.False(t, op.IsDeferred(result))
	assert.NoError(t, result.Err)
}

func Test_DeviceStatistics_Monthly_DeviceIDFilter(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	prepared := client.Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListMonthlyOptions{
		Tenant:   "t123",
		Date:     time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		DeviceID: "12345",
	})

	require.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Contains(t, prepared.Request.URL.Path, "/tenant/statistics/device/t123/monthly/2024-01-01")
	assert.Contains(t, prepared.Request.URL.RawQuery, "deviceId=12345")
}

func Test_DeviceStatistics_Monthly_Pagination(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	opts := devicestatistics.ListMonthlyOptions{
		Tenant: "t123",
		Date:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	opts.PageSize = 10
	opts.WithTotalPages = true

	prepared := client.Tenants.DeviceStatistics.ListMonthly(ctx, opts)

	require.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Contains(t, prepared.Request.URL.RawQuery, "pageSize=10")
	assert.Contains(t, prepared.Request.URL.RawQuery, "withTotalPages=true")
}

// ---------------------------------------------------------------------------
// Daily device statistics
// ---------------------------------------------------------------------------

func Test_DeviceStatistics_Daily_DryRun(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithMockResponses(api.WithDryRun(context.Background(), true), true)

	result := client.Tenants.DeviceStatistics.ListDaily(ctx, devicestatistics.ListDailyOptions{
		Tenant: "t123",
		Date:   time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
	})

	assert.NoError(t, result.Err)
	assert.Equal(t, http.StatusOK, result.HTTPStatus)
}

func Test_DeviceStatistics_Daily_RequestInspection(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	prepared := client.Tenants.DeviceStatistics.ListDaily(ctx, devicestatistics.ListDailyOptions{
		Tenant: "t123",
		Date:   time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
	})

	require.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Equal(t, http.MethodGet, prepared.Request.Method)
	assert.Contains(t, prepared.Request.URL.Path, "/tenant/statistics/device/t123/daily/2024-01-15")

	// Execute with dry run
	result := prepared.Execute(api.WithDryRun(context.Background(), true))
	assert.False(t, op.IsDeferred(result))
	assert.NoError(t, result.Err)
}

func Test_DeviceStatistics_Daily_DeviceIDFilter(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	prepared := client.Tenants.DeviceStatistics.ListDaily(ctx, devicestatistics.ListDailyOptions{
		Tenant:   "t123",
		Date:     time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
		DeviceID: "67890",
	})

	require.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Contains(t, prepared.Request.URL.Path, "/tenant/statistics/device/t123/daily/2024-01-15")
	assert.Contains(t, prepared.Request.URL.RawQuery, "deviceId=67890")
}

func Test_DeviceStatistics_Daily_Pagination(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDeferredExecution(context.Background(), true)

	opts := devicestatistics.ListDailyOptions{
		Tenant: "t123",
		Date:   time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
	}
	opts.PageSize = 20

	prepared := client.Tenants.DeviceStatistics.ListDaily(ctx, opts)

	require.True(t, op.IsDeferred(prepared))
	require.NotNil(t, prepared.Request)
	assert.Contains(t, prepared.Request.URL.RawQuery, "pageSize=20")
}

func Test_DeviceStatistics_ListAll_DryRun(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDryRun(context.Background(), true)
	paging := pagination.PaginationOptions{PageSize: 5, MaxItems: 5}

	monthly := client.Tenants.DeviceStatistics.ListAllMonthly(ctx, devicestatistics.ListMonthlyOptions{
		Tenant:            "t123",
		Date:              time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		PaginationOptions: paging,
	})
	for _, err := range monthly.Items() {
		require.NoError(t, err)
	}
	assert.NoError(t, monthly.Err())

	daily := client.Tenants.DeviceStatistics.ListAllDaily(ctx, devicestatistics.ListDailyOptions{
		Tenant:            "t123",
		Date:              time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
		DeviceID:          "12345",
		PaginationOptions: paging,
	})
	for _, err := range daily.Items() {
		require.NoError(t, err)
	}
	assert.NoError(t, daily.Err())
}
