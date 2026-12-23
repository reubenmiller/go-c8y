package smartrest_test

import (
	"math"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/smartrest"
	"github.com/stretchr/testify/assert"
)

func TestEncode(t *testing.T) {
	at := time.Date(2026, 12, 23, 10, 11, 12, 0, time.UTC)
	cases := []struct {
		name string
		rows []smartrest.Record
		want string
	}{
		{"quote of a device", []smartrest.Record{smartrest.Row("400", "c8y_Test", `say "hi", ok`)}, `400,c8y_Test,"say ""hi"", ok"`},
		{"quote of an operation", []smartrest.Record{smartrest.Row("511", "dev01", `say "hi", ok`)}, `511,dev01,"say \"hi\", ok"`},
		{"quote of an own template", []smartrest.Record{smartrest.Row("999", `a "b"`)}, `999,"a ""b"""`},
		{"backslash", []smartrest.Record{smartrest.Row("400", "t", `c:\tmp\new \\ end`)}, `400,t,c:\tmp\new \\ end`},
		{"spaces of a device", []smartrest.Record{smartrest.Row("400", "t", "  padded  ")}, `400,t,"  padded  "`},
		{"spaces of the platform", []smartrest.Record{smartrest.Row("511", "d", "  padded  ")}, `511,d,  padded  `},
		{"line breaks", []smartrest.Record{smartrest.Row("400", "t", "line1\nline2\r")}, "400,t,\"line1\nline2\r\""},
		{"no exponent and no trailing commas", []smartrest.Record{smartrest.Row("200", "c8y_Water", "level", 0.0000001, nil, nil)}, `200,c8y_Water,level,0.0000001`},
		{"types", []smartrest.Record{smartrest.Row("999", 7, int64(-8), uint(9), float32(0.1), math.MaxInt32, true, false, at, types.ProcessingModeCEP)},
			`999,7,-8,9,0.1,2147483647,true,false,2026-12-23T10:11:12.000Z,CEP`},
		{"several values", []smartrest.Record{smartrest.Row("114", []string{"c8y_Restart", "c8y_Command"})}, `114,c8y_Restart,c8y_Command`},
		{"empty values in the middle", []smartrest.Record{smartrest.Row("100", "", "myType")}, `100,,myType`},
		{"only empty values", []smartrest.Record{smartrest.Row("100", "", nil)}, `100`},
		{"by name", []smartrest.Record{smartrest.Row("TEMPERATURE", 25)}, `211,25`},
		{"two rows", []smartrest.Record{smartrest.Row("500"), smartrest.Row("123")}, "500\n123"},
		{"error text", []smartrest.Record{smartrest.Row("41", "200", "requires '3' values: fragment, series, value")}, `41,200,requires '3' values: fragment, series, value`},
		{"nothing", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, string(smartrest.Encode(tc.rows...)))
		})
	}
}

func TestRowNames(t *testing.T) {
	r := smartrest.Row("criticalalarm", "c8y_Overheat")
	assert.Equal(t, "301", r.ID)
	assert.Equal(t, "criticalAlarm", r.Name)
	assert.Equal(t, "301,c8y_Overheat", r.String())

	own := smartrest.Row("myTemplate", 1)
	assert.Equal(t, "myTemplate", own.ID)
	assert.Empty(t, own.Name)
}

func TestCommonMessages(t *testing.T) {
	cases := map[string]smartrest.Record{
		"100,dev,myType":                 smartrest.Device("dev", "myType"),
		"114,c8y_Restart,c8y_Command":    smartrest.SupportedOperations("c8y_Restart", "c8y_Command"),
		"200,c8y_Water,level,3.2,m":      smartrest.Measurement("c8y_Water", "level", 3.2, "m"),
		"211,25":                         smartrest.Temperature(25),
		"301,a,text":                     smartrest.CriticalAlarm("a", "text"),
		"302,a":                          smartrest.MajorAlarm("a", ""),
		"303,a,text":                     smartrest.MinorAlarm("a", "text"),
		"304,a,text":                     smartrest.WarningAlarm("a", "text"),
		"400,c8y_Event,text":             smartrest.Event("c8y_Event", "text"),
		"500":                            smartrest.PendingOperations(),
		"501,c8y_Restart":                smartrest.Executing("c8y_Restart"),
		"502,c8y_Restart,no power":       smartrest.Failed("c8y_Restart", "no power"),
		`503,c8y_Command,"a ""b""",done`: smartrest.Successful("c8y_Command", `a "b"`, "done"),
	}
	assert.Len(t, cases, 13)
	for want, record := range cases {
		assert.Equal(t, want, record.String())
		assert.NotEmpty(t, record.Name, want)
		assert.NoError(t, record.Check(), want)
	}
}

func TestMessageAndTopic(t *testing.T) {
	msg := smartrest.Message(smartrest.Temperature(25), smartrest.CriticalAlarm("c8y_Overheat", "Too hot, stop"))
	assert.Equal(t, smartrest.TopicUpstream, msg.Topic)
	assert.Equal(t, "211,25\n301,c8y_Overheat,\"Too hot, stop\"", string(msg.Payload))
	assert.Zero(t, msg.QoS)

	assert.Equal(t, "s/us", smartrest.Topic("", ""))
	assert.Equal(t, "s/us", smartrest.Topic("", types.ProcessingModePersistent))
	assert.Equal(t, "t/us", smartrest.Topic("", types.ProcessingModeTransient))
	assert.Equal(t, "q/us/pump01", smartrest.Topic("pump01", types.ProcessingModeQuiescent))
	assert.Equal(t, "c/us", smartrest.Topic("", types.ProcessingModeCEP))
}

func TestField(t *testing.T) {
	r := smartrest.Row("528", "dev01", "app", "1.0", "url1", "install")
	assert.Equal(t, "dev01", r.Field("DEVICE"))
	assert.Empty(t, r.Field("software"), "a group has no single value")
	assert.Empty(t, r.Field("url"), "a field of a group")
	assert.Empty(t, r.Field("nothing"))
	assert.Empty(t, smartrest.Row("301", "a").Field("text"))
	assert.Equal(t, "c8y_Restart", smartrest.Row("114", "c8y_Restart", "c8y_Command").Field("operation"))
	assert.Empty(t, smartrest.Row("999", "a").Field("a"))
}
