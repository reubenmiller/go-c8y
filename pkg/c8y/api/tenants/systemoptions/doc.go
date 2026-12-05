// Package systemoptions provides read-only system options of the platform.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Tenants.SystemOptions.
//
// Example, with a client and ctx in scope:
//
//	for option, err := range client.Tenants.SystemOptions.ListAll(ctx, systemoptions.ListOptions{}).Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(option.Get("category").String(), option.Get("key").String())
//	}
package systemoptions
