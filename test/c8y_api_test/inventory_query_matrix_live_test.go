package api_test

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childdevices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Live matrix of D5 of the change followup-fixes: which GET
// /inventory/managedObjects filters does the platform apply when a query
// parameter ("q" or "query") is sent as well? Every parameter P is sent raw
// through client.Request together with each query parameter Q, and the test
// records which of the three test devices come back:
//
//	A  root device: type A, fragment A, name A
//	B  root device: type B, name B
//	C  child device of A: type C, name C
//	D  plain managed object (not a device), a child addition of A
//	E  plain managed object (not a device), a child asset of B
//
// All devices share a name prefix and every request restricts itself to it
// through the query, so the result contains only these devices. The outcome
// "ignored" means that P had no effect (A, B and C all come back).
//
// It needs a real tenant, so it runs in the test-live job only.
func TestLive_InventoryQueryMatrix(t *testing.T) {
	testcore.SkipOffline(t, "the platform behaviour of the inventory filters together with q needs a live tenant")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	suffix := testingutils.RandomString(12)
	prefix := "ci_qm_" + suffix
	typeA := "ci_qm_type_a_" + suffix
	fragmentA := "ci_qm_frag_" + suffix
	nameA := prefix + "_a"

	create := func(name, typ string, extra map[string]any) string {
		body := map[string]any{"name": name, "type": typ, "c8y_IsDevice": map[string]any{}}
		for k, v := range extra {
			body[k] = v
		}
		res := client.Devices.Create(ctx, managedobjects.CreateOptions{Body: body})
		require.NoError(t, res.Err)
		id := res.Data.ID()
		t.Cleanup(func() {
			client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
		})
		return id
	}
	idA := create(nameA, typeA, map[string]any{fragmentA: map[string]any{}})
	idB := create(prefix+"_b", "ci_qm_type_b_"+suffix, nil)
	childRes := client.Devices.ChildDevices.Create(ctx, idA, childdevices.CreateOptions{Body: map[string]any{
		"name": prefix + "_c", "type": "ci_qm_type_c_" + suffix, "c8y_IsDevice": map[string]any{},
	}})
	require.NoError(t, childRes.Err)
	idC := childRes.Data.ID()
	t.Cleanup(func() {
		client.ManagedObjects.Delete(ctx, idC, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
	})
	// D and E are not devices, so the base query (has(c8y_IsDevice)) never returns them
	addRes := client.ManagedObjects.ChildAdditions.Create(ctx, idA, childadditions.CreateOptions{Body: map[string]any{"name": prefix + "_d", "type": "ci_qm_type_d_" + suffix}})
	require.NoError(t, addRes.Err)
	idD := addRes.Data.ID()
	t.Cleanup(func() {
		client.ManagedObjects.Delete(ctx, idD, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
	})
	assetRes := client.ManagedObjects.ChildAssets.Create(ctx, idB, childassets.CreateOptions{Body: map[string]any{"name": prefix + "_e", "type": "ci_qm_type_e_" + suffix}})
	require.NoError(t, assetRes.Err)
	idE := assetRes.Data.ID()
	t.Cleanup(func() {
		client.ManagedObjects.Delete(ctx, idE, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
	})
	label := map[string]string{idA: "A", idB: "B", idC: "C", idD: "D", idE: "E"}

	// the table of the run, written to the GitHub step summary even when an assertion fails
	var rows []matrixRow
	var candidates []matrixRow
	t.Cleanup(func() { testcore.StepSummary(t, matrixSummary(rows, candidates)) })

	baseQuery := "$filter=(has(c8y_IsDevice) and name eq '" + prefix + "*')"
	// run sends GET /inventory/managedObjects with the parameters and returns
	// the labels of the test devices (sorted), or "ERR <status>"
	run := func(params url.Values) string {
		res := client.Request(ctx, api.RequestOptions{Method: "GET", Path: "/inventory/managedObjects", Query: params})
		if res.Err != nil {
			return "ERR " + res.Err.Error()
		}
		var got []string
		for _, mo := range res.Data.Get("managedObjects").Array() {
			if l, ok := label[mo.Get("id").String()]; ok {
				got = append(got, l)
			}
		}
		sort.Strings(got)
		return "{" + strings.Join(got, ",") + "}"
	}

	// the index is asynchronous: wait until the base query sees all three devices
	require.Eventually(t, func() bool {
		return run(url.Values{"q": {baseQuery}, "pageSize": {"100"}}) == "{A,B,C}"
	}, 60*time.Second, 2*time.Second, "the base query must find the three test devices")

	// the full-text index is asynchronous too: poll until text finds the device
	// without a query, so the text row of the matrix does not depend on timing
	require.Eventually(t, func() bool {
		items, err := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Text: nameA}).Collect()
		return err == nil && len(items) == 1 && items[0].ID() == idA
	}, 60*time.Second, 2*time.Second, "ManagedObjects.List with Text must find the device once indexed")

	// The outcome of every parameter is asserted for both q and query, so a
	// change of the platform fails the job. Ignored: the filter had no effect.
	const ignored = "{A,B,C}"
	owner := "ci_qm_nobody_" + suffix
	probes := []struct {
		name    string
		params  url.Values
		control string // expected without any query parameter
		want    string // expected with a query
		applied string // what the filter selects when the platform applies it
	}{
		{"type", url.Values{"type": {typeA}}, "{A}", ignored, "{A}"},
		{"fragmentType", url.Values{"fragmentType": {fragmentA}}, "{A}", ignored, "{A}"},
		{"text", url.Values{"text": {nameA}}, "", "{A}", "{A}"},
		{"owner", url.Values{"owner": {owner}}, "{}", ignored, "{}"},
		{"onlyRoots", url.Values{"onlyRoots": {"true"}}, "", "{A,B}", "{A,B}"},
		{"childDeviceId", url.Values{"childDeviceId": {idC}}, "{A}", ignored, "{A}"},
		{"childAdditionId", url.Values{"childAdditionId": {idD}}, "{A}", ignored, "{A}"},
		{"childAssetId", url.Values{"childAssetId": {idE}}, "{B}", ignored, "{B}"},
		{"ids", url.Values{"ids": {idA + "," + idB}}, "{A,B}", ignored, "{A,B}"},
	}
	// verdict of a probe: applied (the subset the filter selects), ignored (no effect) or other
	verdict := func(got, applied string) string {
		switch got {
		case ignored:
			return "ignored"
		case applied:
			return "applied"
		}
		return "other"
	}
	for _, p := range probes {
		row := matrixRow{param: p.name, control: "-", want: p.want}
		if p.control != "" {
			// the control request has no query: it shows that the probe selects
			// what it should, so "ignored" is not a probe that never matches. The
			// index is asynchronous, so poll before the result is judged.
			control := func() string {
				params := url.Values{"pageSize": {"2000"}}
				for k, v := range p.params {
					params[k] = v
				}
				return run(params)
			}
			var got string
			require.Eventually(t, func() bool { got = control(); return got == p.control }, 60*time.Second, 2*time.Second,
				"control request of %s: want %s, last %s", p.name, p.control, got)
			row.control = got
			t.Logf("MATRIX %-15s control (no query) -> %s", p.name, got)
		}
		for _, q := range []string{"q", "query"} {
			params := url.Values{q: {baseQuery}, "pageSize": {"100"}}
			for k, v := range p.params {
				params[k] = v
			}
			got := run(params)
			t.Logf("MATRIX %-15s with %-5s -> %s", p.name, q, got)
			cell := got + " (" + verdict(got, p.applied) + ")"
			if q == "q" {
				row.withQ = cell
			} else {
				row.withQuery = cell
			}
			assert.Equal(t, p.want, got, "%s with %s", p.name, q)
		}
		rows = append(rows, row)
	}

	// candidate folds of the child filters: the reference path as a query
	// condition. It would count if it returned the subset of the applied filter
	// with q and with query; it returns nothing, so the child filters are
	// rejected next to a query. If the platform starts to match, this fails and
	// the filter can be folded instead.
	for _, c := range []struct{ name, path, id, want string }{
		{"childAdditions", "childAdditions.references.managedObject.id", idD, "{A}"},
		{"childAssets", "childAssets.references.managedObject.id", idE, "{B}"},
		{"childDevices", "childDevices.references.managedObject.id", idC, "{A}"},
	} {
		const noMatch = "{}"
		row := matrixRow{param: c.name + " (candidate)", control: "-", want: c.want}
		for _, q := range []string{"q", "query"} {
			cond := "$filter=(" + baseQuery[len("$filter="):] + " and (" + c.path + " eq '" + c.id + "'))"
			got := run(url.Values{q: {cond}, "pageSize": {"100"}})
			t.Logf("MATRIX candidate %-15s with %-5s -> %s", c.name, q, got)
			cell := got
			if got == c.want {
				cell += " (matches)"
			}
			assert.Equal(t, noMatch, got, "candidate fold of %s with %s matches nothing (a match means the filter can be folded)", c.name, q)
			if q == "q" {
				row.withQ = cell
			} else {
				row.withQuery = cell
			}
		}
		candidates = append(candidates, row)
	}

	// the folded forms select what the ignored parameters do not: the same
	// conditions as query language, raw and through the SDK
	t.Run("folded", func(t *testing.T) {
		for _, q := range []string{"q", "query"} {
			assert.Equal(t, "{A}", run(url.Values{q: {"$filter=(" + baseQuery[len("$filter="):] + " and (type eq '" + typeA + "'))"}}), "type eq with %s", q)
			assert.Equal(t, "{A}", run(url.Values{q: {"$filter=(" + baseQuery[len("$filter="):] + " and has(" + fragmentA + "))"}}), "has() with %s", q)
			assert.Equal(t, "{}", run(url.Values{q: {"$filter=(" + baseQuery[len("$filter="):] + " and (owner eq 'ci_qm_nobody_" + suffix + "'))"}}), "owner eq with %s", q)
		}
		collect := func(opt managedobjects.ListOptions) string {
			opt.PageSize = 100
			items, err := client.ManagedObjects.List(ctx, opt).Collect()
			require.NoError(t, err)
			var got []string
			for _, it := range items {
				if l, ok := label[it.ID()]; ok {
					got = append(got, l)
				}
			}
			sort.Strings(got)
			return "{" + strings.Join(got, ",") + "}"
		}
		for name, base := range map[string]managedobjects.ListOptions{
			"Query":       {Query: baseQuery},
			"DeviceQuery": {DeviceQuery: baseQuery},
		} {
			withType := base
			withType.Type = typeA
			assert.Equal(t, "{A}", collect(withType), "ManagedObjects.List Type with %s", name)
			withFragment := base
			withFragment.FragmentType = fragmentA
			assert.Equal(t, "{A}", collect(withFragment), "ManagedObjects.List FragmentType with %s", name)
			withOwner := base
			withOwner.Owner = "ci_qm_nobody_" + suffix
			assert.Equal(t, "{}", collect(withOwner), "ManagedObjects.List Owner with %s", name)

			withIDs := base
			withIDs.IDs = []string{idA}
			res := client.ManagedObjects.List(ctx, withIDs)
			require.Error(t, res.Err, "IDs with %s", name)
			assert.Nil(t, res.Request, "no request is made")
			for field, set := range map[string]func(*managedobjects.ListOptions){
				"ChildDeviceID":   func(o *managedobjects.ListOptions) { o.ChildDeviceID = idC },
				"ChildAdditionID": func(o *managedobjects.ListOptions) { o.ChildAdditionID = idD },
				"ChildAssetID":    func(o *managedobjects.ListOptions) { o.ChildAssetID = idE },
			} {
				withChild := base
				set(&withChild)
				res := client.ManagedObjects.List(ctx, withChild)
				require.Error(t, res.Err, "%s with %s", field, name)
				assert.Contains(t, res.Err.Error(), field)
				assert.Nil(t, res.Request, "no request is made")
			}
		}
	})

	// text through the SDK: see what Devices.List does with Text and its q (the
	// full-text index has the device: it was polled before the matrix)
	var textGot []string
	require.Eventually(t, func() bool {
		items, err := client.Devices.List(ctx, devices.ListOptions{Text: nameA, Query: baseQuery, PaginationOptions: pagination.PaginationOptions{PageSize: 100}}).Collect()
		if err != nil {
			return false
		}
		textGot = textGot[:0]
		for _, it := range items {
			if l, ok := label[it.ID()]; ok {
				textGot = append(textGot, l)
			}
		}
		sort.Strings(textGot)
		return len(textGot) > 0
	}, 60*time.Second, 2*time.Second)
	t.Logf("MATRIX Devices.List{Text} (indexed) -> {%s}", strings.Join(textGot, ","))
	assert.Equal(t, []string{"A"}, textGot, "Devices.List applies Text together with its q")
}

// matrixRow is one line of the table that the matrix writes to the step summary.
type matrixRow struct {
	param     string
	control   string
	withQ     string
	withQuery string
	want      string
}

// matrixSummary renders the rows as markdown. It holds labels and parameter
// names only: no ids, names or tenant host, so nothing about the tenant reaches
// the public run page.
func matrixSummary(rows, candidates []matrixRow) string {
	var b strings.Builder
	b.WriteString("### Inventory query matrix\n\n")
	b.WriteString("Objects: A root device, B root device, C child device of A, D child addition of A, E child asset of B. The tenant host is not shown.\n\n")
	table := func(title string, rs []matrixRow) {
		b.WriteString("**" + title + "**\n\n")
		b.WriteString("| Parameter | Control (no query) | With `q` | With `query` | Expected with a query |\n|---|---|---|---|---|\n")
		for _, r := range rs {
			b.WriteString("| " + r.param + " | " + r.control + " | " + r.withQ + " | " + r.withQuery + " | " + r.want + " |\n")
		}
		b.WriteString("\n")
	}
	table("Filters sent next to a query", rows)
	table("Candidate query-language folds of the child filters", candidates)
	return b.String()
}
