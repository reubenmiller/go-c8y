package model

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMeasurementValue_OneSeries(t *testing.T) {
	f := MeasurementValue("c8y_Temperature", "T", 21.5, "C")
	assert.Equal(t, "c8y_Temperature", f.FragmentKey())

	b, err := json.Marshal(f)
	require.NoError(t, err)
	assert.JSONEq(t, `{"T":{"value":21.5,"unit":"C"}}`, string(b))

	var _ Fragment = f
}

func TestSeries_TwoSeriesAndReuse(t *testing.T) {
	base := Series("c8y_Power")
	a := base.Value("L1", 1, "W")
	b := base.Value("L2", 2, "W")

	ja, err := json.Marshal(a)
	require.NoError(t, err)
	jb, err := json.Marshal(b)
	require.NoError(t, err)
	assert.Equal(t, `{"L1":{"value":1,"unit":"W"}}`, string(ja))
	assert.Equal(t, `{"L2":{"value":2,"unit":"W"}}`, string(jb))

	both, err := json.Marshal(a.Value("L2", 2, "W"))
	require.NoError(t, err)
	assert.Equal(t, `{"L1":{"value":1,"unit":"W"},"L2":{"value":2,"unit":"W"}}`, string(both), "series keep their order")

	// the same series twice: the later value wins
	again, err := json.Marshal(a.Value("L1", 5, "W"))
	require.NoError(t, err)
	assert.Equal(t, `{"L1":{"value":5,"unit":"W"}}`, string(again))
	ja2, _ := json.Marshal(a)
	assert.Equal(t, string(ja), string(ja2), "Value does not change the receiver")
}

func TestMeasurementValue_EmptyUnitAndEscaping(t *testing.T) {
	b, err := json.Marshal(MeasurementValue("c8y_X", `a"b`, 3, ""))
	require.NoError(t, err)
	assert.Equal(t, `{"a\"b":{"value":3}}`, string(b))
	assert.True(t, json.Valid(b))

	b, err = json.Marshal(MeasurementValue("c8y_X", "S", 1, `q"u`))
	require.NoError(t, err)
	assert.JSONEq(t, `{"S":{"value":1,"unit":"q\"u"}}`, string(b))
}

func TestMeasurementValue_NotANumberFailsToMarshal(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := json.Marshal(MeasurementValue("c8y_X", "S", v, "u"))
		require.Error(t, err)
	}
}

// The builder gives the same create body as the hand-nested maps it replaces.
func TestMeasurementFragment_SameBodyAsNestedMaps(t *testing.T) {
	base := []byte(`{"source":{"id":"1"},"type":"c8y_Test"}`)
	cases := []struct {
		name    string
		builder Fragment
		maps    Fragment
	}{
		{
			name:    "one series",
			builder: MeasurementValue("c8y_Temperature", "T", 21.5, "C"),
			maps:    Frag("c8y_Temperature", map[string]any{"T": map[string]any{"value": 21.5, "unit": "C"}}),
		},
		{
			name:    "two series",
			builder: Series("c8y_Power").Value("L1", 1.2, "kW").Value("L2", 1e21, "kW"),
			maps: Frag("c8y_Power", map[string]any{
				"L1": map[string]any{"value": 1.2, "unit": "kW"},
				"L2": map[string]any{"value": 1e21, "unit": "kW"},
			}),
		},
		{
			name:    "no unit",
			builder: MeasurementValue("c8y_Counter", "N", 3, ""),
			maps:    Frag("c8y_Counter", map[string]any{"N": map[string]any{"value": 3.0}}),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := MergeFragments(base, []Fragment{c.builder})
			require.NoError(t, err)
			want, err := MergeFragments(base, []Fragment{c.maps})
			require.NoError(t, err)
			assert.JSONEq(t, string(want), string(got))
		})
	}
}
