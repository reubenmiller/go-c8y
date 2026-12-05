// Package tenantoptions covers tenant options: key value settings grouped by
// category.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Tenants.Options.
//
// Example, with a client and ctx in scope:
//
//	result := client.Tenants.Options.Get(ctx, "access.control", "allow.origin", tenantoptions.GetOptions{})
//	fmt.Println(result.Data.Get("value").String(), result.Err)
package tenantoptions
