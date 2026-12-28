package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQuery(t *testing.T) {
	q := NewInventoryQuery().
		AddOrderBy("name").
		AddOrderBy("creationTime").
		AddFilterEqStr("type", "c8y_Software").
		AddFilterEqStr("name", "foo").
		AddFilterEqStr("softwareType", "bar").
		Build()

	assert.Equal(t, "$filter=(type eq 'c8y_Software') and (name eq 'foo') and (softwareType eq 'bar') $orderby=name,creationTime", q)
}

func TestAndFilter(t *testing.T) {
	assert.Equal(t, "$filter=(type eq 'x')", AndFilter("", "(type eq 'x')"))
	assert.Equal(t, "$filter=(has(a)) and has(b) $orderby=name", AndFilter("$filter=has(a) $orderby=name", "has(b)"))
	assert.Equal(t, "$filter=(type eq 'x') and has(b)", AndFilter("", "(type eq 'x')", "", "has(b)"))
	assert.Equal(t, "$filter=has(a)", AndFilter("$filter=has(a)", ""))
	assert.Equal(t, "$filter=has(b) $orderby=name", AndFilter("$orderby=name", "has(b)"))
}

func TestAddFilterOpEscapesQuotes(t *testing.T) {
	for value, want := range map[string]string{
		"it's":    "$filter=(name eq 'it''s')",
		"a''b":    "$filter=(name eq 'a''''b')",
		`a\b "c"`: `$filter=(name eq 'a\b "c"')`,
		"a*":      "$filter=(name eq 'a*')",
	} {
		assert.Equal(t, want, NewInventoryQuery().AddFilterEqStr("name", value).Build())
	}
}
