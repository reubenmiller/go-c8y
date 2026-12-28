package model

import (
	"fmt"
	"strings"
)

// InventoryQuery builds the query of an inventory list: the filter parts, the
// order and whether the result is inverted. Use the Add methods and give it to
// the Query option of a list.
type InventoryQuery struct {
	Filter  []string
	OrderBy []string
	Invert  bool
}

// NewInventoryQuery returns an empty query.
func NewInventoryQuery() *InventoryQuery {
	return &InventoryQuery{}
}

// AddOrderBy appends a key to the order of the query. An empty key is skipped.
func (b *InventoryQuery) AddOrderBy(key string) *InventoryQuery {
	if key != "" {
		b.OrderBy = append(b.OrderBy, key)
	}
	return b
}

// InventoryQueryCondition is one condition of a query. A condition which is
// not enabled is left out.
type InventoryQueryCondition interface {
	Enabled() bool
	String() string
}

// FilterHasFragment returns the condition has(name), enabled when enable is
// true.
func FilterHasFragment(name string, enable bool) FilterCondition {
	return FilterCondition{
		Format:  "has(%s)",
		Value:   name,
		Disable: !enable,
	}
}

// FilterCondition is a condition built from a format and a value. A condition
// is not enabled when it is disabled or its value is empty.
type FilterCondition struct {
	Format  string
	Value   any
	Disable bool
}

// String returns the condition with the value formatted in.
func (c FilterCondition) String() string {
	if c.Format == "" {
		return fmt.Sprintf("%s", c.Value)
	}
	return fmt.Sprintf(c.Format, c.Value)
}

// Enabled reports whether the condition is part of the query: it has a value
// and is not disabled.
func (c FilterCondition) Enabled() bool {
	return !c.IsEmpty() && !c.Disable
}

// IsEmpty reports whether the value of the condition is empty.
func (c FilterCondition) IsEmpty() bool {
	return fmt.Sprintf("%v", c.Value) == ""
}

// AddFilterPart appends parts of the filter as they are. An empty part is
// skipped.
func (b *InventoryQuery) AddFilterPart(parts ...string) *InventoryQuery {
	for _, v := range parts {
		if v != "" {
			b.Filter = append(b.Filter, v)
		}
	}
	return b
}

// HasFragment appends the has(fragment) filter. An empty name is skipped.
func (b *InventoryQuery) HasFragment(v string) *InventoryQuery {
	if v != "" {
		b.AddFilter(FilterHasFragment(v, true))
	}
	return b
}

// AddFilterEqStr appends the filter "(key eq value)", see AddFilterOp.
func (b *InventoryQuery) AddFilterEqStr(k string, v any) *InventoryQuery {
	return b.AddFilterOp(k, "eq", v)
}

