package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childadditions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childassets"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects/childdevices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/realtime"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
)

// TEMPORARY probe of round 9 (do not merge). It records facts of the platform
// and fails only on setup errors, never on an observation.

var (
	probeMu   sync.Mutex
	probeRows []string
	probeDone int
)

func probeRow(t *testing.T, format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	t.Log(line)
	probeMu.Lock()
	probeRows = append(probeRows, line)
	probeMu.Unlock()
}

// probeRecorder is a slog handler which timestamps the realtime client's logs.
type probeRecorder struct {
	mu    sync.Mutex
	start time.Time
	lines []string
	// subRecv gets the time of every /meta/subscribe reply
	subRecv chan time.Time
}

func (h *probeRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (h *probeRecorder) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h *probeRecorder) WithGroup(string) slog.Handler            { return h }
func (h *probeRecorder) Handle(_ context.Context, r slog.Record) error {
	now := time.Now()
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		b.WriteString(fmt.Sprintf(" %s=%v", a.Key, a.Value))
		return true
	})
	text := b.String()
	if r.Message == "ws (recv)" && strings.Contains(text, "/meta/subscribe") {
		select {
		case h.subRecv <- now:
		default:
		}
	}
	if strings.Contains(text, "/meta/subscribe") || strings.Contains(r.Message, "ubscri") {
		h.mu.Lock()
		h.lines = append(h.lines, fmt.Sprintf("+%dms %s", now.Sub(h.start).Milliseconds(), text))
		h.mu.Unlock()
	}
	return nil
}

type probeOp struct {
	batch   string
	id      string
	started time.Time
	created time.Time
}

func probeCreateOps(t *testing.T, client *api.Client, deviceID, batch string, n int) []probeOp {
	ops := make([]probeOp, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ops[i].batch = batch
			ops[i].started = time.Now()
			res := client.Operations.Create(context.Background(), operations.CreateOptions{
				DeviceID:    deviceID,
				Description: fmt.Sprintf("probe %s %d", batch, i),
				Fragments:   []model.Fragment{model.Frag("probe_operation", map[string]any{"n": i})},
			})
			ops[i].created = time.Now()
			if res.Err != nil {
				t.Logf("create operation failed: %v", res.Err)
				return
			}
			ops[i].id = res.Data.ID()
		}(i)
	}
	wg.Wait()
	return ops
}

