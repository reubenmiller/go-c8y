package fakeserver

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFilterItems_CreatedAndLastUpdated(t *testing.T) {
	items := []json.RawMessage{
		json.RawMessage(`{"id":"1","creationTime":"2026-01-01T00:00:00.000Z","lastUpdated":"2026-03-01T00:00:00.000Z"}`),
		json.RawMessage(`{"id":"2","creationTime":"2026-02-01T00:00:00.000Z","lastUpdated":"2026-02-01T00:00:00.000Z"}`),
	}
	for query, want := range map[string][]string{
		"createdFrom=2030-01-01T00:00:00Z":     {},
		"createdFrom=2026-02-01T00:00:00Z":     {"2"},
		"createdTo=2026-01-15T00:00:00Z":       {"1"},
		"lastUpdatedFrom=2026-02-15T00:00:00Z": {"1"},
		"lastUpdatedTo=2026-02-15T00:00:00Z":   {"2"},
	} {
		q, err := url.ParseQuery(query)
		assert.NoError(t, err)
		got := []string{}
		for _, item := range filterItemsByQuery(q, items) {
			got = append(got, getJSONPath(item, "id"))
		}
		assert.Equal(t, want, got, query)
	}
}
