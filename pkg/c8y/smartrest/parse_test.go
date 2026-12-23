package smartrest_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/smartrest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The rows of the live checks of 2026-12-23: text on the wire and its values.
var liveRows = []struct {
	name string
	wire string
	want [][]string // ID and values of each row
}{
	{"up: doubled quotes", `400,t,"a ""b"" c"`, [][]string{{"400", "t", `a "b" c`}}},
	{"up: only a quote", `400,t,""""`, [][]string{{"400", "t", `"`}}},
	{"up: backslash quote is wrong there too", `400,t,"a \"b\" c"`, [][]string{{"400", "t", `a \b\ c`}}},
	{"up: quotes in the middle are dropped", `400,t,a "b" c`, [][]string{{"400", "t", `a b c`}}},
	{"up: backslashes", `400,t,"c:\tmp\new \\ end"`, [][]string{{"400", "t", `c:\tmp\new \\ end`}}},
	{"up: unquoted backslashes", `400,t,c:\tmp\new \\ end`, [][]string{{"400", "t", `c:\tmp\new \\ end`}}},
	{"up: comma and line break", "400,\"a,b\",\"line1\nline2\"", [][]string{{"400", "a,b", "line1\nline2"}}},
	{"up: spaces", `400,t,  padded  `, [][]string{{"400", "t", "  padded  "}}},
	{"up: CRLF and empty lines", "211,25\r\n\n211,26\r\n", [][]string{{"211", "25"}, {"211", "26"}}},
	{"up: empty values", `100,,`, [][]string{{"100", "", ""}}},
	{"down: quotes", `511,dev01,"say \"hi\", ok"`, [][]string{{"511", "dev01", `say "hi", ok`}}},
	{"down: literal backslashes", `511,dev01,"a \\"b\\" c"`, [][]string{{"511", "dev01", `a \"b\" c`}}},
	{"down: ends with a backslash", `511,dev01,"ends with quote \"x\" \"`, [][]string{{"511", "dev01", `ends with quote "x" \`}}},
	{"down: ends with a backslash, next row", "511,d,\"a, \\\"\r\n510,d", [][]string{{"511", "d", `a, \`}, {"510", "d"}}},
	{"down: ends with a quote", `511,d,"a, \""`, [][]string{{"511", "d", `a, "`}}},
	{"down: unquoted backslash", `511,d,a\`, [][]string{{"511", "d", `a\`}}},
	{"down: doubled quotes are one", `511,d,"a ""b"" c"`, [][]string{{"511", "d", `a "b" c`}}},
	{"down: empty quoted", `511,d,""`, [][]string{{"511", "d", ""}}},
	{"down: pending operations", "510,dev01\n511,dev01,ls", [][]string{{"510", "dev01"}, {"511", "dev01", "ls"}}},
	{"down: own template", `dc99,"a \"b\""`, [][]string{{"dc99", `a "b"`}}},
	{"own template: backslash before a quote and more text", `999,"a\""b"`, [][]string{{"999", `a\"b`}}},
	{"error: unknown template", `40,999,No static template for this message id`, [][]string{{"40", "999", "No static template for this message id"}}},
	{"error: commas", `41,200,requires '3' values: fragment, series, value`, [][]string{{"41", "200", "requires '3' values: fragment, series, value"}}},
	{"error: without template", `50,,Error of type: SuperCsvException with message: unexpected end of file, line 1`, [][]string{{"50", "", "Error of type: SuperCsvException with message: unexpected end of file, line 1"}}},
	{"error: text with lines", "50,504,first\nsecond, third\r\n\n41,211,value is not a number\r\n40,x", [][]string{{"50", "504", "first\nsecond, third"}, {"41", "211", "value is not a number"}, {"40", "x"}}},
	{"603", `603,100,101,603`, [][]string{{"603", "100", "101", "603"}}},
}

func rows(records []smartrest.Record) [][]string {
	var out [][]string
	for _, r := range records {
		out = append(out, append([]string{r.ID}, r.Fields...))
	}
	return out
}

func TestParse(t *testing.T) {
	for _, tc := range liveRows {
		t.Run(tc.name, func(t *testing.T) {
			records, err := smartrest.Parse([]byte(tc.wire))
			require.NoError(t, err)
			assert.Equal(t, tc.want, rows(records))
		})
	}
}

func TestParseNamesTheRecords(t *testing.T) {
	records, err := smartrest.Parse([]byte("510,dev01\n511,dev01,ls"))
	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, "restart", records[0].Name)
	assert.Equal(t, "command", records[1].Name)
	assert.Equal(t, "ls", records[1].Field("command"))

	records, err = smartrest.Parse(nil)
	require.NoError(t, err)
	assert.Empty(t, records)
}

func TestParseUnclosedQuote(t *testing.T) {
	for _, wire := range []string{
		"211,1\n400,t,\"open",
		"211,1\n400,t,a\"b",
		"211,1\n511,d,\"open",
		"211,1\n\"open",
		// documented limit: a backslash before another value
		"211,1\n511,d,\"x, \\\",y",
	} {
		records, err := smartrest.Parse([]byte(wire))
		assert.ErrorIs(t, err, smartrest.ErrUnclosedQuote, wire)
		assert.ErrorContains(t, err, "line 2", wire)
		assert.Equal(t, [][]string{{"211", "1"}}, rows(records), wire)
	}
	// a value with a line break counts as two lines
	_, err := smartrest.Parse([]byte("400,t,\"a\nb\"\n400,t,\"open"))
	assert.ErrorContains(t, err, "line 3")
}

// quoteBeforeRow is a value which the quoting of the platform cannot carry: a
// quote and a line break which looks like the end of a row.
var quoteBeforeRow = regexp.MustCompile("\"\r?\n[0-9]{3,}(,|\r?\n)")

// readable reports whether the platform's quoting can carry the values: see the
// limits in the package documentation.
func readable(values []string) bool {
	for i, v := range values {
		quoted := strings.ContainsAny(v, "\",\r\n")
		if quoted && strings.HasSuffix(v, `\`) && i < len(values)-1 {
			return false
		}
		if quoteBeforeRow.MatchString(v) {
			return false
		}
	}
	return true
}

func trimmed(values []string) []string {
	for len(values) > 0 && values[len(values)-1] == "" {
		values = values[:len(values)-1]
	}
	return values
}

// roundTrip encodes two rows of the template and reads them again.
func roundTrip(t *testing.T, id string, a, b, c string) {
	t.Helper()
	sent := []smartrest.Record{smartrest.Row(id, a, b, c), smartrest.Row(id, c, a)}
	wire := smartrest.Encode(sent...)
	got, err := smartrest.Parse(wire)
	require.NoError(t, err, "wire: %q", wire)
	require.Len(t, got, len(sent), "wire: %q", wire)
	for i := range sent {
		assert.Equal(t, id, got[i].ID, "wire: %q", wire)
		assert.Equal(t, strings.Join(trimmed(sent[i].Fields), "|"), strings.Join(trimmed(got[i].Fields), "|"), "wire: %q", wire)
		assert.Len(t, trimmed(got[i].Fields), len(trimmed(sent[i].Fields)), "wire: %q", wire)
	}
}

func addSeeds(f *testing.F) {
	f.Add("", "", "")
	for _, row := range liveRows {
		last := row.want[0]
		f.Add(last[len(last)-1], row.wire, "")
	}
	f.Add(`a "b" c`, `c:\tmp\new \\ end`, `a "b" c \`)
	f.Add(`say "hi", ok`, "  padded  ", "line1\r\nline2")
	f.Add(`ends with quote "x" \`, "", "")
	f.Add("ü€\t#'", `"`, `\"`)
}

func FuzzRoundTripUpstream(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, a, b, c string) {
		roundTrip(t, "400", a, b, c)
	})
}

func FuzzRoundTripDownstream(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, a, b, c string) {
		if !readable(trimmed([]string{a, b, c})) || !readable(trimmed([]string{c, a})) {
			t.Skip("a documented limit of the quoting of the platform")
		}
		roundTrip(t, "511", a, b, c)
	})
}

func FuzzParse(f *testing.F) {
	for _, row := range liveRows {
		f.Add([]byte(row.wire))
	}
	f.Add([]byte("511,d,\"\\\""))
	f.Add([]byte("50,\n\n\""))
	f.Fuzz(func(t *testing.T, payload []byte) {
		records, err := smartrest.Parse(payload)
		if err != nil {
			require.ErrorIs(t, err, smartrest.ErrUnclosedQuote)
		}
		// whatever was read can be written, checked and marshaled
		smartrest.Encode(records...)
		for _, r := range records {
			_ = r.Check()
			_, err := r.MarshalJSON()
			require.NoError(t, err)
		}
		_, err = json.Marshal(records)
		require.NoError(t, err)
	})
}