func TestLive_ProbeR9_RealtimeSubscribeTiming(t *testing.T) {
	testcore.SkipOffline(t, "needs the platform realtime API")
	t.Cleanup(func() { testcore.StepSummary(t, probeSummary()) })

	for _, mode := range []string{"raw", "stream"} {
		t.Run(mode, func(t *testing.T) {
			client := testcore.CreateTestClient(t)
			device := testcore.CreateDeviceAgent(t, client)
			devID := device.Data.ID()
			rec := &probeRecorder{subRecv: make(chan time.Time, 10)}
			rt := client.Realtime()
			rt.SetLogger(slog.New(rec))
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			require.NoError(t, rt.ConnectContext(ctx))
			pattern := "/operations/" + devID

			var mu sync.Mutex
			arrivals := map[string]time.Time{}
			record := func(id string) {
				mu.Lock()
				defer mu.Unlock()
				if _, ok := arrivals[id]; !ok {
					arrivals[id] = time.Now()
				}
			}
			var ackErr error
			var ackAt time.Time
			ackCh := make(chan struct{})
			var tRet, t0 time.Time
			rec.start = time.Now()

			switch mode {
			case "raw":
				out := make(chan *realtime.Message, 200)
				go func() {
					for m := range out {
						record(m.Payload.Data.Get("id").String())
					}
				}()
				t0 = time.Now()
				ack := rt.Subscribe(ctx, pattern, out)
				tRet = time.Now()
				go func() {
					ackErr = <-ack
					ackAt = time.Now()
					close(ackCh)
				}()
			case "stream":
				t0 = time.Now()
				res := client.Operations.SubscribeStream(ctx, devID, operations.SubscribeStreamOptions{})
				tRet = time.Now()
				require.NoError(t, res.Err)
				defer res.Data.Close()
				go func() {
					for item, err := range res.Data.Items() {
						if err != nil {
							return
						}
						record(item.Data.ID())
					}
				}()
				// the ack of the stream is not visible: the /meta/subscribe reply stands in for it
				go func() {
					select {
					case at := <-rec.subRecv:
						ackAt = at
					case <-ctx.Done():
					}
					close(ackCh)
				}()
			}

			// batch A: right after the call returned, no sleep
			var opsA, opsB []probeOp
			doneA := make(chan struct{})
			go func() { opsA = probeCreateOps(t, client, devID, "A", 10); close(doneA) }()
			<-ackCh
			// batch B: right after the subscribe ack
			opsB = probeCreateOps(t, client, devID, "B", 10)
			<-doneA

			count := func(ops []probeOp) (got int) {
				for _, o := range ops {
					mu.Lock()
					_, ok := arrivals[o.id]
					mu.Unlock()
					if ok && o.id != "" {
						got++
					}
				}
				return
			}
			deadline := time.Now().Add(15 * time.Second)
			for time.Now().Before(deadline) && (count(opsA) < 10 || count(opsB) < 10) {
				time.Sleep(200 * time.Millisecond)
			}
			rel := func(at time.Time) string { return fmt.Sprintf("%dms", at.Sub(t0).Milliseconds()) }
			minMax := func(ops []probeOp, f func(probeOp) time.Time) string {
				var lo, hi time.Time
				for _, o := range ops {
					v := f(o)
					if lo.IsZero() || v.Before(lo) {
						lo = v
					}
					if v.After(hi) {
						hi = v
					}
				}
				return rel(lo) + ".." + rel(hi)
			}
			beforeAck := func(ops []probeOp) (n int) {
				for _, o := range ops {
					if o.created.Before(ackAt) {
						n++
					}
				}
				return
			}
			probeRow(t, "[%s] SubscribeStream/Subscribe returned at %s after the call started; subscribe ack at %s (err=%v); ack-after-return %dms", mode, rel(tRet), rel(ackAt), ackErr, ackAt.Sub(tRet).Milliseconds())
			probeRow(t, "[%s] batch A (created right after return): %d/10 reached the stream in 15 s; create requests sent %s, replies %s; %d of the creates replied before the ack", mode, count(opsA), minMax(opsA, func(o probeOp) time.Time { return o.started }), minMax(opsA, func(o probeOp) time.Time { return o.created }), beforeAck(opsA))
			probeRow(t, "[%s] batch B (created right after the ack): %d/10 reached the stream in 15 s; create requests sent %s, replies %s", mode, count(opsB), minMax(opsB, func(o probeOp) time.Time { return o.started }), minMax(opsB, func(o probeOp) time.Time { return o.created }))
			rec.mu.Lock()
			for _, l := range rec.lines {
				t.Log("[" + mode + "] log " + l)
			}
			rec.mu.Unlock()
		})
	}
}

func TestLive_ProbeR9_CreateRacesSubscribe(t *testing.T) {
	testcore.SkipOffline(t, "needs the platform realtime API")
	t.Cleanup(func() { testcore.StepSummary(t, probeSummary()) })
	for _, lead := range []time.Duration{0, 100 * time.Millisecond} {
		client := testcore.CreateTestClient(t)
		device := testcore.CreateDeviceAgent(t, client)
		devID := device.Data.ID()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		require.NoError(t, client.Realtime().ConnectContext(ctx))
		var mu sync.Mutex
		got := map[string]bool{}
		out := make(chan *realtime.Message, 100)
		go func() {
			for m := range out {
				mu.Lock()
				got[m.Payload.Data.Get("id").String()] = true
				mu.Unlock()
			}
		}()
		// the creates start `lead` before the Subscribe call
		var ops []probeOp
		done := make(chan struct{})
		go func() { ops = probeCreateOps(t, client, devID, "C", 10); close(done) }()
		time.Sleep(lead)
		ack := client.Realtime().Subscribe(ctx, "/operations/"+devID, out)
		<-ack
		<-done
		time.Sleep(10 * time.Second)
		n := 0
		mu.Lock()
		for _, o := range ops {
			if got[o.id] {
				n++
			}
		}
		mu.Unlock()
		probeRow(t, "[race] 10 creates started %s before Subscribe: %d/10 reached the stream within 10 s of the ack", lead, n)
		cancel()
	}
}

