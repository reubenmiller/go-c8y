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
//   - Seq yields the items only and discards errors (an iter.Seq[T]).
//   - Pages yields each page as a jsondoc.JSONDoc.
//   - Documents yields each item as a jsondoc.JSONDoc.
//   - Err returns the error the iterator was created with, for example a
//     failed setup.
//   - Preview makes a single small request to fill TotalCount and TotalPages
//     before the full iteration.
//   - TotalCount and TotalPages return the totals reported by the server, or
//     -1 when they are not known.
//   - Map and As convert each item to another type.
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
//		fmt.Println(mo.Get("id").String())
//	}
package pagination
