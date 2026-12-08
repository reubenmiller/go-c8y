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
