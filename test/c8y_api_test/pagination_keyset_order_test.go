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
// for each entity and each Revert value, the keyset walk at page size 5 yields
// every id once, in the same order as the offset walk, and in the order of the
// server (measurements and operations: revert=false is oldest first; events:
// revert=false is newest first; alarms: always newest first).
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

	for _, revert := range []bool{false, true} {
		t.Run(fmt.Sprintf("measurements revert=%v", revert), func(t *testing.T) {
			got := measIDs(t, client.Measurements.ListAll(ctx, measurements.ListOptions{Source: "ko_meas", Revert: revert, PaginationOptions: keyset}))
			ref := measIDs(t, client.Measurements.ListAll(ctx, measurements.ListOptions{Source: "ko_meas", Revert: revert, PaginationOptions: offset}))
			require.NoError(t, checkComplete(got, measWant))
			require.Len(t, got, 23)
			require.Equal(t, ref, got)
			require.Equal(t, orderIDs(measWant, !revert), got)
		})
		t.Run(fmt.Sprintf("operations revert=%v", revert), func(t *testing.T) {
			idOf := func(o jsonmodels.Operation) string { return o.ID() }
			got := collectIDs(t, client.Operations.ListAll(ctx, operations.ListOptions{Revert: revert, PaginationOptions: keyset}), idOf)
			ref := collectIDs(t, client.Operations.ListAll(ctx, operations.ListOptions{Revert: revert, PaginationOptions: offset}), idOf)
			require.NoError(t, checkComplete(got, opWant))
			require.Len(t, got, 12)
			require.Equal(t, ref, got)
			require.Equal(t, orderIDs(opWant, !revert), got)
		})
		t.Run(fmt.Sprintf("events revert=%v", revert), func(t *testing.T) {
			idOf := func(e jsonmodels.Event) string { return e.ID() }
			got := collectIDs(t, client.Events.ListAll(ctx, events.ListOptions{Source: "ko_ev", Revert: revert, PaginationOptions: keyset}), idOf)
			ref := collectIDs(t, client.Events.ListAll(ctx, events.ListOptions{Source: "ko_ev", Revert: revert, PaginationOptions: offset}), idOf)
			require.NoError(t, checkComplete(got, evWant))
			require.Len(t, got, 23)
			require.Equal(t, ref, got)
			require.Equal(t, orderIDs(evWant, revert), got)
		})
	}
	t.Run("alarms", func(t *testing.T) {
		idOf := func(a jsonmodels.Alarm) string { return a.ID() }
		got := collectIDs(t, client.Alarms.ListAll(ctx, alarms.ListOptions{Source: "ko_al", PaginationOptions: keyset}), idOf)
		ref := collectIDs(t, client.Alarms.ListAll(ctx, alarms.ListOptions{Source: "ko_al", PaginationOptions: offset}), idOf)
		require.NoError(t, checkComplete(got, alWant))
		require.Len(t, got, 23)
		require.Equal(t, ref, got)
		require.Equal(t, orderIDs(alWant, false), got)
	})
}

// TestTimeKeyset_FirstRequestUnchanged: the first request of a walk sends the
// caller's revert value and no date bounds, as before the order fix.
func TestTimeKeyset_FirstRequestUnchanged(t *testing.T) {
	client, srv := testcore.CreateTestClientWithFakeServer(t)
	requireOffline(t, srv)
	seedMeasurements(t, srv, "ko_first", timesDistinct(time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC), 7))

	for _, revert := range []bool{false, true} {
		srv.ResetRequests()
		_ = measIDs(t, client.Measurements.ListAll(context.Background(), measurements.ListOptions{
			Source: "ko_first", Revert: revert, PaginationOptions: pagination.PaginationOptions{PageSize: 3},
		}))
		var first url.Values
		for _, r := range srv.Requests() {
			if r.Method == "GET" && r.Path == "/measurement/measurements" {
				first, _ = url.ParseQuery(r.RawQuery)
				break
			}
		}
		require.NotNil(t, first)
		require.Equal(t, strconv.FormatBool(revert), first.Get("revert"))
		require.Empty(t, first.Get("dateFrom"))
		require.Empty(t, first.Get("dateTo"))
	}
}
