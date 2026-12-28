package fakeserver

import (
	"net/http"
	"slices"
	"testing"
)

func TestApplyCQLFilter_QuotedValues(t *testing.T) {
	items := docs(t,
		map[string]any{"id": "1", "name": "it's"},
		map[string]any{"id": "2", "name": "a''b"},
		map[string]any{"id": "3", "name": "x and (y eq z) order by q", "type": "t"},
		map[string]any{"id": "4", "name": "'"},
	)
	for query, want := range map[string][]string{
		"name eq 'it''s'":   {"1"},
		"name eq 'a''b'":    nil,
		"name eq 'a''''b'":  {"2"},
		"name eq ''''":      {"4"},
		"(name eq 'i*''*')": {"1"},
		"$filter=(name eq 'x and (y eq z) order by q') and (type eq 't') $orderby=name": {"3"},
	} {
		if got := ids(applyCQLFilter(items, query)); !slices.Equal(got, want) {
			t.Errorf("applyCQLFilter(%q) = %v, want %v", query, got, want)
		}
	}
}

func TestQueryWithAnOpenQuoteIsRefused(t *testing.T) {
	fs := New(t)
	for _, param := range []string{"query", "q"} {
		status, _ := doRequest(t, fs, http.MethodGet, "/inventory/managedObjects?"+param+"=name+eq+%27it%27s%27", "", jsonAccept)
		if status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d", param, status)
		}
	}
}