// EscapeFilterValue returns the text of a value inside the single quotes of a
// query. The platform wants a quote written twice, and answers 422 otherwise.
// Every other character stays as it is, also a backslash. The "*" is a wildcard
// and has no escape.
func EscapeFilterValue(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

// AddFilterOp appends a "(key <op> 'value')" comparison filter, where op is a
// Cumulocity query operator such as eq, ne, le, lt, ge, gt. String values are
// quoted (see [EscapeFilterValue]); other types are rendered unquoted. Empty
// values are skipped.
func (b *InventoryQuery) AddFilterOp(key, op string, v any) *InventoryQuery {
	switch value := v.(type) {
	case string:
		if value != "" {
			b.Filter = append(b.Filter, fmt.Sprintf("(%s %s '%s')", key, op, EscapeFilterValue(value)))
		}
	default:
		strValue := fmt.Sprintf("%v", value)
		if strValue != "" {
			b.Filter = append(b.Filter, fmt.Sprintf("(%s %s %v)", key, op, strValue))
		}
	}
	return b
}

// AddFilter appends the conditions which are enabled.
func (b *InventoryQuery) AddFilter(conditions ...InventoryQueryCondition) *InventoryQuery {
	for _, cond := range conditions {
		if cond.Enabled() {
			b.Filter = append(b.Filter, cond.String())
		}
	}
	return b
}

// ByGroupID appends the bygroupid(id) filter. An empty id is skipped.
func (b *InventoryQuery) ByGroupID(k string) *InventoryQuery {
	if k != "" {
		b.Filter = append(b.Filter, fmt.Sprintf("bygroupid(%s)", k))
	}
	return b
}

// WithIDCursor rewrites an inventory query so it pages by an ascending _id
// keyset: it ANDs "_id gt '<afterID>'" into the existing filter and forces
// "$orderby=_id asc". An empty afterID is treated as "0" (the start). This is
// the v2 port of the go-c8y-cli v1 managed-object pagination optimisation.
//
//	// not Go
//	WithIDCursor("", "0")                       => $filter=(_id gt '0') $orderby=_id asc
//	WithIDCursor("$filter=(type eq 'x')", "42") => $filter=(_id gt '42' and (type eq 'x')) $orderby=_id asc
func WithIDCursor(query, afterID string) string {
	if afterID == "" {
		afterID = "0"
	}
	cursor := fmt.Sprintf("_id gt '%s'", afterID)

	body := extractFilterBody(query)
	var filter string
	switch {
	case body == "":
		filter = fmt.Sprintf("(%s)", cursor)
	case strings.HasPrefix(body, "(") && strings.HasSuffix(body, ")"):
		filter = fmt.Sprintf("(%s and %s)", cursor, body)
	default:
		filter = fmt.Sprintf("(%s and (%s))", cursor, body)
	}
	return fmt.Sprintf("$filter=%s $orderby=_id asc", filter)
}

// AndFilter ANDs the filter parts into an inventory query and keeps the
// "$orderby" of the query:
//
//	// not Go
//	AndFilter("", "(type eq 'x')")                          => $filter=(type eq 'x')
//	AndFilter("$filter=has(a) $orderby=name", "has(b)")     => $filter=(has(a)) and has(b) $orderby=name
//
// With no parts the query is returned unchanged.
func AndFilter(query string, parts ...string) string {
	var extra []string
	for _, p := range parts {
		if p != "" {
			extra = append(extra, p)
		}
	}
	if len(extra) == 0 {
		return query
	}
	filter := strings.Join(extra, " and ")
	if body := extractFilterBody(query); body != "" {
		filter = fmt.Sprintf("(%s) and %s", body, filter)
	}
	out := "$filter=" + filter
	if i := strings.Index(query, "$orderby="); i >= 0 {
		out += " " + strings.TrimSpace(query[i:])
	}
	return out
}

// QueryHasConflictingOrder reports whether the query carries an explicit
// $orderby that is not _id-based. Such an order is incompatible with the _id
// keyset (which forces "$orderby=_id asc"): Auto falls back to offset to
// preserve it, and an explicit id-keyset request is rejected.
func QueryHasConflictingOrder(query string) bool {
	i := strings.Index(query, "$orderby=")
	if i < 0 {
		return false
	}
	clause := strings.ToLower(strings.TrimSpace(query[i+len("$orderby="):]))
	return clause != "" && clause != "_id" && clause != "_id asc"
}

// extractFilterBody returns the filter expression from an inventory query,
// stripping the "$filter=" prefix and any "$orderby=" suffix. A bare expression
// (no "$filter=") is returned as-is; an orderby-only query yields "".
func extractFilterBody(query string) string {
	q := strings.TrimSpace(query)
	if q == "" {
		return ""
	}
	if i := strings.Index(q, "$filter="); i >= 0 {
		rest := q[i+len("$filter="):]
		if j := strings.Index(rest, "$orderby="); j >= 0 {
			rest = rest[:j]
		}
		return strings.TrimSpace(rest)
	}
	if strings.HasPrefix(q, "$orderby=") {
		return ""
	}
	return q
}

// Build renders the query as "$filter=<parts joined by ' and '> $orderby=<order>",
// matching the go-c8y-cli v1 query format (pkg/c8yquery): the joined filter is
// NOT wrapped in an outer pair of parentheses (each comparison part already
// carries its own parens where needed, e.g. "(name eq 'x')"), and "$filter=" is
// always emitted — even with no filter parts — so an order-only query is
// "$filter= $orderby=...". An inverted query negates the whole filter as
// "not(<parts>)".
func (b *InventoryQuery) Build() string {
	// No filter parts and no ordering means no query at all (e.g. a plain
	// childAdditions list), so emit an empty string rather than a bare
	// "$filter=" that would add a spurious query parameter.
	if len(b.Filter) == 0 && len(b.OrderBy) == 0 {
		return ""
	}
	q := &strings.Builder{}
	q.Write([]byte("$filter="))
	switch {
	case b.Invert && len(b.Filter) > 0:
		q.Write([]byte("not("))
		q.WriteString(strings.Join(b.Filter, " and "))
		q.Write([]byte(")"))
	default:
		q.WriteString(strings.Join(b.Filter, " and "))
	}
	if len(b.OrderBy) > 0 {
		q.Write([]byte(" $orderby="))
		q.WriteString(strings.Join(b.OrderBy, ","))
	}
	return q.String()
}
