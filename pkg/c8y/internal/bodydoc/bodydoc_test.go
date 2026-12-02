package bodydoc

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApply_NothingSetReturnsBodyUnchanged(t *testing.T) {
	raw := json.RawMessage(`{"zeta":1,"alpha":{"b":2,"a":1.50}}`)
	got, err := Apply(raw, []Value{{"type", ""}, {"time", time.Time{}}, {"source.id", nil}}, nil)
	require.NoError(t, err)
	assert.Equal(t, raw, got)

	// a zero time with a location is empty too (time.Time.IsZero)
	got, err = Apply(raw, []Value{{"time", time.Time{}.In(time.FixedZone("x", 3600))}}, nil)
	require.NoError(t, err)
	assert.Equal(t, raw, got)

	got, err = Apply(nil, nil, nil)
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestApply_TypedValuesOverBody(t *testing.T) {
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	body := map[string]any{"type": "from-body", "text": "kept", "source": map[string]any{"id": "1"}}
	got, err := Apply(body, []Value{{"source.id", "77"}, {"type", "typed"}, {"time", ts}},
		[]model.Fragment{model.Frag("c8y_X", map[string]any{"a": 1})})
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"typed","text":"kept","source":{"id":"77"},"time":"2024-01-02T03:04:05Z","c8y_X":{"a":1}}`, string(got.(json.RawMessage)))
	// the body is not modified
	assert.Equal(t, "from-body", body["type"])
	assert.Equal(t, "1", body["source"].(map[string]any)["id"])
}

func TestApply_NilBodyAndRawKeyOrder(t *testing.T) {
	got, err := Apply(nil, []Value{{"source.id", "5"}, {"type", "t"}}, nil)
	require.NoError(t, err)
	assert.Equal(t, `{"source":{"id":"5"},"type":"t"}`, string(got.(json.RawMessage)))

	raw := json.RawMessage(`{"zeta":1,"alpha":true}`)
	got, err = Apply(raw, []Value{{"type", "t"}}, nil)
	require.NoError(t, err)
	assert.Equal(t, `{"zeta":1,"alpha":true,"type":"t"}`, string(got.(json.RawMessage)))
	assert.Equal(t, `{"zeta":1,"alpha":true}`, string(raw))
}
