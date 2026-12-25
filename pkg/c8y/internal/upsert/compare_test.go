package upsert

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEqualJSON(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{`1`, `1.0`, true}, {`100`, `1e2`, true}, {`9007199254740993`, `9007199254740992`, false},
		{`"1"`, `1`, false}, {`{}`, `{}`, true}, {`{}`, `null`, false}, {`null`, `{}`, false}, {`[1,2]`, `[2,1]`, false},
		{`{"a":null}`, `{}`, false}, {`true`, `true`, true}, {`[{"a":1}]`, `[{"a":1.0}]`, true},
	} {
		a, err := DecodeObject(json.RawMessage(`{"v":` + tt.a + `}`))
		require.NoError(t, err)
		b, err := DecodeObject(json.RawMessage(`{"v":` + tt.b + `}`))
		require.NoError(t, err)
		assert.Equal(t, tt.want, equalJSON(a["v"], b["v"]), "%s and %s", tt.a, tt.b)
	}
}
