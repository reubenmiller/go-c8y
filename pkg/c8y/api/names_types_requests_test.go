package api

// The requests of the options which round 7c retyped (the typed enums of
// package types, a duration and a date) are the same bytes as before the
// change (openspec/changes/names-types-and-surface, design D3 and D4).

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/devicestatistics"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/ui/plugins"
)

func TestNamesTypes_TypedFiltersSendTheSameQuery(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(c *Client) error
		want string
	}{
		{"applications two types", func(c *Client) error {
			return c.Applications.List(ctx, applications.ListOptions{
				Type:         []types.ApplicationType{types.ApplicationTypeExternal, types.ApplicationTypeHosted},
				Availability: types.ApplicationAvailabilityMarket,
			}).Err
		}, "GET /application/applications?availability=MARKET&type=EXTERNAL%2CHOSTED | ct= | accept=application/json | "},
		{"applications one element with a comma", func(c *Client) error {
			return c.Applications.List(ctx, applications.ListOptions{
				Type: []types.ApplicationType{"EXTERNAL,HOSTED"},
			}).Err
		}, "GET /application/applications?type=EXTERNAL%2CHOSTED | ct= | accept=application/json | "},
		{"applications no filter", func(c *Client) error {
			return c.Applications.List(ctx, applications.ListOptions{}).Err
		}, "GET /application/applications | ct= | accept=application/json | "},
		{"ui plugins", func(c *Client) error {
			return c.UIPlugins.List(ctx, plugins.ListOptions{
				Type:         []types.ApplicationType{types.ApplicationTypeHosted},
				Availability: types.ApplicationAvailabilityShared,
			}).Err
		}, "GET /application/applications?availability=SHARED&hasVersions=true&type=HOSTED | ct= | accept=application/json | "},
		{"series aggregation functions", func(c *Client) error {
			return c.Measurements.ListSeries(ctx, measurements.ListSeriesOptions{
				Source:              "7",
				DateFrom:            time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
				DateTo:              time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
				AggregationFunction: []types.MeasurementAggregationFunction{types.MeasurementAggregationMin, types.MeasurementAggregationStdDevPop},
			}).Err
		}, "GET /measurement/measurements/series?aggregationFunction=min&aggregationFunction=stdDevPop&dateFrom=2026-03-01T00%3A00%3A00Z&dateTo=2026-03-02T00%3A00%3A00Z&source=7 | ct= | accept=application/json | "},
		{"series without dates", func(c *Client) error {
			return c.Measurements.ListSeries(ctx, measurements.ListSeriesOptions{
				Source: "7",
				Series: []string{"c8y_Temperature.T"},
			}).Err
		}, "GET /measurement/measurements/series?series=c8y_Temperature.T&source=7 | ct= | accept=application/json | "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := restRequests(t, tc.call)
			require.Len(t, lines, 1)
			assert.Equal(t, tc.want, lines[0])
		})
	}
}

func TestNamesTypes_TokenLifetime(t *testing.T) {
	ctx := context.Background()
	token := func(opt notification2.CreateTokenOptions) map[string]any {
		lines := restRequests(t, func(c *Client) error {
			return c.Notification2.CreateToken(ctx, opt).Err
		})
		require.Len(t, lines, 1)
		body := lines[0][strings.LastIndex(lines[0], "| ")+2:]
		var out map[string]any
		require.NoError(t, json.Unmarshal([]byte(body), &out))
		return out
	}

	assert.Equal(t, map[string]any{"expiresInMinutes": float64(2), "subscriber": "goc8y", "subscription": "s"},
		token(notification2.CreateTokenOptions{ExpiresIn: 90 * time.Second, Subscription: "s"}), "90 s are rounded up to 2 minutes")
	assert.Equal(t, map[string]any{"expiresInMinutes": float64(60), "subscriber": "goc8y", "subscription": "s"},
		token(notification2.CreateTokenOptions{ExpiresIn: time.Hour, Subscription: "s"}))
	assert.Equal(t, map[string]any{"expiresInMinutes": float64(1), "subscriber": "goc8y", "subscription": "s"},
		token(notification2.CreateTokenOptions{ExpiresIn: time.Second, Subscription: "s"}), "less than a minute is one minute")
	assert.Equal(t, map[string]any{"subscriber": "goc8y", "subscription": "s"},
		token(notification2.CreateTokenOptions{Subscription: "s"}), "zero leaves the lifetime to the platform")
}

