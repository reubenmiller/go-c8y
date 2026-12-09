package api_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
)

// Live check of D1 of the change paging-and-composite-correctness: for each
// entity and each Revert value, the keyset walk of ListAll at page size 5 yields
// the same ids in the same order as the offset walk, with and without dateFrom
// and dateTo. The offline version is TestTimeKeyset_OrderPerEntity.
func TestLive_TimeseriesKeysetOrder(t *testing.T) {
	testcore.SkipOffline(t, "the order of the time series collections is a platform behavior")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	device := testcore.CreateDeviceAgent(t, client) // an operation needs an agent
	devID := device.Data.ID()

	const n = 12
	start := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	for i := 0; i < n; i++ {
		at := start.Add(time.Duration(i) * time.Second)
		m := client.Measurements.Create(ctx, measurements.CreateOptions{Body: map[string]any{
			"source": map[string]any{"id": devID}, "type": "ci_KeysetOrder", "time": at.Format(time.RFC3339Nano),
			"ci_Value": map[string]any{"x": map[string]any{"value": float64(i)}},
		}})
		require.NoError(t, m.Err)
		e := client.Events.Create(ctx, events.CreateOptions{Body: map[string]any{
			"source": map[string]any{"id": devID}, "type": "ci_KeysetOrder", "text": "ci", "time": at.Format(time.RFC3339Nano),
		}})
		require.NoError(t, e.Err)
		a := client.Alarms.Create(ctx, alarms.CreateOptions{Body: map[string]any{
			"source": map[string]any{"id": devID}, "type": fmt.Sprintf("ci_KeysetOrder_%02d", i), "severity": "MINOR", "text": "ci", "time": at.Format(time.RFC3339Nano),
		}})
		require.NoError(t, a.Err)
		o := client.Operations.Create(ctx, operations.CreateOptions{Body: map[string]any{
			"deviceId": devID, "description": fmt.Sprintf("ci keyset order %02d", i), "ci_KeysetOrder": map[string]any{"i": i},
		}})
		require.NoError(t, o.Err)
	}
	testcore.SleepIfLive(3 * time.Second)

	from, to := start.Add(-time.Minute), time.Now().UTC().Add(time.Minute)
	keyset := pagination.PaginationOptions{PageSize: 5}
	offset := pagination.PaginationOptions{PageSize: 2000, Strategy: pagination.StrategyOffset}

	for _, dates := range []bool{false, true} {
		for _, revert := range []bool{false, true} {
			name := fmt.Sprintf("dates=%v revert=%v", dates, revert)
			var dFrom, dTo time.Time
			if dates {
				dFrom, dTo = from, to
			}
			t.Run("measurements "+name, func(t *testing.T) {
				opt := func(p pagination.PaginationOptions) measurements.ListOptions {
					return measurements.ListOptions{Source: devID, Revert: revert, DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
				}
				got := measIDs(t, client.Measurements.ListAll(ctx, opt(keyset)))
				ref := measIDs(t, client.Measurements.ListAll(ctx, opt(offset)))
				require.Len(t, ref, n)
				require.Equal(t, ref, got)
			})
			t.Run("operations "+name, func(t *testing.T) {
				idOf := func(o jsonmodels.Operation) string { return o.ID() }
				opt := func(p pagination.PaginationOptions) operations.ListOptions {
					return operations.ListOptions{DeviceID: devID, Revert: revert, DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
				}
				got := collectIDs(t, client.Operations.ListAll(ctx, opt(keyset)), idOf)
				ref := collectIDs(t, client.Operations.ListAll(ctx, opt(offset)), idOf)
				require.Len(t, ref, n)
				require.Equal(t, ref, got)
			})
			t.Run("events "+name, func(t *testing.T) {
				idOf := func(e jsonmodels.Event) string { return e.ID() }
				opt := func(p pagination.PaginationOptions) events.ListOptions {
					return events.ListOptions{Source: devID, Revert: revert, DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
				}
				got := collectIDs(t, client.Events.ListAll(ctx, opt(keyset)), idOf)
				ref := collectIDs(t, client.Events.ListAll(ctx, opt(offset)), idOf)
				require.Len(t, ref, n)
				require.Equal(t, ref, got)
			})
		}
		t.Run(fmt.Sprintf("alarms dates=%v", dates), func(t *testing.T) {
			var dFrom, dTo time.Time
			if dates {
				dFrom, dTo = from, to
			}
			idOf := func(a jsonmodels.Alarm) string { return a.ID() }
			opt := func(p pagination.PaginationOptions) alarms.ListOptions {
				return alarms.ListOptions{Source: devID, DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
			}
			got := collectIDs(t, client.Alarms.ListAll(ctx, opt(keyset)), idOf)
			ref := collectIDs(t, client.Alarms.ListAll(ctx, opt(offset)), idOf)
			require.Len(t, ref, n)
			require.Equal(t, ref, got)
		})
	}
}
