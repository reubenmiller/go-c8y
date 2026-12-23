package smartrest_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/smartrest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The template numbers of the catalog.
var (
	upstreamIDs = "100 101 102 104 105 107 110 111 112 113 114 115 116 117 118 119 120 121 122 123 125 140 141 142 143 150 " +
		"200 201 210 211 212 301 302 303 304 305 306 307 400 401 402 407 408 500 501 502 503 504 505 506 507 600 602"
	downstreamIDs = "40 41 50 106 124 510 511 513 515 516 517 518 519 520 521 522 523 524 525 526 527 528 529 530 531 532 601 603"
)

func TestCatalogTemplates(t *testing.T) {
	ids := map[smartrest.Direction][]string{}
	for _, tpl := range smartrest.Templates() {
		ids[tpl.Direction] = append(ids[tpl.Direction], tpl.ID)
	}
	assert.Equal(t, strings.Fields(upstreamIDs), ids[smartrest.Upstream])
	assert.Equal(t, strings.Fields(downstreamIDs), ids[smartrest.Downstream])
}

// The reply to 602 of the CI tenant on 2026-12-23 (platform 2026.475.0).
const reply602 = "603,100,101,102,104,105,106,107,110,111,112,113,114,115,116,117,118,119,120,121,122,123,124,125,130,131,132,140,141,142,143,150,200,201,210,211,212,301,302,303,304,305,306,307,400,401,402,407,408,500,501,502,503,504,505,506,507,510,511,513,515,516,517,518,519,520,521,522,523,524,525,526,527,528,530,531,532,600,600,602,603"

func TestCatalogCoversTheTenantTemplates(t *testing.T) {
	records, err := smartrest.Parse([]byte(reply602))
	require.NoError(t, err)
	require.Len(t, records, 1)
	var missing []string
	for _, id := range records[0].Fields {
		if _, ok := smartrest.LookupTemplate(id); !ok {
			missing = append(missing, id)
		}
	}
	// 130, 131 and 132 are not documented
	assert.Equal(t, []string{"130", "131", "132"}, missing)
}

func TestCatalogRules(t *testing.T) {
	ids, names, previous := map[string]bool{}, map[string]bool{}, 0
	for _, tpl := range smartrest.Templates() {
		number, err := strconv.Atoi(tpl.ID)
		require.NoError(t, err)
		assert.Greater(t, number, previous, "ordered by number")
		previous = number
		assert.False(t, ids[tpl.ID], "unique ID %s", tpl.ID)
		assert.False(t, names[strings.ToLower(tpl.Name)], "unique name %s", tpl.Name)
		ids[tpl.ID], names[strings.ToLower(tpl.Name)] = true, true
		assert.NotEmpty(t, tpl.Description, tpl.ID)
		assert.Contains(t, []smartrest.Direction{smartrest.Upstream, smartrest.Downstream}, tpl.Direction, tpl.ID)

		reserved := []string{"id"}
		if !slices.Contains([]string{"40", "41", "50", "603"}, tpl.ID) {
			reserved = append(reserved, "template")
		}
		if tpl.Direction == smartrest.Downstream {
			reserved = append(reserved, "topic", "payload", "qos", "time")
		}
		optional := false
		for i, f := range tpl.Fields {
			assert.NotContains(t, reserved, f.Name, tpl.ID)
			if f.Repeated {
				assert.Equal(t, len(tpl.Fields)-1, i, "%s: only the last field is repeated", tpl.ID)
			}
			if f.Required && optional {
				assert.Contains(t, []string{"122", "201", "408"}, tpl.ID, "%s: %s is required after an optional field", tpl.ID, f.Name)
			}
			optional = optional || !f.Required
			assert.Equal(t, f.Type == smartrest.TypeGroup, len(f.Fields) > 0, "%s: %s", tpl.ID, f.Name)
			for _, sub := range f.Fields {
				assert.True(t, f.Repeated && !sub.Repeated && sub.Type != smartrest.TypeGroup, "%s: %s", tpl.ID, sub.Name)
			}
		}
		if tpl.Reply != "" {
			reply, ok := smartrest.LookupTemplate(tpl.Reply)
			assert.True(t, ok && reply.Direction == smartrest.Downstream, "%s: reply %s", tpl.ID, tpl.Reply)
		}
	}
}

func TestCatalogExamples(t *testing.T) {
	for _, tpl := range smartrest.Templates() {
		records, err := smartrest.Parse([]byte(tpl.Example))
		require.NoError(t, err, tpl.ID)
		require.Len(t, records, 1, tpl.ID)
		assert.Equal(t, tpl.ID, records[0].ID)
		assert.NoError(t, records[0].Check(), tpl.ID)
		assert.Equal(t, tpl.Example, string(smartrest.Encode(records...)), tpl.ID)
		data, err := records[0].MarshalJSON()
		require.NoError(t, err, tpl.ID)
		assert.True(t, json.Valid(data), "%s: %s", tpl.ID, data)
		assert.NotContains(t, string(data), `"extra"`, tpl.ID)
	}
}

func TestLookupTemplate(t *testing.T) {
	for _, key := range []string{"criticalAlarm", "CRITICALALARM", "301"} {
		tpl, ok := smartrest.LookupTemplate(key)
		require.True(t, ok, key)
		assert.Equal(t, "301", tpl.ID)
		require.Len(t, tpl.Fields, 3)
		assert.Equal(t, "type", tpl.Fields[0].Name)
		assert.True(t, tpl.Fields[0].Required)
		assert.Equal(t, "text", tpl.Fields[1].Name)
		assert.Equal(t, "time", tpl.Fields[2].Name)
	}
	_, ok := smartrest.LookupTemplate("999")
	assert.False(t, ok)
	_, ok = smartrest.LookupTemplate("")
	assert.False(t, ok)
}

func TestCatalogIsACopy(t *testing.T) {
	change := func(tpl *smartrest.Template) {
		tpl.Name = "changed"
		for i := range tpl.Fields {
			tpl.Fields[i].Name = "changed"
			for j := range tpl.Fields[i].Fields {
				tpl.Fields[i].Fields[j].Name = "changed"
			}
		}
	}
	before, err := json.Marshal(smartrest.Templates())
	require.NoError(t, err)
	all := smartrest.Templates()
	for i := range all {
		change(&all[i])
		one, ok := smartrest.LookupTemplate(all[i].ID)
		require.True(t, ok)
		change(&one)
	}
	after, err := json.Marshal(smartrest.Templates())
	require.NoError(t, err)
	assert.JSONEq(t, string(before), string(after))
}

func BenchmarkLookupTemplate(b *testing.B) {
	for b.Loop() {
		smartrest.LookupTemplate("templates")
	}
}
