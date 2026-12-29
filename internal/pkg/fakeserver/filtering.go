package fakeserver

import (
	"bytes"
	"cmp"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// FilterItems applies standard Cumulocity query parameters to a slice of documents.
// Supported filters: source, type, status, severity, dateFrom, dateTo, createdFrom,
// createdTo, lastUpdatedFrom, lastUpdatedTo, fragmentType, text, deviceId, agentId.
func FilterItems(r *http.Request, items []json.RawMessage) []json.RawMessage {
	return filterItemsByQuery(r.URL.Query(), items)
}

// filterItemsByQuery is FilterItems for the given query parameters.
func filterItemsByQuery(q url.Values, items []json.RawMessage) []json.RawMessage {
	var filters []func(json.RawMessage) bool

	if v := q.Get("source"); v != "" {
		filters = append(filters, fieldEquals("source.id", v))
	}
	if v := q.Get("type"); v != "" {
		// type can be comma-separated for alarms
		types := strings.Split(v, ",")
		filters = append(filters, fieldIn("type", types))
	}
	if v := q.Get("status"); v != "" {
		statuses := strings.Split(v, ",")
		filters = append(filters, fieldIn("status", statuses))
	}
	if v := q.Get("severity"); v != "" {
		severities := strings.Split(v, ",")
		filters = append(filters, fieldIn("severity", severities))
	}
	if v := q.Get("dateFrom"); v != "" {
		filters = append(filters, dateAfterOrEqual(v))
	}
	if v := q.Get("dateTo"); v != "" {
		filters = append(filters, dateBeforeOrEqual(v))
	}
	for _, r := range []struct {
		param, field string
		from         bool
	}{
		{"createdFrom", "creationTime", true},
		{"createdTo", "creationTime", false},
		{"lastUpdatedFrom", "lastUpdated", true},
		{"lastUpdatedTo", "lastUpdated", false},
	} {
		if v := q.Get(r.param); v != "" {
			filters = append(filters, fieldTime(r.field, v, r.from))
		}
	}
	if v := q.Get("fragmentType"); v != "" {
		filters = append(filters, hasField(v))
	}
	if v := q.Get("text"); v != "" {
		filters = append(filters, fieldContains("text", v))
	}
	if v := q.Get("deviceId"); v != "" {
		filters = append(filters, fieldEquals("deviceId", v))
	}
	if v := q.Get("agentId"); v != "" {
		filters = append(filters, fieldEquals("agentId", v))
	}
	if v := q.Get("bulkOperationId"); v != "" {
		filters = append(filters, fieldEquals("bulkOperationId", v))
	}
	if v := q.Get("name"); v != "" {
		filters = append(filters, fieldEquals("name", v))
	}

	if len(filters) == 0 {
		return items
	}

	var result []json.RawMessage
	for _, item := range items {
		match := true
		for _, f := range filters {
			if !f(item) {
				match = false
				break
			}
		}
		if match {
			result = append(result, item)
		}
	}
	return result
}

// ReverseItems returns items in reverse order (newest first, matching Cumulocity default).
func ReverseItems(items []json.RawMessage) []json.RawMessage {
	n := len(items)
	out := make([]json.RawMessage, n)
	for i, item := range items {
		out[n-1-i] = item
	}
	return out
}

// --- filter predicates ---

func fieldEquals(path, value string) func(json.RawMessage) bool {
	return func(doc json.RawMessage) bool {
		return getJSONPath(doc, path) == value
	}
}

func fieldIn(path string, values []string) func(json.RawMessage) bool {
	set := make(map[string]struct{}, len(values))
	for _, v := range values {
		set[strings.TrimSpace(v)] = struct{}{}
	}
	return func(doc json.RawMessage) bool {
		val := getJSONPath(doc, path)
		_, ok := set[val]
		return ok
	}
}

func hasField(field string) func(json.RawMessage) bool {
	return func(doc json.RawMessage) bool {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(doc, &m); err != nil {
			return false
		}
		_, ok := m[field]
		return ok
	}
}

func fieldContains(path, substr string) func(json.RawMessage) bool {
	lower := strings.ToLower(substr)
	return func(doc json.RawMessage) bool {
		val := getJSONPath(doc, path)
		return strings.Contains(strings.ToLower(val), lower)
	}
}

// dateAfterOrEqual builds a "doc.time >= dateFrom" predicate. Both sides are
// compared at millisecond precision, the platform's timestamp resolution, so the
// query value is treated as an instant regardless of how many fractional digits
// it carries (the SDK strips trailing zeros, so "…:05Z" means "…:05.000Z").
func dateAfterOrEqual(raw string) func(json.RawMessage) bool {
	threshold, ok := parseQueryTime(raw)
	if !ok {
		return func(json.RawMessage) bool { return true }
	}
	return func(doc json.RawMessage) bool {
		t, ok := docTime(doc)
		if !ok {
			return true // if we can't parse, include it
		}
		return !t.Truncate(time.Millisecond).Before(threshold)
	}
}

// dateBeforeOrEqual builds a "doc.time <= dateTo" predicate with the same
// millisecond comparison as dateAfterOrEqual.
func dateBeforeOrEqual(raw string) func(json.RawMessage) bool {
	threshold, ok := parseQueryTime(raw)
	if !ok {
		return func(json.RawMessage) bool { return true }
	}
	return func(doc json.RawMessage) bool {
		t, ok := docTime(doc)
		if !ok {
			return true
		}
		return !t.Truncate(time.Millisecond).After(threshold)
	}
}

// fieldTime builds a predicate for a range of a timestamp field: from the query
// value on (from), or up to it. A value or a field which is not a time matches.
func fieldTime(field, raw string, from bool) func(json.RawMessage) bool {
	threshold, ok := parseQueryTime(raw)
	return func(doc json.RawMessage) bool {
		t, found := parseQueryTime(getJSONPath(doc, field))
		if !ok || !found {
			return true
		}
		if from {
			return !t.Before(threshold)
		}
		return !t.After(threshold)
	}
}

// parseQueryTime parses an RFC3339(/Nano) timestamp from a query parameter,
// truncated to the platform's millisecond resolution.
func parseQueryTime(raw string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, false
		}
	}
	return t.Truncate(time.Millisecond), true
}

