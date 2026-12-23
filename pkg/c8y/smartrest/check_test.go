package smartrest_test

import (
	"encoding/json"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/smartrest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheck(t *testing.T) {
	row := smartrest.Row
	cases := []struct {
		record smartrest.Record
		want   []string // parts of the error, none for a valid row
	}{
		{row("211", 25), nil},
		{row("301", "a", "", "2026-12-23T10:00:00Z"), nil},
		{row("100"), nil},
		{row("105", "", ""), nil},
		{row("116", "a", "1", "url", "b"), nil},
		{row("210", "", 3), nil},
		{row("401", 51.1, 6.9, 67, 2.5), nil},
		{row("402", 51.1, 6.9, 67, 2.5), nil},
		{row("407", "c8y_MyEvent"), nil},
		{row("140"), nil},
		{row("101", "child", "", "", "TRUE"), nil},
		{row("200", "c8y_Water", "", "abc"), []string{"200 measurement:", "series is required", "value is not a number"}},
		{row("200"), []string{"fragment is required", "series is required", "value is required"}},
		{row("211", "NaN"), []string{"temperature is not a number"}},
		{row("117", "1.5"), []string{"interval is not an integer"}},
		{row("101", "child", "", "", "yes"), []string{"isChildDevice is not a boolean"}},
		{row("211", 25, "notatime"), []string{"time is not an RFC 3339 date"}},
		{row("306", "a", "b"), []string{"too many values: 2, the template has 1 fields"}},
		{row("210"), []string{"rssi or ber is required"}},
		{row("210", "", "", "2026-12-23T10:00:00Z"), []string{"rssi or ber is required"}},
		{row("307", "a"), []string{"fragment is required"}},
		{row("107"), []string{"fragment is required"}},
		{row("201", "t"), []string{"values is required"}},
		{row("201", "t", "", "f", "s"), []string{"values[0].value is required"}},
		{row("201", "t", "", "f", "s", "1", "", "f", "s", "x"), []string{"values[1].value is not a number"}},
		{row("112", 51.1, 6.9, 67, 2.5), []string{"accuracy is not an integer"}},
		{row("141"), []string{"software is required"}},
		{row("142"), []string{"software is required"}},
		{row("142", "a"), []string{"software[0].version is required"}},
	}
	for _, tc := range cases {
		t.Run(tc.record.String(), func(t *testing.T) {
			before := tc.record.String()
			err := tc.record.Check()
			if tc.want == nil {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.NotErrorIs(t, err, smartrest.ErrUnknownTemplate)
			for _, part := range tc.want {
				assert.ErrorContains(t, err, part)
			}
			assert.Equal(t, before, tc.record.String())
		})
	}
	assert.ErrorIs(t, row("999", "a").Check(), smartrest.ErrUnknownTemplate)
}

func TestMarshalJSON(t *testing.T) {
	cases := map[string]string{
		"528,dev01,app,1.0,url1,install,tool,2.0,,delete": `{"id":"528","name":"updateSoftware","device":"dev01","software":[{"name":"app","version":"1.0","url":"url1","action":"install"},{"name":"tool","version":"2.0","action":"delete"}]}`,
		`511,dev01,"echo \"<hi>\""`:                       `{"id":"511","name":"command","device":"dev01","command":"echo \"\u003chi\u003e\""}`,
		"200,c8y_Water,level,3.20":                        `{"id":"200","name":"measurement","fragment":"c8y_Water","series":"level","value":3.20}`,
		"200,f,s,+5":                                      `{"id":"200","name":"measurement","fragment":"f","series":"s","value":"+5"}`,
		"200,f,s,abc":                                     `{"id":"200","name":"measurement","fragment":"f","series":"s","value":"abc"}`,
		"200,,s":                                          `{"id":"200","name":"measurement","fragment":"","series":"s"}`,
		"101,c,,,False":                                   `{"id":"101","name":"childDevice","childId":"c","isChildDevice":false}`,
		"114,a,,b,,":                                      `{"id":"114","name":"supportedOperations","operation":["a","","b"]}`,
		"201,t,,f,s,1":                                    `{"id":"201","name":"measurements","type":"t","values":[{"fragment":"f","series":"s","value":1}]}`,
		"530,d,10.0.0.67,22,key":                          `{"id":"530","name":"remoteAccessConnect","device":"d","hostname":"10.0.0.67","port":22,"connectionKey":"key"}`,
		"306,a,b,c":                                       `{"id":"306","name":"clearAlarm","type":"a","extra":["b","c"]}`,
		"500":                                             `{"id":"500","name":"getPendingOperations"}`,
		"999,a,1":                                         `{"id":"999","values":["a","1"]}`,
		"999":                                             `{"id":"999"}`,
		"50,,Error, of type":                              `{"id":"50","name":"processingError","message":"Error, of type"}`,
	}
	for wire, want := range cases {
		records, err := smartrest.Parse([]byte(wire))
		require.NoError(t, err, wire)
		require.Len(t, records, 1, wire)
		got, err := json.Marshal(records[0])
		require.NoError(t, err, wire)
		assert.Equal(t, want, string(got), wire)
	}
}
