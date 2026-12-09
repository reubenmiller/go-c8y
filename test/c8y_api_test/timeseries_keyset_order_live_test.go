package api_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
)

// Probe of the order of the time keyset pagination: which order does the
// platform return for revert=false and revert=true on measurements, operations,
// events and alarms, and do the offset and the keyset strategies of ListAll
// return the same items? It only logs; it fails on setup errors only.
func TestLive_TimeseriesKeysetOrder(t *testing.T) {
	testcore.SkipOffline(t, "the order of the platform needs a live tenant")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	dev := testcore.CreateDeviceAgent(t, client)
	id := dev.Data.ID()

	base := time.Now().UTC().Truncate(time.Second).Add(-2 * time.Hour)
	from := base.Add(-time.Hour)
	to := time.Now().UTC().Add(time.Hour)

	for i := 0; i < 23; i++ {
		r := client.Measurements.Create(ctx, measurements.CreateOptions{
			Source: id, Type: "ci_ks_m", Time: base.Add(time.Duration(i) * time.Minute),
			Fragments: []model.Fragment{model.Frag("ci_ks_v", map[string]any{"v": map[string]any{"value": i, "unit": "u"}})},
		})
		require.NoError(t, r.Err)
	}
	for i := 0; i < 12; i++ {
		r := client.Operations.Create(ctx, operations.CreateOptions{
			DeviceID: id, Description: fmt.Sprintf("ci_ks_op_%02d", i),
			Fragments: []model.Fragment{model.Frag("ci_ks_op", map[string]any{})},
		})
		require.NoError(t, r.Err)
		time.Sleep(50 * time.Millisecond)
	}
	for i := 0; i < 12; i++ {
		r := client.Events.Create(ctx, events.CreateOptions{
			Source: id, Type: "ci_ks_e", Text: fmt.Sprintf("e%02d", i), Time: base.Add(time.Duration(i) * time.Minute),
		})
		require.NoError(t, r.Err)
		r2 := client.Alarms.Create(ctx, alarms.CreateOptions{
			Source: id, Type: fmt.Sprintf("ci_ks_a_%02d", i), Text: fmt.Sprintf("a%02d", i),
			Severity: types.AlarmSeverityMinor, Status: types.AlarmStatusActive, Time: base.Add(time.Duration(i) * time.Minute),
		})
		require.NoError(t, r2.Err)
	}

	var summary strings.Builder
	summary.WriteString("### Keyset order probe (page size 5)\n\n")
	summary.WriteString("| Entity | Revert | first raw page (platform order) | offset total/distinct/dups | keyset total/distinct/dups | same set | same sequence |\n")
	summary.WriteString("|---|---|---|---|---|---|---|\n")
	t.Cleanup(func() { testcore.StepSummary(t, summary.String()+"\n") })

	type entry struct{ id, ts string }
	counts := func(es []entry) string {
		seen := map[string]bool{}
		for _, e := range es {
			seen[e.id] = true
		}
		return fmt.Sprintf("%d/%d/%d", len(es), len(seen), len(es)-len(seen))
	}
	sameSet := func(a, b []entry) bool {
		m := map[string]bool{}
		for _, e := range a {
			m[e.id] = true
		}
		n := map[string]bool{}
		for _, e := range b {
			n[e.id] = true
			if !m[e.id] {
				return false
			}
		}
		return len(m) == len(n)
	}
	sameSeq := func(a, b []entry) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].id != b[i].id {
				return false
			}
		}
		return true
	}
	// direction of the first raw page by its timestamps (RFC3339 strings of one tenant sort as time)
	direction := func(es []entry) string {
		if len(es) < 2 {
			return "?"
		}
		if es[0].ts > es[len(es)-1].ts {
			return "newest first"
		}
		if es[0].ts < es[len(es)-1].ts {
			return "oldest first"
		}
		return "equal"
	}
	short := func(es []entry) string {
		var parts []string
		for _, e := range es {
			ts := e.ts
			if len(ts) > 19 {
				ts = ts[11:19] + ts[19:len(ts)-1]
			}
			parts = append(parts, ts)
		}
		return strings.Join(parts, " ")
	}

	// run records one entity: raw returns the first raw page, walk lists all with the strategy (nil = not available)
	run := func(name string, want int, raw func(revert bool) ([]entry, error), walk func(revert bool, s pagination.StrategyKind) ([]entry, error)) {
		// the index is asynchronous: wait until the offset walk sees every item
		require.Eventually(t, func() bool {
			got, err := walk(false, pagination.StrategyOffset)
			return err == nil && len(got) >= want
		}, 90*time.Second, 3*time.Second, name+" must be listed")
		for _, revert := range []bool{false, true} {
			first, err := raw(revert)
			if err != nil {
				t.Logf("%s revert=%v raw page error: %v", name, revert, err)
				continue
			}
			row := fmt.Sprintf("| %s | %v | %s: %s |", name, revert, direction(first), short(first))
			var off, key []entry
			var offErr, keyErr error
			if walk != nil && !(name == "alarms" && revert) {
				off, offErr = walk(revert, pagination.StrategyOffset)
				key, keyErr = walk(revert, pagination.StrategyTimeKeyset)
			}
			if walk == nil || (name == "alarms" && revert) {
				row += " n/a (no revert option) | n/a | n/a | n/a |"
			} else {
				row += fmt.Sprintf(" %s (err %v) | %s (err %v) | %v | %v |", counts(off), offErr, counts(key), keyErr, sameSet(off, key), sameSeq(off, key))
			}
			t.Log(row)
			summary.WriteString(row + "\n")
		}
	}
	list := func(path string, revert bool, extra url.Values) ([]entry, error) {
		q := url.Values{"pageSize": {"5"}, "dateFrom": {from.Format(time.RFC3339)}, "dateTo": {to.Format(time.RFC3339)}, "revert": {fmt.Sprint(revert)}}
		for k, v := range extra {
			q[k] = v
		}
		res := client.Request(ctx, api.RequestOptions{Method: "GET", Path: path, Query: q})
		if res.Err != nil {
			return nil, res.Err
		}
		var out []entry
		for _, it := range res.Data.Get(map[string]string{"/measurement/measurements": "measurements", "/alarm/alarms": "alarms", "/event/events": "events", "/devicecontrol/operations": "operations"}[path]).Array() {
			ts := it.Get("time").String()
			if ts == "" {
				ts = it.Get("creationTime").String()
			}
			out = append(out, entry{it.Get("id").String(), ts})
		}
		return out, nil
	}
	pg := func(s pagination.StrategyKind) pagination.PaginationOptions {
		return pagination.PaginationOptions{PageSize: 5, Strategy: s}
	}

	run("measurements", 23,
		func(r bool) ([]entry, error) { return list("/measurement/measurements", r, url.Values{"source": {id}}) },
		func(r bool, s pagination.StrategyKind) ([]entry, error) {
			items, err := client.Measurements.ListAll(ctx, measurements.ListOptions{Source: id, DateFrom: from, DateTo: to, Revert: r, PaginationOptions: pg(s)}).Collect()
			var out []entry
			for _, m := range items {
				out = append(out, entry{m.Get("id").String(), m.Get("time").String()})
			}
			return out, err
		})
	run("operations", 12,
		func(r bool) ([]entry, error) {
			return list("/devicecontrol/operations", r, url.Values{"deviceId": {id}})
		},
		func(r bool, s pagination.StrategyKind) ([]entry, error) {
			items, err := client.Operations.ListAll(ctx, operations.ListOptions{DeviceID: id, DateFrom: from, DateTo: to, Revert: r, PaginationOptions: pg(s)}).Collect()
			var out []entry
			for _, m := range items {
				out = append(out, entry{m.Get("id").String(), m.Get("creationTime").String()})
			}
			return out, err
		})
	run("events", 12,
		func(r bool) ([]entry, error) { return list("/event/events", r, url.Values{"source": {id}}) },
		func(r bool, s pagination.StrategyKind) ([]entry, error) {
			items, err := client.Events.ListAll(ctx, events.ListOptions{Source: id, DateFrom: from, DateTo: to, Revert: r, PaginationOptions: pg(s)}).Collect()
			var out []entry
			for _, m := range items {
				out = append(out, entry{m.Get("id").String(), m.Get("time").String()})
			}
			return out, err
		})
	run("alarms", 12,
		func(r bool) ([]entry, error) { return list("/alarm/alarms", r, url.Values{"source": {id}}) },
		func(r bool, s pagination.StrategyKind) ([]entry, error) {
			items, err := client.Alarms.ListAll(ctx, alarms.ListOptions{Source: id, DateFrom: from, DateTo: to, PaginationOptions: pg(s)}).Collect()
			var out []entry
			for _, m := range items {
				out = append(out, entry{m.Get("id").String(), m.Get("time").String()})
			}
			return out, err
		})
}