func TestLive_ProbeR9_FailedSubscribe(t *testing.T) {
	testcore.SkipOffline(t, "needs the platform realtime API")
	t.Cleanup(func() { testcore.StepSummary(t, probeSummary()) })
	client := testcore.CreateTestClient(t)
	device := testcore.CreateDeviceAgent(t, client)
	rec := &probeRecorder{subRecv: make(chan time.Time, 10), start: time.Now()}
	rt := client.Realtime()
	rt.SetLogger(slog.New(rec))
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	require.NoError(t, rt.ConnectContext(ctx))

	patterns := []string{
		"/operations/" + device.Data.ID(),          // control: valid
		"/operations/999999999999",                 // an id which does not exist
		"/operations/not-an-id",                    // a bad id
		"/probe_nosuchchannel/" + device.Data.ID(), // an unknown channel
		"/notification/" + device.Data.ID(),        // a wrong channel name
	}
	for _, p := range patterns {
		for len(rec.subRecv) > 0 {
			<-rec.subRecv
		}
		out := make(chan *realtime.Message, 10)
		start := time.Now()
		ack := rt.Subscribe(ctx, p, out)
		var err error
		var ackIn time.Duration
		select {
		case err = <-ack:
			ackIn = time.Since(start)
		case <-time.After(30 * time.Second):
			err = fmt.Errorf("no ack in 30 s")
			ackIn = 30 * time.Second
		}
		var recvIn string
		select {
		case at := <-rec.subRecv:
			recvIn = fmt.Sprintf("%dms", at.Sub(start).Milliseconds())
		default:
			recvIn = "no /meta/subscribe reply seen"
		}
		probeRow(t, "[failed subscribe] %s: /meta/subscribe reply after %s; ack channel result err=%v after %dms", p, recvIn, err, ackIn.Milliseconds())
	}
	rec.mu.Lock()
	for _, l := range rec.lines {
		t.Log("[failed subscribe] log " + l)
	}
	rec.mu.Unlock()
}

