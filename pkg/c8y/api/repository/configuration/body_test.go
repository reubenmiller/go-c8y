package configuration

import (
	"encoding/json"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/internal/repoitem"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithDefaults(t *testing.T) {
	got := withDefaults(map[string]any{"name": "a"})
	assert.Equal(t, map[string]any{"name": "a", "type": FragmentConfiguration, "c8y_Global": map[string]any{}}, got)

	given := map[string]any{"type": "other", "c8y_Global": 1}
	assert.Equal(t, given, withDefaults(given), "type and c8y_Global which are set are kept")

	raw := json.RawMessage(`{"name":"a"}`)
	assert.Equal(t, raw, withDefaults(raw), "a body of another kind is sent as it is")
}

func TestCreateOptionsValues(t *testing.T) {
	raw := json.RawMessage(`{"name":"a","type":"c8y_ConfigurationDump"}`)

	same, err := repoitem.SetFields(raw, CreateOptions{}.values())
	require.NoError(t, err)
	assert.Equal(t, raw, same, "no typed field: the body is unchanged")

	opt := CreateOptions{
		Description: "desc",
		DeviceType:  "c8y_Linux",
		Fragments:   []model.Fragment{model.Frag("c8y_Extra", map[string]any{"a": 1})},
	}
	got, err := repoitem.SetFields(raw, opt.values())
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"a","type":"c8y_ConfigurationDump","description":"desc","deviceType":"c8y_Linux","c8y_Extra":{"a":1}}`, string(got.(json.RawMessage)))

	m, err := repoitem.SetFields(map[string]any{"name": "a"}, opt.values())
	require.NoError(t, err)
	assert.Equal(t, "desc", m.(map[string]any)["description"])
}

func TestListOptionsQuery(t *testing.T) {
	assert.Equal(t, "$filter=(type eq 'c8y_ConfigurationDump') $orderby=name,creationTime", ListOptions{}.query(true))
	assert.Equal(t, "$filter=(type eq 'c8y_ConfigurationDump')", ListOptions{}.query(false))
	assert.Equal(t, "$filter=(type eq 'c8y_ConfigurationDump') $orderby=name", ListOptions{OrderBy: "name"}.query(false))
	assert.Equal(t,
		"$filter=has(c8y_A) and (type eq 'c8y_ConfigurationDump') and (configurationType eq 'agent') and (name eq 'n') and (deviceType eq 'd') and (description eq 'x') $orderby=name",
		ListOptions{Query: "has(c8y_A)", ConfigurationType: "agent", Name: "n", DeviceType: "d", Description: "x", OrderBy: "name"}.query(true))
}
