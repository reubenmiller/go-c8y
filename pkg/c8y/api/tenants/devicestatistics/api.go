// Package devicestatistics provides a client service for the Cumulocity
// Device Statistics API.
//
// The package covers two endpoints:
//
//  1. Monthly device statistics per tenant:
//     GET /tenant/statistics/device/{tenantId}/monthly/{date}
//
//  2. Daily device statistics per tenant:
//     GET /tenant/statistics/device/{tenantId}/daily/{date}
//
// Both endpoints return a DeviceStatisticsCollection which is optionally
// filterable by a specific device ID.
//
// Required roles: ROLE_TENANT_STATISTICS_READ
package devicestatistics

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

// Endpoint templates — {tenantId} and {date} are path parameters.
var (
	apiDeviceStatisticsMonthly = "/tenant/statistics/device/{tenantId}/monthly/{date}"
	apiDeviceStatisticsDaily   = "/tenant/statistics/device/{tenantId}/daily/{date}"
)

// Path-parameter names.
const (
	paramDate = "date"
)

// resultProperty is the JSON key wrapping the device-statistics array in a
// collection response.
//
// OAS DeviceStatisticsCollection uses "statistics" as the array key (the same
// name as the paging-statistics object used in other collection types, but
// DeviceStatisticsCollection has no separate paging-statistics object).
const resultProperty = "statistics"

// newService creates a new Service backed by the provided httpcore.Service.
func newService(s *httpcore.Service) *Service {
	return &Service{svc: *s}
}

// Service provides access to the Cumulocity Device Statistics API.
type Service struct {
	svc httpcore.Service
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// ListMonthlyOptions are the options of [Service.ListMonthly] and
// [Service.ListAllMonthly]: the query parameters of the monthly device-statistics
// endpoint.
type ListMonthlyOptions struct {
	// Tenant is the ID of the tenant to query. Leave empty to use the
	// client default (the tenant from the configured credentials).
	Tenant string `url:"-"`

	// Date is the date of the query in YYYY-MM-dd format.
	// For monthly queries the day component is ignored.
	Date string `url:"-"`

	// DeviceID optionally filters the results to a single device.
	DeviceID string `url:"deviceId,omitempty"`

	// Pagination options (currentPage, pageSize, withTotalPages).
	pagination.PaginationOptions
}

// ListDailyOptions are the options of [Service.ListDaily] and
// [Service.ListAllDaily]. It has the fields of [ListMonthlyOptions]; Date is the
// day of the query in YYYY-MM-dd format.
type ListDailyOptions ListMonthlyOptions

// ---------------------------------------------------------------------------
// Monthly
// ---------------------------------------------------------------------------

// ListMonthly retrieves a single page of device statistics for the given
// month. The Date field of opt must be in YYYY-MM-dd format; the day
// component is ignored by the platform.
func (s *Service) ListMonthly(ctx context.Context, opt ListMonthlyOptions) op.Result[jsonmodels.DeviceStatistics] {
	return httpcore.ExecuteCollection(ctx, s.listB(apiDeviceStatisticsMonthly, opt), resultProperty, "", jsonmodels.NewDeviceStatistics)
}

// ListAllMonthly returns a lazy iterator that transparently pages through all
// monthly device statistics for the given month.
func (s *Service) ListAllMonthly(ctx context.Context, opts ListMonthlyOptions) *pagination.Iterator[jsonmodels.DeviceStatistics] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.DeviceStatistics] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.ListMonthly(ctx, o)
		},
		jsonmodels.NewDeviceStatistics,
	)
}

// listB builds the request of a list of the statistics at the endpoint url.
func (s *Service) listB(url string, opt ListMonthlyOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramDate, opt.Date).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(url)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// ---------------------------------------------------------------------------
// Daily
// ---------------------------------------------------------------------------

// ListDaily retrieves a single page of device statistics for the given day.
// The Date field of opt must be in YYYY-MM-dd format.
func (s *Service) ListDaily(ctx context.Context, opt ListDailyOptions) op.Result[jsonmodels.DeviceStatistics] {
	return httpcore.ExecuteCollection(ctx, s.listB(apiDeviceStatisticsDaily, ListMonthlyOptions(opt)), resultProperty, "", jsonmodels.NewDeviceStatistics)
}

// ListAllDaily returns a lazy iterator that transparently pages through all
// daily device statistics for the given day.
func (s *Service) ListAllDaily(ctx context.Context, opts ListDailyOptions) *pagination.Iterator[jsonmodels.DeviceStatistics] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.DeviceStatistics] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.ListDaily(ctx, o)
		},
		jsonmodels.NewDeviceStatistics,
	)
}

func init() { servicefactory.Register(newService) }