func TestLive_ProbeR9_ByGroupID(t *testing.T) {
	testcore.SkipOffline(t, "needs the platform")
	t.Cleanup(func() { testcore.StepSummary(t, probeSummary()) })
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	prefix := "ci_r9g_" + testingutils.RandomString(10)

	del := func(id string) {
		t.Cleanup(func() {
			client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
		})
	}
	g := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": prefix + "_G", "type": "c8y_DeviceGroup", "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, g.Err)
	gID := g.Data.ID()
	del(gID)
	label := map[string]string{gID: "G"}

	sub := client.ManagedObjects.ChildAssets.Create(ctx, gID, childassets.CreateOptions{Body: map[string]any{"name": prefix + "_S", "type": "c8y_DeviceSubgroup", "c8y_IsDeviceGroup": map[string]any{}}})
	require.NoError(t, sub.Err)
	sID := sub.Data.ID()
	del(sID)
	label[sID] = "S"
	dev := func(parent, name string) string {
		r := client.ManagedObjects.ChildAssets.Create(ctx, parent, childassets.CreateOptions{Body: map[string]any{"name": prefix + "_" + name, "type": "ci_r9g_dev", "c8y_IsDevice": map[string]any{}}})
		require.NoError(t, r.Err)
		del(r.Data.ID())
		label[r.Data.ID()] = name
		return r.Data.ID()
	}
	d1 := dev(gID, "d1")
	d2 := dev(sID, "d2")
	addG := client.ManagedObjects.ChildAdditions.Create(ctx, gID, childadditions.CreateOptions{Body: map[string]any{"name": prefix + "_addG", "type": "ci_r9g_add"}})
	require.NoError(t, addG.Err)
	del(addG.Data.ID())
	label[addG.Data.ID()] = "addG"
	addS := client.ManagedObjects.ChildAdditions.Create(ctx, sID, childadditions.CreateOptions{Body: map[string]any{"name": prefix + "_addS", "type": "ci_r9g_add"}})
	require.NoError(t, addS.Err)
	del(addS.Data.ID())
	label[addS.Data.ID()] = "addS"
	cd := client.Devices.ChildDevices.Create(ctx, d1, childdevices.CreateOptions{Body: map[string]any{"name": prefix + "_cd", "type": "ci_r9g_dev", "c8y_IsDevice": map[string]any{}}})
	require.NoError(t, cd.Err)
	del(cd.Data.ID())
	label[cd.Data.ID()] = "cd(child device of d1)"
	_ = d2

	names := func(ids []string) string {
		sort.Strings(ids)
		return "{" + strings.Join(ids, ",") + "}"
	}
	probeRow(t, "[bygroupid] tree: G has subgroup S (child asset), device d1 (child asset), addition addG; S has device d2 (child asset) and addition addS; d1 has child device cd")

	run := func(name string, params map[string][]string) {
		var got []string
		var status string
		// poll up to 30 s for a non-empty answer, then record whatever came back
		for end := time.Now().Add(30 * time.Second); ; {
			res := client.Request(ctx, api.RequestOptions{Method: "GET", Path: "/inventory/managedObjects", Query: params})
			got = got[:0]
			status = "ok"
			if res.Err != nil {
				status = "ERR " + res.Err.Error()
			} else {
				for _, mo := range res.Data.Get("managedObjects").Array() {
					if l, ok := label[mo.Get("id").String()]; ok {
						got = append(got, l)
					} else {
						got = append(got, "other("+mo.Get("name").String()+")")
					}
				}
			}
			if len(got) > 0 || time.Now().After(end) {
				break
			}
			time.Sleep(3 * time.Second)
		}
		probeRow(t, "[bygroupid] %s -> %s (%s)", name, names(got), status)
	}
	run("query=bygroupid(G)", map[string][]string{"query": {"bygroupid(" + gID + ")"}, "pageSize": {"100"}})
	time.Sleep(10 * time.Second)
	run("query=bygroupid(G) (10 s later)", map[string][]string{"query": {"bygroupid(" + gID + ")"}, "pageSize": {"100"}})
	run("q=$filter=bygroupid(G)", map[string][]string{"q": {"$filter=bygroupid(" + gID + ")"}, "pageSize": {"100"}})
	run("query=$filter=bygroupid(G) and has(c8y_IsDevice)", map[string][]string{"query": {"$filter=bygroupid(" + gID + ") and has(c8y_IsDevice)"}, "pageSize": {"100"}})
	run("query=bygroupid(S)", map[string][]string{"query": {"bygroupid(" + sID + ")"}, "pageSize": {"100"}})
	run("query=bygroupid(d1)", map[string][]string{"query": {"bygroupid(" + d1 + ")"}, "pageSize": {"100"}})

	sdkRun := func(name string, opt managedobjects.ListOptions) {
		var out []string
		var err error
		for end := time.Now().Add(30 * time.Second); ; {
			out = nil
			items, e := client.ManagedObjects.ListAll(ctx, opt).Collect()
			err = e
			for _, mo := range items {
				if l, ok := label[mo.ID()]; ok {
					out = append(out, l)
				} else {
					out = append(out, "other("+mo.Name()+")")
				}
			}
			if len(out) > 0 || time.Now().After(end) {
				break
			}
			time.Sleep(3 * time.Second)
		}
		probeRow(t, "[bygroupid] SDK %s -> %s err=%v", name, names(out), err)
	}
	sdkRun("Query=bygroupid(G)", managedobjects.ListOptions{Query: "bygroupid(" + gID + ")"})
	sdkRun("Query=$filter=bygroupid(G)", managedobjects.ListOptions{Query: "$filter=bygroupid(" + gID + ")"})
	sdkRun("DeviceQuery=bygroupid(G)", managedobjects.ListOptions{DeviceQuery: "bygroupid(" + gID + ")"})
	sdkRun("DeviceQuery=$filter=bygroupid(G)", managedobjects.ListOptions{DeviceQuery: "$filter=bygroupid(" + gID + ")"})
	sdkRun("Query=bygroupid(S)", managedobjects.ListOptions{Query: "bygroupid(" + sID + ")"})
	sdkRun("Query=bygroupid(d1)", managedobjects.ListOptions{Query: "bygroupid(" + d1 + ")"})
	sdkRun("Query=$filter=bygroupid(G) and has(c8y_IsDevice)", managedobjects.ListOptions{Query: "$filter=bygroupid(" + gID + ") and has(c8y_IsDevice)"})
	sdkRun("Query=bygroupid(G) and has(c8y_IsDevice)", managedobjects.ListOptions{Query: "bygroupid(" + gID + ") and has(c8y_IsDevice)"})

	// the SDK recipe of the childassets doc
	items, err := client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: "bygroupid(" + gID + ")"}).Collect()
	var sdk []string
	for _, mo := range items {
		if l, ok := label[mo.ID()]; ok {
			sdk = append(sdk, l)
		}
	}
	probeRow(t, "[bygroupid] SDK recipe ManagedObjects.ListAll(Query: bygroupid(G)) -> %s err=%v", names(sdk), err)

	// the reference lists
	refs := func(name string, ids []string, err error) {
		probeRow(t, "[bygroupid] %s -> %s err=%v", name, names(ids), err)
	}
	var ids []string
	cas, err := client.ManagedObjects.ChildAssets.List(ctx, gID, childassets.ListOptions{}).Collect()
	for _, c := range cas {
		ids = append(ids, label[c.ID()])
	}
	refs("ChildAssets.List(G)", ids, err)
	ids = nil
	cds, err := client.ManagedObjects.ChildAdditions.List(ctx, gID, childadditions.ListOptions{}).Collect()
	for _, c := range cds {
		ids = append(ids, label[c.ID()])
	}
	refs("ChildAdditions.List(G)", ids, err)
}

