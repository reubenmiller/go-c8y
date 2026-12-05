package model

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNumber(t *testing.T) {
	var null Number
	assert.True(t, null.IsNull())
	assert.Equal(t, 0.0, null.SimpleFloat64())
	b, err := null.MarshalJSON()
	require.NoError(t, err)
	assert.Equal(t, "null", string(b))

	n := Number{Number: json.Number("1.5")}
	assert.False(t, n.IsNull())
	assert.Equal(t, 1.5, n.SimpleFloat64())
	b, err = n.MarshalJSON()
	require.NoError(t, err)
	assert.Equal(t, "1.5", string(b))
}

func TestTimestamp(t *testing.T) {
	var ts Timestamp
	require.NoError(t, ts.UnmarshalJSON([]byte(`1700000000`)))
	assert.Equal(t, int64(1700000000), ts.Unix())

	var iso Timestamp
	require.NoError(t, iso.UnmarshalJSON([]byte(`"2024-01-02T03:04:05Z"`)))
	assert.Equal(t, "2024-01-02T03:04:05Z", iso.String())

	var nano Timestamp
	require.NoError(t, nano.UnmarshalJSON([]byte(`"2024-01-02T03:04:05.123456789Z"`)))
	assert.True(t, nano.Equal(Timestamp{Time: time.Date(2024, 1, 2, 3, 4, 5, 123456789, time.UTC)}))

	assert.Error(t, (&Timestamp{}).UnmarshalJSON([]byte(`"nope"`)))
}
