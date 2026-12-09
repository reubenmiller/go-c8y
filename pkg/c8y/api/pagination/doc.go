// Package pagination provides client side pagination. ListAll methods return
// an Iterator which fetches pages on demand, with the page size, a maximum
// number of items, the paging strategy (offset, or time or id keyset) and
// parallel page fetches set through PaginationOptions.
//
// Reach it through the ListAll method of a service, for example
// client.Alarms.ListAll. Every ListAll method returns *Iterator[T] itself;
// no package declares an alias of the type, so these are the methods of every
// iterator:
//
//   - Items yields each item with the error of a failed page request (the
//     iteration stops after an error).
//   - Seq yields the items only (an iter.Seq[T]). It stops at the first
//     error and records it: check Err after the loop.
//   - Collect reads the items into a slice and returns the items read before
//     the first error together with that error.
//   - Pages yields each page as a jsondoc.JSONDoc.
//   - Documents yields each item as a jsondoc.JSONDoc.
//   - Err returns the first error of the walk (a failed page, or a failed
//     setup), also for an iterator from NewIterator.
//   - Preview makes a single small request to fill TotalCount and TotalPages
//     before the full iteration.
//   - TotalCount and TotalPages return the totals reported by the server and
//     true, or 0 and false when they are not known.
//   - Map and As convert each item to another type.
//
// A List method returns one page as an op.Result: its Data is the page as a
// JSON array, not an item, so Data.ID() is empty. Read the page with Items()
// or Collect() of the result, and use ListAll to read every page.
//
// Page size: a ListAll without PageSize asks for 2,000 items per page, the
// most the platform allows (a PageSize above 2,000 is lowered to it, and a
// MaxItems below 2,000 is used as the page size). Set PageSize to ask for
// smaller pages.
//
// Date filters: DateFrom and DateTo are inclusive on the platform. They are
// sent as RFC 3339 timestamps with the offset of the time.Time kept, so a time
// in another zone is not moved. The time keyset strategy relies on the
// inclusive bounds: it asks for the next page from the time of the last item
// and drops the items it has seen.
//
// Example, with a client and ctx in scope:
//
//	opts := managedobjects.ListOptions{
//		PaginationOptions: pagination.PaginationOptions{PageSize: 100, MaxItems: 1000},
//	}
//	it := client.ManagedObjects.ListAll(ctx, opts)
//	for mo, err := range it.Items() {
//		if err != nil {
//			return err
//		}
//		fmt.Println(mo.ID())
//	}
package pagination
