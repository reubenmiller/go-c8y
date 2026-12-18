package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Live probe of round 11 (do not merge): how does the platform store firmware
// versions, firmware patches and software versions, and which of them do the
// SDK lookups return? The test fails on setup errors only. Every observation
// goes to the step summary.
//
// Tree: firmware F with versions V1 (1.0.0, with a binary), V2 (2.0.0) and a
// patch P1 (1.0.1, depends on 1.0.0, with a binary); software S with versions
// SV1 (1.0.0, with a binary), SV2 (2.0.0) and a raw "software patch" SP1
// (1.0.1, c8y_Patch fragment, if the platform accepts it).
func TestLive_RepositoryPatchProbe(t *testing.T) {
	testcore.SkipOffline(t, "the platform storage of firmware versions and patches needs a live tenant")
	client := testcore.CreateTestClient(t)
	ctx := context.Background()

	suffix := testingutils.RandomString(10)
	prefix := "ci_r11_" + suffix
	labels := map[string]string{}
	var sections []string
	section := func(title string, lines ...string) {
		sections = append(sections, "### "+title+"\n\n"+strings.Join(lines, "\n")+"\n")
	}
	t.Cleanup(func() {
		testcore.StepSummary(t, "## Round 11 repository probe\n\nprefix `"+prefix+"`\n\n"+strings.Join(sections, "\n"))
	})

	var query func(q string) string
	// cleanup check: registered before the deletes, so it runs after them
	t.Cleanup(func() {
		if query == nil {
			return
		}
		time.Sleep(5 * time.Second)
		left := query("$filter=(name eq '" + prefix + "*')")
		section("Left over after cleanup", "objects named `"+prefix+"*`: `"+left+"`")
	})

	// the binaries are not children of the versions: record the ones the delete of the items leaves and remove them
	t.Cleanup(func() {
		if query == nil {
			return
		}
		time.Sleep(3 * time.Second)
		res := client.Request(ctx, api.RequestOptions{Method: "GET", Path: "/inventory/managedObjects", Query: url.Values{"query": {"$filter=(name eq 'ci_r11_*')"}, "pageSize": {"100"}}})
		var rows []string
		for _, mo := range res.Data.Get("managedObjects").Array() {
			rows = append(rows, "- type `"+mo.Get("type").String()+"`, keys "+fmt.Sprint(objectKeys(mo.Map())))
			client.Binaries.Delete(ctx, mo.Get("id").String(), binaries.DeleteOptions{}).IgnoreNotFound()
		}
		if len(rows) == 0 {
			rows = []string{"- none"}
		}
		section("Objects named `"+prefix+"*` left after the delete of the firmware and the software (removed by the probe)", rows...)
	})

	hostRe := regexp.MustCompile(`https?://[^/"\s]+`)
	// redact removes self links and host names, keeps everything else
	var redact func(v any) any
	redact = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := map[string]any{}
			for k, val := range x {
				if k == "self" || k == "owner" || k == "lastUpdated" || k == "creationTime" {
					continue
				}
				out[k] = redact(val)
			}
			return out
		case []any:
			for i := range x {
				x[i] = redact(x[i])
			}
			return x
		case string:
			return hostRe.ReplaceAllString(x, "<host>")
		}
		return v
	}
	label := func(id string) string {
		if l, ok := labels[id]; ok {
			return l
		}
		return "?" + id
	}
	labelList := func(ids []string) string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			out = append(out, label(id))
		}
		sort.Strings(out)
		return "{" + strings.Join(out, ",") + "}"
	}

	tmp := testingutils.CreateTempFile(t, "r11 probe binary")
	file := func(name string) core.UploadFileOptions {
		return core.UploadFileOptions{Name: prefix + "_" + name, ContentType: "application/octet-stream", FilePath: tmp}
	}
	deleteLater := func(id string) {
		t.Cleanup(func() {
			client.ManagedObjects.Delete(ctx, id, managedobjects.DeleteOptions{ForceCascade: new(true)}).IgnoreNotFound()
		})
	}

	// firmware tree
	fw := client.Repository.Firmware.Items.Create(ctx, firmwareitems.CreateOptions{Name: prefix + "_fw", Description: "round 11 probe"})
	require.NoError(t, fw.Err)
	fwID := fw.Data.ID()
	deleteLater(fwID)
	labels[fwID] = "F"
	v1 := client.Repository.Firmware.Versions.Create(ctx, fwID, firmwareversions.CreateOptions{Version: "1.0.0", File: file("fw1.bin")})
	require.NoError(t, v1.Err)
	labels[v1.Data.ID()] = "V1"
	v2 := client.Repository.Firmware.Versions.Create(ctx, fwID, firmwareversions.CreateOptions{Version: "2.0.0", URL: "https://example.invalid/fw2.bin"})
	require.NoError(t, v2.Err)
	labels[v2.Data.ID()] = "V2"
	p1 := client.Repository.Firmware.Patches.Create(ctx, fwID, firmwarepatches.CreateOptions{Version: "1.0.1", DependencyVersion: "1.0.0", File: file("fwpatch.bin")})
	require.NoError(t, p1.Err)
	labels[p1.Data.ID()] = "P1"

	// software tree
	sw := client.Repository.Software.Items.Create(ctx, softwareitems.CreateOptions{Body: map[string]any{
		"name": prefix + "_sw", "type": "c8y_Software", "softwareType": "ci_r11", "c8y_Global": map[string]any{},
	}})
	require.NoError(t, sw.Err)
	swID := sw.Data.ID()
	deleteLater(swID)
	labels[swID] = "S"
	sv1 := client.Repository.Software.Versions.Create(ctx, swID, softwareversions.CreateOptions{Version: "1.0.0", File: file("sw1.bin")})
	require.NoError(t, sv1.Err)
	labels[sv1.Data.ID()] = "SV1"
	sv2 := client.Repository.Software.Versions.Create(ctx, swID, softwareversions.CreateOptions{Version: "2.0.0", URL: "https://example.invalid/sw2.bin"})
	require.NoError(t, sv2.Err)
	labels[sv2.Data.ID()] = "SV2"
	// a raw software patch: the software version body with a c8y_Patch fragment
	spRes := client.Request(ctx, api.RequestOptions{Method: "POST", Path: "/inventory/managedObjects/" + swID + "/childAdditions", ContentType: "application/vnd.com.nsn.cumulocity.managedobject+json", Body: map[string]any{
		"type":         "c8y_SoftwareBinary",
		"c8y_Software": map[string]any{"version": "1.0.1", "url": ""},
		"c8y_Patch":    map[string]any{"dependency": "1.0.0"},
		"c8y_Global":   map[string]any{},
	}})
	spID := ""
	if spRes.Err != nil {
		section("Software patch", "The platform refused a raw software patch: `"+spRes.Err.Error()+"`")
	} else {
		spID = spRes.Data.Get("id").String()
		labels[spID] = "SP1"
		section("Software patch", "The platform accepted a raw software version with a `c8y_Patch` fragment (SP1).")
	}

	query = func(q string) string {
		res := client.Request(ctx, api.RequestOptions{Method: "GET", Path: "/inventory/managedObjects", Query: url.Values{"query": {q}, "pageSize": {"100"}}})
		if res.Err != nil {
			return "ERR " + res.Err.Error()
		}
		var ids []string
		for _, mo := range res.Data.Get("managedObjects").Array() {
			ids = append(ids, mo.Get("id").String())
		}
		return labelList(ids)
	}

	// the index is asynchronous: wait for the firmware children
	require.Eventually(t, func() bool {
		return query("$filter=(bygroupid("+fwID+")) $orderby=creationTime") == "{P1,V1,V2}"
	}, 60*time.Second, 2*time.Second, "the query must find the three firmware children")

	// 1. stored objects
	dump := func(l string, id string) {
		res := client.Request(ctx, api.RequestOptions{Method: "GET", Path: "/inventory/managedObjects/" + id, Query: url.Values{"withParents": {"true"}}})
		if res.Err != nil {
			section("Stored object "+l, "GET failed: `"+res.Err.Error()+"`")
			return
		}
		var m map[string]any
		_ = json.Unmarshal([]byte(res.Data.String()), &m)
		b, _ := json.MarshalIndent(redact(m), "", "  ")
		section("Stored object "+l, "```json\n"+string(b)+"\n```")
	}
	dump("F (firmware item)", fwID)
	dump("V1 (firmware version, binary)", v1.Data.ID())
	dump("V2 (firmware version, url only)", v2.Data.ID())
	dump("P1 (firmware patch, binary)", p1.Data.ID())
	dump("S (software item)", swID)
	dump("SV1 (software version, binary)", sv1.Data.ID())
	dump("SV2 (software version, url only)", sv2.Data.ID())
	if spID != "" {
		dump("SP1 (raw software patch)", spID)
	}
	// the binary children of V1 and P1
	for _, l := range []struct{ name, id string }{{"V1", v1.Data.ID()}, {"P1", p1.Data.ID()}, {"SV1", sv1.Data.ID()}} {
		res := client.Request(ctx, api.RequestOptions{Method: "GET", Path: "/inventory/managedObjects/" + l.id + "/childAdditions"})
		if res.Err != nil {
			section("Children of "+l.name, "`"+res.Err.Error()+"`")
			continue
		}
		var rows []string
		for _, ref := range res.Data.Get("references").Array() {
			mo := ref.Get("managedObject")
			rows = append(rows, fmt.Sprintf("- type `%s`, name `%s`, keys %v", mo.Get("type").String(), hostRe.ReplaceAllString(mo.Get("name").String(), "<host>"), objectKeys(mo.Map())))
		}
		if len(rows) == 0 {
			rows = []string{"- no child additions"}
		}
		section("Children of "+l.name, rows...)
	}

	// 2. inventory queries
	fwBase := "bygroupid(" + fwID + ")"
	swBase := "bygroupid(" + swID + ")"
	queries := []struct{ name, q string }{
		{"firmware: type c8y_FirmwareBinary", "$filter=(type eq 'c8y_FirmwareBinary' and " + fwBase + ") $orderby=c8y_Firmware.version,creationTime"},
		{"firmware: + not(has(c8y_Patch))", "$filter=(type eq 'c8y_FirmwareBinary' and " + fwBase + " and not(has(c8y_Patch))) $orderby=c8y_Firmware.version,creationTime"},
		{"firmware: + has(c8y_Patch)", "$filter=(type eq 'c8y_FirmwareBinary' and " + fwBase + " and has(c8y_Patch)) $orderby=c8y_Firmware.version,creationTime"},
		{"firmware: + has(c8y_Patch) and dependency eq 1.0.0", "$filter=(type eq 'c8y_FirmwareBinary' and " + fwBase + " and has(c8y_Patch) and c8y_Patch.dependency eq '1.0.0') $orderby=c8y_Firmware.version,creationTime"},
		{"firmware: + dependency eq 9.9.9", "$filter=(type eq 'c8y_FirmwareBinary' and " + fwBase + " and has(c8y_Patch) and c8y_Patch.dependency eq '9.9.9')"},
		{"firmware: + version eq 1.0.1 (the patch version)", "$filter=(type eq 'c8y_FirmwareBinary' and c8y_Firmware.version eq '1.0.1' and " + fwBase + ")"},
		{"firmware: + version eq 1.0.1 and not(has(c8y_Patch))", "$filter=(type eq 'c8y_FirmwareBinary' and c8y_Firmware.version eq '1.0.1' and " + fwBase + " and not(has(c8y_Patch)))"},
		{"firmware: + version eq 1.0.0 and not(has(c8y_Patch))", "$filter=(type eq 'c8y_FirmwareBinary' and c8y_Firmware.version eq '1.0.0' and " + fwBase + " and not(has(c8y_Patch)))"},
		{"firmware: no type, has(c8y_Firmware)", "$filter=(has(c8y_Firmware) and " + fwBase + ")"},
		{"firmware: no type, not(has(c8y_Patch))", "$filter=(" + fwBase + " and not(has(c8y_Patch)))"},
		{"firmware: type neq form `not(has(c8y_Patch))` with leading not and no parens", "$filter=(type eq 'c8y_FirmwareBinary' and " + fwBase + " and not has(c8y_Patch))"},
		{"software: type c8y_SoftwareBinary", "$filter=(type eq 'c8y_SoftwareBinary' and " + swBase + ") $orderby=c8y_Software.version,creationTime"},
		{"software: + not(has(c8y_Patch))", "$filter=(type eq 'c8y_SoftwareBinary' and " + swBase + " and not(has(c8y_Patch))) $orderby=c8y_Software.version,creationTime"},
		{"software: + has(c8y_Patch)", "$filter=(type eq 'c8y_SoftwareBinary' and " + swBase + " and has(c8y_Patch))"},
		{"software: + version eq 1.0.1", "$filter=(type eq 'c8y_SoftwareBinary' and c8y_Software.version eq '1.0.1' and " + swBase + ")"},
	}
	rows := []string{"| query | result |", "|---|---|"}
	for _, q := range queries {
		rows = append(rows, "| "+q.name+" | `"+query(q.q)+"` |")
	}
	section("Inventory queries (bygroupid of the item, labels of the returned objects)", rows...)

	// 3. what the SDK returns
	sdkRows := []string{"| call | result |", "|---|---|"}
	add := func(name, result string) { sdkRows = append(sdkRows, "| "+name+" | "+result+" |") }
	addIDs := func(name string, got []string, errText string) { add(name, labelList(got)+errText) }
	{
		res := client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: fwID})
		got, e := idsOf(res.Items())
		addIDs("firmwareversions.List(FirmwareID=F)", got, e+errSuffix(res.Err))
	}
	{
		got, e := idsOf(client.Repository.Firmware.Versions.ListAll(ctx, firmwareversions.ListOptions{FirmwareID: fwID, PaginationOptions: pagination.PaginationOptions{PageSize: 1}}).Items())
		addIDs("firmwareversions.ListAll(FirmwareID=F, pageSize 1)", got, e)
	}
	for _, v := range []string{"1.0.0", "1.0.1", "2.0.0", "9.9.9"} {
		res := client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{FirmwareID: fwID, Version: v})
		got, e := idsOf(res.Items())
		addIDs("firmwareversions.List(F, Version="+v+")", got, e+errSuffix(res.Err))
	}
	getRef := func(name, ref string) {
		res := client.Repository.Firmware.Versions.Get(ctx, ref, firmwareversions.GetOptions{})
		if res.Err != nil {
			add(name, "ERR "+shortErr(res.Err))
			return
		}
		add(name, label(res.Data.ID())+" (version "+res.Data.Version()+")")
	}
	for _, v := range []string{"1.0.0", "1.0.1", "2.0.0"} {
		getRef("firmwareversions.Get(ByVersion("+v+", F))", firmwareversions.ByVersion(v, fwID))
		getRef("firmwareversions.Get(ByVersionAndName("+v+", name))", firmwareversions.ByVersionAndName(v, prefix+"_fw"))
	}
	for _, v := range []string{"1.0.0", "1.0.1"} {
		res := client.Repository.Firmware.Versions.GetOrCreate(ctx, firmwareversions.ByVersion(v, fwID), firmwareversions.CreateVersionOptions{FirmwareID: fwID, Version: v, URL: "https://example.invalid/getorcreate.bin"})
		if res.Err != nil {
			add("firmwareversions.GetOrCreate(ByVersion("+v+", F))", "ERR "+shortErr(res.Err))
			continue
		}
		labels[res.Data.ID()] = firstNonEmpty(labels[res.Data.ID()], "NEW_"+v)
		add("firmwareversions.GetOrCreate(ByVersion("+v+", F))", fmt.Sprintf("%s found=%v", label(res.Data.ID()), res.Meta["found"]))
	}
	// firmware patches
	{
		res := client.Repository.Firmware.Patches.List(ctx, firmwarepatches.ListOptions{FirmwareID: fwID})
		got, e := idsOf(res.Items())
		addIDs("firmwarepatches.List(FirmwareID=F)", got, e+errSuffix(res.Err))
	}
	getP := func(name, ref string) {
		res := client.Repository.Firmware.Patches.Get(ctx, ref, firmwarepatches.GetOptions{})
		if res.Err != nil {
			add(name, "ERR "+shortErr(res.Err))
			return
		}
		add(name, label(res.Data.ID())+" (version "+res.Data.Version()+", dependency "+res.Data.Dependency()+")")
	}
	for _, v := range []string{"1.0.0", "1.0.1", "2.0.0"} {
		getP("firmwarepatches.Get(ByVersion("+v+", F))", firmwarepatches.ByVersion(v, fwID))
	}
	getP("firmwarepatches.Get(ByVersionAndDependency(1.0.1, 1.0.0, F))", firmwarepatches.ByVersionAndDependency("1.0.1", "1.0.0", fwID))
	getP("firmwarepatches.Get(ByVersionAndDependency(1.0.1, 9.9.9, F))", firmwarepatches.ByVersionAndDependency("1.0.1", "9.9.9", fwID))
	// software versions
	{
		res := client.Repository.Software.Versions.List(ctx, softwareversions.ListOptions{SoftwareID: swID})
		got, e := idsOf(res.Items())
		addIDs("softwareversions.List(SoftwareID=S)", got, e+errSuffix(res.Err))
	}
	{
		got, e := idsOf(client.Repository.Software.Versions.ListAll(ctx, softwareversions.ListOptions{SoftwareID: swID, PaginationOptions: pagination.PaginationOptions{PageSize: 1}}).Items())
		addIDs("softwareversions.ListAll(SoftwareID=S, pageSize 1)", got, e)
	}
	for _, v := range []string{"1.0.0", "1.0.1", "2.0.0"} {
		res := client.Repository.Software.Versions.Get(ctx, softwareversions.ByVersion(v, swID), softwareversions.GetOptions{})
		if res.Err != nil {
			add("softwareversions.Get(ByVersion("+v+", S))", "ERR "+shortErr(res.Err))
			continue
		}
		add("softwareversions.Get(ByVersion("+v+", S))", label(res.Data.ID())+" (version "+res.Data.Version()+")")
	}
	for _, v := range []string{"1.0.0", "1.0.1"} {
		res := client.Repository.Software.Versions.Get(ctx, softwareversions.ByVersionAndName(v, prefix+"_sw", "ci_r11"), softwareversions.GetOptions{})
		if res.Err != nil {
			add("softwareversions.Get(ByVersionAndName("+v+", name, type))", "ERR "+shortErr(res.Err))
			continue
		}
		add("softwareversions.Get(ByVersionAndName("+v+", name, type))", label(res.Data.ID()))
	}
	section("What the SDK returns today", sdkRows...)

}

func objectKeys(m map[string]gjson.Result) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type idItem interface{ ID() string }

// idsOf collects the ids of a result sequence
func idsOf[T idItem](seq iter.Seq2[T, error]) (ids []string, errText string) {
	for it, err := range seq {
		if err != nil {
			return ids, " ERR " + shortErr(err)
		}
		ids = append(ids, it.ID())
	}
	return ids, ""
}

func errSuffix(err error) string {
	if err == nil {
		return ""
	}
	return " ERR " + shortErr(err)
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 160 {
		s = s[:160]
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "/"), "\n", " ")
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