func TestLive_ProbeR9_NameAmbiguity(t *testing.T) {
	testcore.SkipOffline(t, "needs the platform")
	t.Cleanup(func() { testcore.StepSummary(t, probeSummary()) })
	client := testcore.CreateTestClient(t)
	ctx := context.Background()
	name := "ci_r9n_" + testingutils.RandomString(12)
	label := map[string]string{}
	var created []string
	for i := 1; i <= 2; i++ {
		res := client.Devices.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": name, "type": "ci_r9n"}})
		require.NoError(t, res.Err)
		id := res.Data.ID()
		t.Cleanup(func() {
			client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{Cascade: true}).IgnoreNotFound()
		})
		label[id] = fmt.Sprintf("dev%d(id %s)", i, id)
		created = append(created, id)
		time.Sleep(1500 * time.Millisecond)
	}
	probeRow(t, "[name] created in this order: %s, %s", label[created[0]], label[created[1]])

	// wait until both are indexed
	require.Eventually(t, func() bool {
		items, err := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: "$filter=name eq '" + name + "'"}).Collect()
		return err == nil && len(items) == 2
	}, 60*time.Second, 2*time.Second, "both devices are found by a name query")

	for i := 0; i < 3; i++ {
		id, err := client.ManagedObjects.ResolveID(ctx, "name:"+name, nil)
		probeRow(t, "[name] ManagedObjects.ResolveID(name:...) call %d -> %s err=%v", i+1, label[id], err)
	}
	dg := client.Devices.Get(ctx, "name:"+name, managedobjects.GetOptions{})
	if dg.Err != nil {
		probeRow(t, "[name] Devices.Get(name:...) err=%v", dg.Err)
	} else {
		probeRow(t, "[name] Devices.Get(name:...) -> %s", label[dg.Data.ID()])
	}
	for _, q := range []string{"$filter=name eq '" + name + "'", "$filter=name eq '" + name + "' $orderby=creationTime asc", "$filter=name eq '" + name + "' $orderby=creationTime desc", "$filter=name eq '" + name + "' $orderby=name"} {
		items, err := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: q}).Collect()
		var order []string
		for _, mo := range items {
			order = append(order, label[mo.ID()])
		}
		probeRow(t, "[name] query %q -> %s (in the order returned) err=%v", q, strings.Join(order, " then "), err)
	}
	items, err := client.ManagedObjects.List(ctx, managedobjects.ListOptions{Query: "name eq '" + name + "'"}).Collect()
	var order []string
	for _, mo := range items {
		order = append(order, label[mo.ID()])
	}
	probeRow(t, "[name] query \"name eq '...'\" (no $filter) -> %s err=%v", strings.Join(order, " then "), err)
	raw, _ := json.Marshal(order)
	_ = raw
}

func probeSummary() string {
	probeMu.Lock()
	defer probeMu.Unlock()
	var b strings.Builder
	b.WriteString("### Round 9 probe\n\n| Observation |\n|---|\n")
	for _, r := range probeRows[probeDone:] {
		b.WriteString("| " + strings.ReplaceAll(r, "|", "\\|") + " |\n")
	}
	b.WriteString("\n")
	probeDone = len(probeRows)
	return b.String()
}
