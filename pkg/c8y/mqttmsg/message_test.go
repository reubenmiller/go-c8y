package mqttmsg

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessageMarshalJSON(t *testing.T) {
	at := time.Date(2026, 12, 23, 10, 11, 12, 345_678_000, time.FixedZone("", 3600))
	cases := []struct {
		name string
		msg  Message
		want string
	}{
		{
			name: "text",
			msg:  Message{Topic: "s/us", Payload: []byte("211,25"), QoS: 1},
			want: `{"topic":"s/us","payload":"211,25","qos":1}`,
		},
		{
			name: "empty payload",
			msg:  Message{Topic: "s/us"},
			want: `{"topic":"s/us","payload":"","qos":0}`,
		},
		{
			name: "binary",
			msg:  Message{Topic: "bin", Payload: []byte{0xff, 0x00, 0x01}, Retain: true},
			want: `{"topic":"bin","payloadBase64":"/wAB","qos":0,"retain":true}`,
		},
		{
			name: "time",
			msg:  Message{Topic: "s/ds", Payload: []byte("510,dev01"), QoS: 1, Time: at},
			want: `{"topic":"s/ds","payload":"510,dev01","qos":1,"time":"2026-12-23T10:11:12.345+01:00"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.msg)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}
}