func TestNamesTypes_StatisticsDate(t *testing.T) {
	ctx := context.Background()

	t.Run("the local calendar day of the time is sent", func(t *testing.T) {
		// 2026-03-01 00:30 in UTC+13 is 2026-02-28 11:30 UTC: the date of the time itself is sent
		plus13 := time.Date(2026, 3, 1, 0, 30, 0, 0, time.FixedZone("UTC+13", 13*3600))
		for name, call := range map[string]func(c *Client) error{
			"monthly": func(c *Client) error {
				return c.Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListMonthlyOptions{Date: plus13}).Err
			},
			"daily": func(c *Client) error {
				return c.Tenants.DeviceStatistics.ListDaily(ctx, devicestatistics.ListDailyOptions{Date: plus13}).Err
			},
		} {
			lines := restRequests(t, call)
			require.Len(t, lines, 1, name)
			assert.Contains(t, lines[0], "/"+name+"/2026-03-01 ", name)
		}
	})

	t.Run("a zero date fails before the request", func(t *testing.T) {
		lines := restRequests(t, func(c *Client) error {
			res := c.Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListMonthlyOptions{})
			assert.True(t, errors.Is(res.Err, core.ErrEmptyID), "%v", res.Err)
			return res.Err
		})
		assert.Empty(t, lines)
	})
}

// The renamed collection writes send the requests of DeleteList, UpdateList and
// CreateList (service-shape delta, "Collection writes are named Many").
func TestNamesTypes_CollectionVerbsSendTheSameRequests(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(c *Client) error
		want []string
	}{
		{"alarms DeleteMany", func(c *Client) error {
			return c.Alarms.DeleteMany(ctx, alarms.DeleteManyOptions{Source: "12", Status: []types.AlarmStatus{types.AlarmStatusCleared}}).Err
		}, []string{"DELETE /alarm/alarms?source=12&status=CLEARED | ct= | accept= | "}},
		{"events DeleteMany", func(c *Client) error {
			return c.Events.DeleteMany(ctx, events.DeleteManyOptions{Source: "12", Type: "t"}).Err
		}, []string{"DELETE /event/events?source=12&type=t | ct= | accept= | "}},
		{"measurements DeleteMany", func(c *Client) error {
			return c.Measurements.DeleteMany(ctx, measurements.DeleteManyOptions{Source: "12", Type: "t"}).Err
		}, []string{"DELETE /measurement/measurements?source=12&type=t | ct= | accept= | "}},
		{"operations DeleteMany", func(c *Client) error {
			return c.Operations.DeleteMany(ctx, operations.DeleteManyOptions{DeviceID: "12", Status: types.OperationStatusPending}).Err
		}, []string{"DELETE /devicecontrol/operations?deviceId=12&status=PENDING | ct= | accept= | "}},
		{"measurements CreateMany with two measurements", func(c *Client) error {
			return c.Measurements.CreateMany(ctx, measurements.CreateManyOptions{Body: map[string]any{"measurements": []map[string]any{
				{"source": map[string]any{"id": "12"}, "type": "a"},
				{"source": map[string]any{"id": "12"}, "type": "b"},
			}}}).Err
		}, []string{`POST /measurement/measurements | ct=application/vnd.com.nsn.cumulocity.measurementcollection+json | accept=application/json | {"measurements":[{"source":{"id":"12"},"type":"a"},{"source":{"id":"12"},"type":"b"}]}` + "\n"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, restRequests(t, tc.call))
		})
	}
}
