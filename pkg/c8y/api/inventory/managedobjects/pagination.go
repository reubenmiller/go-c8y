package managedobjects

import (
	"context"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// ListAllByCursor returns the iterator of a ListAll of an inventory-style
// service (managed objects, devices, agents, device groups, device profiles,
// smart groups). It picks the strategy with [ResolveListStrategy] from kind,
// query and opt (the list options of the service), and calls list for every
// page with the paging of the page and the query to send: query itself, or
// with the _id cursor of the keyset. With PaginationOptions.Concurrency > 1
// the offset pages are fetched in parallel, so list is called from several
// goroutines: it copies the options of the service for each page instead of
// changing a shared value.
func ListAllByCursor(
	ctx context.Context,
	opt any,
	kind pagination.StrategyKind,
	query string,
	paging pagination.PaginationOptions,
	list func(paging pagination.PaginationOptions, query string) op.Result[jsonmodels.ManagedObject],
) *pagination.Iterator[jsonmodels.ManagedObject] {
	strategy, err := ResolveListStrategy(kind, query, opt)
	if err != nil {
		return pagination.NewErrorIterator[jsonmodels.ManagedObject](err)
	}
	return pagination.PaginateWith(
		ctx,
		pagination.PageRequest{PaginationOptions: paging},
		strategy,
		func(req pagination.PageRequest) op.Result[jsonmodels.ManagedObject] {
			q := query
			if req.AfterID != "" {
				q = model.WithIDCursor(query, req.AfterID)
			}
			return list(req.PaginationOptions, q)
		},
		jsonmodels.NewManagedObject,
	)
}

// ResolveListStrategy picks the pagination strategy for an inventory-style list
// (managed objects, devices, device groups — all backed by /inventory/managedObjects).
//
//   - Auto (default): the _id keyset, unless the caller supplied a non-_id
//     $orderby or a plain filter parameter which the query cannot carry, in
//     which case offset is used.
//   - id: the _id keyset; an error if a conflicting $orderby or a plain filter
//     parameter is present.
//   - offset: classic currentPage paging.
//   - time: rejected — time keyset does not apply to inventory.
//
// query is the entity's raw Cumulocity query (its Query / q field), inspected
// for a conflicting $orderby. opts is the entity's list options, inspected for
// plain filter parameters (type, fragmentType, owner, ...): the platform ignores
// those when a query is sent, so the keyset cursor (which is a query) would
// silently drop them. With a non-empty query the lists fold type, fragmentType
// and owner into it, so those do not count; the device query (q) counts only
// when it is not query itself.
func ResolveListStrategy(kind pagination.StrategyKind, query string, opts any) (pagination.Strategy, error) {
	conflict := model.QueryHasConflictingOrder(query)
	filtered := hasPlainFilters(query, opts)
	switch kind {
	case pagination.StrategyOffset:
		return pagination.OffsetStrategy{}, nil
	case pagination.StrategyIDKeyset:
		if conflict {
			return nil, fmt.Errorf("pagination strategy %q cannot honour a custom $orderby; use %q instead", kind, pagination.StrategyOffset)
		}
		if filtered {
			return nil, fmt.Errorf("pagination strategy %q cannot be combined with plain filter parameters (type, fragmentType, owner, ...); use a query or %q instead", kind, pagination.StrategyOffset)
		}
		return pagination.IDKeysetStrategy{}, nil
	case pagination.StrategyTimeKeyset:
		return nil, fmt.Errorf("pagination strategy %q does not apply to inventory; use %q or %q", kind, pagination.StrategyIDKeyset, pagination.StrategyOffset)
	case pagination.StrategyAuto, "":
		if conflict || filtered {
			return pagination.OffsetStrategy{}, nil
		}
		return pagination.IDKeysetStrategy{}, nil
	default:
		return nil, fmt.Errorf("unknown pagination strategy %q", kind)
	}
}

// plainFilterParams are the inventory list parameters the platform ignores once
// a query is present. The device query (q) is included: it is a separate query
// language, unless it is the query which the keyset wraps (see hasPlainFilters).
var plainFilterParams = []string{
	"type", "fragmentType", "text", "owner", "onlyRoots",
	"childAdditionId", "childAssetId", "childDeviceId", "ids", "q",
}

// foldedFilterParams are the plain filters which every inventory list folds
// into its query when it has one (see ListOptions.withQueryFilters), so the
// keyset query keeps them.
var foldedFilterParams = map[string]bool{"type": true, "fragmentType": true, "owner": true}

// hasPlainFilters reports whether the list options encode a plain filter
// parameter which the _id keyset would drop. With a query, type, fragmentType
// and owner are folded into it, and a "q" with the same text is the query
// itself (the device lists send it as q, with no "query" parameter): the
// keyset wraps both. A q next to a "query" parameter is not wrapped, so it
// counts. Without a query every plain parameter counts.
func hasPlainFilters(query string, opts any) bool {
	if opts == nil {
		return false
	}
	params := httpcore.QueryParameters(opts)
	for _, name := range plainFilterParams {
		v := params.Get(name)
		if v == "" {
			continue
		}
		if query != "" && (foldedFilterParams[name] || (name == "q" && v == query && params.Get("query") == "")) {
			continue
		}
		return true
	}
	return false
}