// docTime returns the document's logical timestamp, preferring the "time" field
// (events/alarms/measurements) and falling back to "creationTime" (operations,
// audit records). The boolean reports whether a timestamp was found.
func docTime(doc json.RawMessage) (time.Time, bool) {
	for _, field := range []string{"time", "creationTime"} {
		val := getJSONPath(doc, field)
		if val == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, val); err == nil {
			return t, true
		}
		if t, err := time.Parse(time.RFC3339, val); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// TimeOrder names the order rules of a time-series entity, as measured on the
// platform (change paging-and-composite-correctness, D1). The platform honors
// revert only for a range query (dateFrom or dateTo set). Without a range, the
// collection comes in its default order and revert has no effect.
type TimeOrder int

const (
	// OrderMeasurement is newest first without a range; in a range query oldest
	// first, and newest first with revert=true.
	OrderMeasurement TimeOrder = iota
	// OrderOperation is oldest first without a range; in a range query oldest
	// first, and newest first with revert=true.
	OrderOperation
	// OrderEvent is newest first without a range; in a range query newest first,
	// and oldest first with revert=true. Audit records use it too: they take
	// revert in a range query.
	OrderEvent
	// OrderAlarm is always newest first (there is no revert option).
	OrderAlarm
)

// OrderTimeItems sorts time-series items the way Cumulocity does for the entity
// (see TimeOrder). Items sharing a timestamp are ordered by numeric id in the
// same direction, giving a stable, deterministic order at page boundaries (real
// Cumulocity tie-breaks on id). Sorts in place; the caller passes a freshly
// built slice.
func OrderTimeItems(r *http.Request, items []json.RawMessage, order TimeOrder) []json.RawMessage {
	q := r.URL.Query()
	ranged := q.Get("dateFrom") != "" || q.Get("dateTo") != ""
	revert := q.Get("revert") == "true"
	var ascending bool
	switch order {
	case OrderMeasurement:
		ascending = ranged && !revert
	case OrderOperation:
		ascending = !ranged || !revert
	case OrderEvent:
		ascending = ranged && revert
	}
	sort.SliceStable(items, func(i, j int) bool {
		ti, _ := docTime(items[i])
		tj, _ := docTime(items[j])
		if !ti.Equal(tj) {
			if ascending {
				return ti.Before(tj)
			}
			return ti.After(tj)
		}
		ii := itemIDNum(items[i])
		ij := itemIDNum(items[j])
		if ascending {
			return ii < ij
		}
		return ii > ij
	})
	return items
}

// itemIDNum returns the document's numeric id, or 0 when absent/non-numeric.
func itemIDNum(doc json.RawMessage) int64 {
	n, _ := strconv.ParseInt(getJSONPath(doc, "id"), 10, 64)
	return n
}

// compareValues compares two scalar query values, numerically when both parse as
// numbers and lexically otherwise (RFC3339 timestamps order correctly either
// way). Returns -1, 0 or 1.
func compareValues(a, b string) int {
	// whole numbers are compared as integers, so that large ones stay exact
	if ai, aerr := strconv.ParseInt(a, 10, 64); aerr == nil {
		if bi, berr := strconv.ParseInt(b, 10, 64); berr == nil {
			return cmp.Compare(ai, bi)
		}
	}
	if af, aerr := strconv.ParseFloat(a, 64); aerr == nil {
		if bf, berr := strconv.ParseFloat(b, 64); berr == nil {
			switch {
			case af < bf:
				return -1
			case af > bf:
				return 1
			default:
				return 0
			}
		}
	}
	return strings.Compare(a, b)
}

// getJSONPath extracts a dotted path value from raw JSON.
// Supports simple paths like "source.id" (max depth 3).
func getJSONPath(doc json.RawMessage, path string) string {
	switch v := getJSONValue(doc, path).(type) {
	case nil:
		return ""
	case string:
		return v
	case json.Number:
		return numberText(v)
	default:
		b, _ := json.Marshal(v)
		return strings.Trim(string(b), `"`)
	}
}

// getJSONValue returns the value at a dotted path, with numbers as json.Number,
// or nil when there is none.
func getJSONValue(doc json.RawMessage, path string) any {
	var current any
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	if err := dec.Decode(&current); err != nil {
		return nil
	}
	for _, part := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current = m[part]
	}
	return current
}

// numberText writes whole numbers as plain digits (1.0 and 1e3 are 1 and 1000).
// An integer literal is returned as is, so that large ones keep all digits.
func numberText(n json.Number) string {
	if !strings.ContainsAny(n.String(), ".eE") {
		return n.String()
	}
	f, err := n.Float64()
	if err != nil {
		return n.String()
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	b, _ := json.Marshal(f)
	return string(b)
}
