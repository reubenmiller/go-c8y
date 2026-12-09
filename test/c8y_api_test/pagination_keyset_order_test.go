package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/fakeserver"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
)

// seedOperations inserts one operation per timestamp (the fake orders
// operations by creationTime) and returns the ids in insertion order.
func seedOperations(t *testing.T, srv *fakeserver.FakeServer, times []time.Time) []string {
	t.Helper()
	out := make([]string, 0, len(times))
	for i, tm := range times {
		id := strconv.Itoa(700000 + i)
		b, err := json.Marshal(map[string]any{
			"id":           id,
			"self":         srv.URL() + "/devicecontrol/operations/" + id,
			"deviceId":     "ko_dev",
			"status":       "PENDING",
			"creationTime": tm.UTC().Format(time.RFC3339Nano),
		})
		require.NoError(t, err)
		srv.Operations.CreateWithID(id, b)
		out = append(out, id)
	}
	return out
}

// orderIDs returns the ids oldest first (as seeded) or newest first.
func orderIDs(oldestFirst []string, ascending bool) []string {
	out := append([]string(nil), oldestFirst...)
	if !ascending {
		slices.Reverse(out)
	}
	return out
}

// TestTimeKeyset_OrderPerEntity checks D1 of paging-and-composite-correctness:
// for each entity, each Revert value, with and without dates, the keyset walk
// at page size 5 yields every id once, in the same order as the offset walk,
// and in the order of the platform. The platform honors revert only for a range
// query (dateFrom or dateTo set). In a range query, measurements and operations
// are oldest first with revert=false and events newest first; without a range
// the default order applies (measurements and events newest first, operations
// oldest first) and revert has no effect. Alarms are always newest first.
func TestTimeKeyset_OrderPerEntity(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	ctx := context.Background()
	base := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	measTimes := timesDistinct(base, 23)
	opTimes := timesDistinct(base, 12)
	measWant := seedMeasurements(t, srv, "ko_meas", measTimes)
	opWant := seedOperations(t, srv, opTimes)
	evWant := seedEvents(t, srv, "ko_ev", measTimes)
	alWant := seedAlarms(t, srv, "ko_al", measTimes)

	keyset := pagination.PaginationOptions{PageSize: 5}
	offset := pagination.PaginationOptions{PageSize: 2000, Strategy: pagination.StrategyOffset}
	from, to := base.Add(-time.Hour), base.Add(time.Hour)

	for _, dates := range []bool{false, true} {
		var dFrom, dTo time.Time
		if dates {
			dFrom, dTo = from, to
		}
		for _, revert := range []bool{false, true} {
			name := fmt.Sprintf("dates=%v revert=%v", dates, revert)
			t.Run("measurements "+name, func(t *testing.T) {
				opt := func(p pagination.PaginationOptions) measurements.ListOptions {
					return measurements.ListOptions{Source: "ko_meas", Revert: revert, DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
				}
				got := measIDs(t, client.Measurements.ListAll(ctx, opt(keyset)))
				ref := measIDs(t, client.Measurements.ListAll(ctx, opt(offset)))
				require.NoError(t, checkComplete(got, measWant))
				require.Len(t, got, 23)
				require.Equal(t, ref, got)
				require.Equal(t, orderIDs(measWant, dates && !revert), got)
			})
			t.Run("operations "+name, func(t *testing.T) {
				idOf := func(o jsonmodels.Operation) string { return o.ID() }
				opt := func(p pagination.PaginationOptions) operations.ListOptions {
					return operations.ListOptions{Revert: revert, DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
				}
				got := collectIDs(t, client.Operations.ListAll(ctx, opt(keyset)), idOf)
				ref := collectIDs(t, client.Operations.ListAll(ctx, opt(offset)), idOf)
				require.NoError(t, checkComplete(got, opWant))
				require.Len(t, got, 12)
				require.Equal(t, ref, got)
				require.Equal(t, orderIDs(opWant, !(dates && revert)), got)
			})
			t.Run("events "+name, func(t *testing.T) {
				idOf := func(e jsonmodels.Event) string { return e.ID() }
				opt := func(p pagination.PaginationOptions) events.ListOptions {
					return events.ListOptions{Source: "ko_ev", Revert: revert, DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
				}
				got := collectIDs(t, client.Events.ListAll(ctx, opt(keyset)), idOf)
				ref := collectIDs(t, client.Events.ListAll(ctx, opt(offset)), idOf)
				require.NoError(t, checkComplete(got, evWant))
				require.Len(t, got, 23)
				require.Equal(t, ref, got)
				require.Equal(t, orderIDs(evWant, dates && revert), got)
			})
		}
		t.Run(fmt.Sprintf("alarms dates=%v", dates), func(t *testing.T) {
			idOf := func(a jsonmodels.Alarm) string { return a.ID() }
			opt := func(p pagination.PaginationOptions) alarms.ListOptions {
				return alarms.ListOptions{Source: "ko_al", DateFrom: dFrom, DateTo: dTo, PaginationOptions: p}
			}
			got := collectIDs(t, client.Alarms.ListAll(ctx, opt(keyset)), idOf)
			ref := collectIDs(t, client.Alarms.ListAll(ctx, opt(offset)), idOf)
			require.NoError(t, checkComplete(got, alWant))
			require.Len(t, got, 23)
			require.Equal(t, ref, got)
			require.Equal(t, orderIDs(alWant, false), got)
		})
	}
}

// TestTimeKeyset_FirstRequestUnchanged: the first request of a walk sends the
// caller's revert value and no date bounds. The next pages carry a date bound,
// so the platform honors revert there; they send the value that keeps the
// order of the first page (without a range, measurements come newest first).
func TestTimeKeyset_FirstRequestUnchanged(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	seedMeasurements(t, srv, "ko_first", timesDistinct(time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC), 7))

	for _, revert := range []bool{false, true} {
		srv.ResetRequests()
		_ = measIDs(t, client.Measurements.ListAll(context.Background(), measurements.ListOptions{
			Source: "ko_first", Revert: revert, PaginationOptions: pagination.PaginationOptions{PageSize: 3},
		}))
		var queries []url.Values
		for _, r := range srv.Requests() {
			if r.Method == "GET" && r.Path == "/measurement/measurements" {
				q, _ := url.ParseQuery(r.RawQuery)
				queries = append(queries, q)
			}
		}
		require.GreaterOrEqual(t, len(queries), 2)
		first, second := queries[0], queries[1]
		require.Equal(t, strconv.FormatBool(revert), first.Get("revert"))
		require.Empty(t, first.Get("dateFrom"))
		require.Empty(t, first.Get("dateTo"))
		require.NotEmpty(t, second.Get("dateTo"), "newest first: the cursor is dateTo")
		require.Equal(t, "true", second.Get("revert"), "a range query is newest first with revert=true")
	}
}
