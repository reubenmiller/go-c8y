package pagination

import (
	"context"
	"iter"

	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// JSONDocument represents any type that can provide iteration over JSON documents
// This is satisfied by all jsonmodels types (Alarm, Operation, Event, etc.)
type JSONDocument interface {
	Iter() iter.Seq[jsondoc.JSONDoc]
}

// Iterator provides iteration over paginated results of type T
// The iterator is fully lazy - no API calls are made until Items() is called.
// Call Preview() to fetch metadata (totalCount, totalPages) before iteration,
// which allows inspection and confirmation workflows.
//
// Error handling: Items() returns iter.Seq2[T, error]. Always check the error
// value in the loop — errors mid-iteration (e.g. a failed page fetch) will be
// yielded as the second value and must be handled explicitly:
//
//	for item, err := range iter.Items() {
//		if err != nil {
//			// handle or break
//		}
//		// use item
//	}
//
// Seq() yields only the items and stops at the first error; check Err() after
// the loop. Collect() reads all items into a slice.
type Iterator[T any] struct {
	items       iter.Seq2[T, error]
	pages       iter.Seq2[jsondoc.JSONDoc, error]
	err         error
	totals      totals
	previewDone bool
	previewFunc func() error // Closure to perform preview call
}

// Items returns an iterator that yields each item together with any error
// encountered while fetching that page. Always check the error value:
//
//	for item, err := range it.Items() {
//		if err != nil { return err }
//	}
func (it *Iterator[T]) Items() iter.Seq2[T, error] {
	return it.items
}

// Seq returns an iterator that yields only the items, for libraries which
// expect an iter.Seq[T]. It stops at the first error and records it: check
// Err() after the loop, otherwise a failed page looks like a short list.
//
//	for item := range it.Seq() {
//		// use item
//	}
//	if err := it.Err(); err != nil {
//		// the walk stopped early
//	}
//
// Use Items() to get the error in the loop, or Collect() to read everything.
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (it *Iterator[T]) Seq() iter.Seq[T] {
	return func(yield func(T) bool) {
		for item, err := range it.items {
			if err != nil {
				if it.err == nil {
					it.err = err
				}
				return
			}
			if !yield(item) {
				return
			}
		}
	}
}

// Collect reads the iterator until its end or its first error and returns the
// items read, together with that error. The items read before an error are
// returned too, so a caller can keep a partial walk. It records the error for
// Err().
//
//	items, err := client.Alarms.ListAll(ctx, opts).Collect()
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (it *Iterator[T]) Collect() ([]T, error) {
	var out []T
	for item, err := range it.items {
		if err != nil {
			if it.err == nil {
				it.err = err
			}
			return out, err
		}
		out = append(out, item)
	}
	return out, nil
}

// Pages returns an iterator that yields each page's full response envelope
// (the un-plucked collection wrapper: items array, statistics and paging
// links) exactly as received from the server. Use it for raw output where the
// whole document — not the extracted items — is wanted. Pagination follows the
// same rules as Items() (page size, MaxItems, total-page limits), so a plain
// query yields one page and an unbounded one yields every page. Like Items(),
// always check the error value:
//
//	for doc, err := range it.Pages() {
//		if err != nil { return err }
//	}
//
// Pages and Items are independent views over the same query — range over one
// or the other, not both. Returns an empty sequence for iterators created via
// NewIterator (which have no underlying page envelopes).
//
// Not inlined, see pkg/c8y/internal/compilecost.
//
//go:noinline
func (it *Iterator[T]) Pages() iter.Seq2[jsondoc.JSONDoc, error] {
	if it.pages == nil {
		return func(yield func(jsondoc.JSONDoc, error) bool) {}
	}
	return it.pages
}

// Err returns the first error of the walk: a failed page, or the error of the
// source of an iterator from NewIterator. It is nil until the iterator has been
// read up to that error. Items() and Pages() also yield the error, as their
// second value, and stop; Seq() yields only the items, so for Seq() this is the
// only place to find out why the walk ended. Check Err after the loop.
func (it *Iterator[T]) Err() error {
	return it.err
}

// totals are the collection totals an iterator learned from a page. A total is
// known only when the server sent it, so each value has its own flag.
type totals struct {
	count, pages       int64
	hasCount, hasPages bool
}

// totalsOf reads the totals from the metadata of a page. It is not generic, so
// it is compiled once.
func totalsOf(meta op.Meta) totals {
	var t totals
	t.count, t.hasCount = meta["totalElements"].(int64)
	t.pages, t.hasPages = meta["totalPages"].(int64)
	return t
}

// TotalCount returns the total number of items of the collection and true.
// It returns 0 and false until Preview or the first page populated it, and
// when the server did not send the total (for example an iterator from
// NewIterator). Preview asks the server for the total.
func (it *Iterator[T]) TotalCount() (int64, bool) {
	return it.totals.count, it.totals.hasCount
}

// TotalPages returns the total number of pages for the page size and true.
// It returns 0 and false until Preview or the first page populated it, and
// when the server did not send the total. Preview asks the server for the
// total.
func (it *Iterator[T]) TotalPages() (int64, bool) {
	return it.totals.pages, it.totals.hasPages
}

// Preview performs a lightweight API call (pageSize=1, withTotalElements=true)
// to fetch metadata about the collection without retrieving all items.
// This allows inspection of TotalCount() and TotalPages() before committing to full iteration.
// Returns any error encountered. Safe to call multiple times (only executes once).
func (it *Iterator[T]) Preview() error {
	if it.previewDone {
		return it.err
	}
	if it.previewFunc != nil {
		return it.previewFunc()
	}
	return nil
}

// NewIterator wraps a pre-built iter.Seq2 in an Iterator.
// TotalCount and TotalPages will return false (not applicable for non-paginated sources).
// The first error items yields is available from Err().
func NewIterator[T any](items iter.Seq2[T, error]) *Iterator[T] {
	it := &Iterator[T]{}
	it.items = func(yield func(T, error) bool) {
		for item, err := range items {
			if err != nil && it.err == nil {
				it.err = err
			}
			if !yield(item, err) {
				return
			}
		}
	}
	return it
}

// NewErrorIterator returns an iterator that yields a single error and nothing
// else. Used to surface up-front failures (e.g. an inapplicable pagination
// strategy) through the normal Items()/Pages()/Err() interface.
func NewErrorIterator[T any](err error) *Iterator[T] {
	return &Iterator[T]{
		items: func(yield func(T, error) bool) { yield(*new(T), err) },
		pages: func(yield func(jsondoc.JSONDoc, error) bool) { yield(jsondoc.Empty(), err) },
		err:   err,
	}
}

// Paginate creates an iterator using classic offset pagination. It is a thin
// wrapper over PaginateWith with OffsetStrategy, kept for the many callers that
// don't need a keyset strategy.
//
// paginationOpts: pagination options (passed by value - will not modify caller's copy)
// fetch: function to fetch a page (returns Result with collection)
// constructor: function to construct a T from JSON bytes
func Paginate[T any, D JSONDocument](
	ctx context.Context,
	paginationOpts PaginationOptions,
	fetch func(opts PaginationOptions) op.Result[D],
	constructor func([]byte) T,
) *Iterator[T] {
	return PaginateWith(
		ctx,
		PageRequest{PaginationOptions: paginationOpts},
		OffsetStrategy{},
		func(req PageRequest) op.Result[D] { return fetch(req.PaginationOptions) },
		constructor,
	)
}

// PaginateWith creates an iterator driven by the given Strategy. The iterator is
// fully lazy — no API calls happen until Items() or Pages() is ranged. The
// strategy decides the first request, how to advance (or stop), and which items
// to emit (boundary dedup); the fetch closure applies the request — including
// any keyset cursor in PageRequest — to the entity's own options.
//
// base: the starting request (pagination options + any cursor seed)
// strategy: drives the page walk (OffsetStrategy reproduces classic paging)
// fetch: function to fetch one page for a PageRequest
// constructor: function to construct a T from JSON bytes
func PaginateWith[T any, D JSONDocument](
	ctx context.Context,
	base PageRequest,
	strategy Strategy,
	fetch func(req PageRequest) op.Result[D],
	constructor func([]byte) T,
) *Iterator[T] {
	if base.SinglePage {
		strategy = SinglePageStrategy{}
	}

	iterator := &Iterator[T]{}

	captureMeta := func(result op.Result[D]) {
		if iterator.previewDone {
			return
		}
		iterator.previewDone = true
		iterator.totals = totalsOf(result.Meta)
	}

	// Create preview function closure
	iterator.previewFunc = func() error {
		if iterator.previewDone {
			return iterator.err
		}

		previewReq := base
		previewReq.PageSize = 1
		previewReq.CurrentPage = 1
		previewReq.WithTotalPages = true
		previewReq.WithTotalElements = true

		result := fetch(previewReq)
		iterator.previewDone = true

		if result.Err != nil {
			iterator.err = result.Err
			return iterator.err
		}

		iterator.totals = totalsOf(result.Meta)

		return nil
	}

	// The caller's request before pagination normalises it: a dry run renders
	// this logical request (the one the user built), not the pagination engine's
	// decorated first page. Capturing it before OptimalPageSize / strategy.First /
	// withMeta keeps the dry-run/pipeline output free of the keyset seed cursor,
	// forced totals, currentPage and the pageSize default — matching the historical
	// (pre-streaming) behaviour the CLI's dry-run tests assert.
	dryRunBase := base

	// A full walk (--includeAll) issues the strategy's decorated first request,
	// not the pristine base: show that in the dry run (e.g. the id-keyset seed
	// "_id gt '0' $orderby=_id asc"). Adopt only the strategy's keyset cursor —
	// keep the user's logical pageSize/currentPage and never force the
	// preview-only total counts, so the dry-run report matches the real first
	// request a single page of the walk would send.
	dryRunReq := dryRunBase
	if base.FullWalk {
		dryRunReq = strategy.First(dryRunBase)
		dryRunReq.CurrentPage = dryRunBase.CurrentPage
		dryRunReq.WithTotalPages = dryRunBase.WithTotalPages
		dryRunReq.WithTotalElements = dryRunBase.WithTotalElements
	}

	// Set optimal page size once
	base.PageSize = base.OptimalPageSize()
	maxItems := base.GetMaxItems()
	readAhead := resolveReadAhead(base.PaginationOptions, strategy)
	pageLimit := pageCap(maxItems, base.PageSize)
	if _, ok := strategy.(TimeKeysetStrategy); ok {
		// The time cursor is inclusive: each page after the first starts with the
		// items of the boundary timestamp, which are dropped as duplicates. A page
		// is then not a page of new items, so the number of pages does not say
		// when MaxItems items were read. The item cap stops the walk instead.
		pageLimit = 0
	}

	iterator.items = func(yield func(T, error) bool) {
		if ctxhelpers.IsDryRun(ctx) && !ctxhelpers.IsMockResponses(ctx) {
			// fetch reports the prepared request to the dry-run handler and returns
			// an empty 204; surface only a preparation error (e.g. a failed id
			// resolution), never a document. With mock responses the walk runs as
			// normal so the mock data is still emitted.
			if result := fetch(dryRunReq); result.Err != nil {
				iterator.err = result.Err
				yield(*new(T), result.Err)
			}
			return
		}
		count := int64(0)
		walkPages(ctx, base, strategy, fetch, readAhead, pageLimit,
			func(req PageRequest, result op.Result[D]) bool {
				if result.Err != nil {
					iterator.err = result.Err
					yield(*new(T), result.Err) // surface the error to the consumer
					return false
				}
				captureMeta(result)
				for doc := range result.Data.Iter() {
					if !strategy.Accept(req, doc) {
						continue // boundary duplicate dropped by the strategy
					}
					if maxItems > 0 && count >= maxItems {
						return false
					}
					if !yield(constructor(doc.Bytes()), nil) {
						return false
					}
					count++
				}
				// MaxItems items are read: no further page is requested
				return maxItems <= 0 || count < maxItems
			})
	}

	// pages mirrors items but yields each page's full response envelope instead
	// of the extracted items. MaxItems is honoured at page granularity (stop
	// after the page that reaches the cap). Raw pages are always walked
	// sequentially (no boundary dedup is applied to whole envelopes).
	iterator.pages = func(yield func(jsondoc.JSONDoc, error) bool) {
		if ctxhelpers.IsDryRun(ctx) && !ctxhelpers.IsMockResponses(ctx) {
			// As for items: report the logical request, return no envelope.
			if result := fetch(dryRunReq); result.Err != nil {
				iterator.err = result.Err
				yield(jsondoc.Empty(), result.Err)
			}
			return
		}
		count := int64(0)
		walkPages(ctx, base, strategy, fetch, readAhead, pageLimit,
			func(req PageRequest, result op.Result[D]) bool {
				if result.Err != nil {
					iterator.err = result.Err
					yield(jsondoc.Empty(), result.Err)
					return false
				}
				captureMeta(result)

				// Emit the whole page envelope as received. A zero-result query
				// still has a body ({"managedObjects":[],...}) and is emitted;
				// only a truly empty body (e.g. the 204 a dry-run short-circuit
				// returns) is skipped so it produces no stray document.
				if len(result.Response) > 0 {
					if !yield(jsondoc.New(result.Response), nil) {
						return false
					}
				}

				pageItems := countDocs(result)
				count += int64(pageItems)
				if pageItems == 0 {
					return false
				}
				if maxItems > 0 && count >= maxItems {
					return false
				}
				return true
			})
	}

	return iterator
}
