// Package namelookup holds the strict name lookup shared by the services: the
// page size of a "name:" or "query:" lookup and the check for a second match.
package namelookup

import (
	"context"
	"iter"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// PageSize returns the page size of a "name:" or "query:" lookup: 2 in the
// strict mode, so a second match is seen in the same request, and 1 in the
// first-match mode. def is the mode of the client.
func PageSize(ctx context.Context, def types.NameLookup) int {
	if contexthelpers.NameLookup(ctx, def) == types.NameLookupFirstMatch {
		return 1
	}
	return 2
}

// First returns the id of the first of the items of a lookup page, and the
// ambiguity error of resource and reference when the page holds a second item.
// It returns "" and no error when the page is empty. A page of one item (the
// first-match mode) is never ambiguous.
func First(resource, reference string, items iter.Seq[jsondoc.JSONDoc]) (string, error) {
	var ids []string
	for item := range items {
		ids = append(ids, item.Get("id").String())
		if len(ids) == 2 {
			return "", core.NewAmbiguousError(resource, reference, ids, "")
		}
	}
	if len(ids) == 0 {
		return "", nil
	}
	return ids[0], nil
}
