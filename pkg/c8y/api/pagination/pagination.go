package pagination

import (
	"strings"
)

// PageSize is a number of items per page. See DefaultPageSize.
type PageSize int

// DefaultPageSize is the page size which IsZero treats as not set (5), the
// default of the platform.
const DefaultPageSize PageSize = 5

// IsZero reports whether the page size is not set: it is below 1, or it is the
// DefaultPageSize.
func (p PageSize) IsZero() bool {
	return p < PageSize(1) || p == PageSize(DefaultPageSize)
}

// PaginationOptions is the cumulocity pagination options
type PaginationOptions struct {
	// Pagesize of results to return in one request
	PageSize int `url:"pageSize,omitempty,omitzero" json:"pageSize,omitempty,omitzero"`

	// Include total pages included in the pagination at the given page size
	WithTotalPages bool `url:"withTotalPages,omitempty"`

	// Include count of elements in the statistics response. Only supported >= 10.13
	WithTotalElements bool `url:"withTotalElements,omitempty"`

	// Defines the slice of data to be returned, starting with 1. By default, the first page is returned.
	CurrentPage int `url:"currentPage,omitempty,omitzero"`

	// Limit to the maximum number of items when doing client side paging
	MaxItems int64 `url:"-"`

	// Strategy selects how the collection is walked. Zero value (Auto) lets the
	// entity pick its optimum. Client-side only; never sent to the server.
	Strategy StrategyKind `url:"-" json:"-"`

	// Concurrency is the maximum number of pages fetched in parallel. 0 or 1 is
	// sequential. Values >1 fan out only for strategies whose pages are
	// independent (offset); keyset strategies ignore it. Client-side only.
	Concurrency int `url:"-" json:"-"`

	// ReadAhead controls page prefetch depth: 0 uses the strategy default, a
	// negative value disables it, a positive value sets an explicit depth.
	// Client-side only.
	ReadAhead int `url:"-" json:"-"`

	// FullWalk marks a request that walks every page (the CLI's --includeAll). It
	// only affects the dry-run report: a full walk shows the strategy's decorated
	// first request (e.g. the id-keyset seed "_id gt '0' $orderby=_id asc")
	// instead of the pristine base, because that is the request the walk actually
	// issues first. A normal single-page list keeps the pristine base. Client-side
	// only; never sent to the server.
	FullWalk bool `url:"-" json:"-"`

	// SinglePage fetches exactly the page the caller asked for, with the
	// request unchanged: no strategy decoration (the id keyset cursor, the
	// forced currentPage=1) and no further pages. The caller's CurrentPage and
	// query are sent as given, so the request is the plain list request of the
	// non-paginating List method. Use it for a command that returns one page.
	// Client-side only; never sent to the server.
	SinglePage bool `url:"-" json:"-"`
}

// IsZero reports whether no page size is set: PageSize is not positive, or it is
// 5.
func (o PaginationOptions) IsZero() bool {
	return o.PageSize <= 0 || o.PageSize == 5 // Define zero as any non-positive value
}

// GetMaxItems returns MaxItems, the limit of the items to read when paging on
// the client (0 is no limit).
func (o PaginationOptions) GetMaxItems() int64 {
	return o.MaxItems
}

// OptimalPageSize calculates the optimal page size based on MaxItems
// Returns the smaller of: MaxItems (if set), current PageSize (if set), or 2000 (max allowed)
func (o PaginationOptions) OptimalPageSize() int {
	const maxAllowed = 2000

	// If PageSize is already set, respect it but cap at max
	if o.PageSize > 0 {
		if o.PageSize > maxAllowed {
			return maxAllowed
		}
		return o.PageSize
	}

	// If MaxItems is set and less than max, use it as PageSize
	if o.MaxItems > 0 && o.MaxItems < maxAllowed {
		return int(o.MaxItems)
	}

	// Default to max allowed
	return maxAllowed
}

// SetCurrentPage sets the current page to return
func (o PaginationOptions) SetCurrentPage(v int) *PaginationOptions {
	o.CurrentPage = v
	return &o
}

// SetPageSize returns a copy of the options with PageSize set to v.
func (o PaginationOptions) SetPageSize(v int) *PaginationOptions {
	o.PageSize = v
	return &o
}

// NewPaginationOptions returns a pagination options object with a specified pagesize and WithTotalPages set to false
func NewPaginationOptions(pageSize int) PaginationOptions {
	return PaginationOptions{
		PageSize: pageSize,
	}
}

func trimHost(v string) string {
	i := strings.Index(v, "://") + 3
	for i < len(v) {
		if v[i] == '/' {
			break
		}
		i++
	}
	return v[i:]
}
