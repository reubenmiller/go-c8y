// Package inventoryfold keeps the inventory list filters that the platform
// drops when a query parameter ("q" or "query") is sent with them. The live
// matrix test TestLive_InventoryQueryMatrix measures every filter of GET
// /inventory/managedObjects with q and with query, each with a control request
// without a query, and each filter is handled one way:
//
//   - type, fragmentType and owner are ignored with a query and the query
//     language can express them: Fold turns them into conditions.
//   - ids, childDeviceId, childAdditionId and childAssetId are ignored with a
//     query and have no query-language condition (the reference paths of the
//     child objects match nothing): Reject fails the call before the request.
//   - text and onlyRoots are applied together with a query: they are sent as
//     they are, and this package does not see them.
package inventoryfold

import (
	"fmt"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
)

// Filters are the list filters that the inventory query language can express.
type Filters struct {
	Type         string
	FragmentType string
	Owner        string
}

// Any reports whether a filter is set.
func (f Filters) Any() bool {
	return f.Type != "" || f.FragmentType != "" || f.Owner != ""
}

// Fold returns the query with the filters as conditions that all have to
// match: "(type eq 'x') and has(f) and (owner eq 'u')". With no filter set the
// query is returned unchanged.
func Fold(query string, f Filters) string {
	if !f.Any() {
		return query
	}
	q := model.NewInventoryQuery().
		AddFilterEqStr("type", f.Type).
		HasFragment(f.FragmentType).
		AddFilterEqStr("owner", f.Owner)
	return model.AndFilter(query, q.Filter...)
}

// FoldTypeAndFragmentType folds typ and fragment into query when a query is
// set, and returns the query and the two filters to send: the filters are empty
// then, because the platform ignores them as separate parameters. Without a
// query nothing changes.
func FoldTypeAndFragmentType(query, typ, fragment string) (q, t, f string) {
	if query == "" {
		return query, typ, fragment
	}
	return Fold(query, Filters{Type: typ, FragmentType: fragment}), "", ""
}

// Unsupported is a list filter that the platform ignores with a query and that
// the query language cannot express.
type Unsupported struct {
	Field string // the Go field name of the option, e.g. "IDs"
	Set   bool
}

// Reject returns an error that names the first set filter and the query field
// it was combined with, or nil when none is set. The caller returns it as a
// failed result before any request is made.
func Reject(queryField string, filters ...Unsupported) error {
	var set []string
	for _, f := range filters {
		if f.Set {
			set = append(set, f.Field)
		}
	}
	if len(set) == 0 {
		return nil
	}
	return fmt.Errorf("%s cannot be combined with %s: the platform ignores it when a query is sent", strings.Join(set, " and "), queryField)
}
