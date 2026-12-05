// Package tenantoverrides provides enable, disable or remove a feature toggle
// for the current tenant or for a given tenant.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Features.Tenants.
//
// Example, with a client and ctx in scope:
//
//	result := client.Features.Tenants.Enable(ctx, "my-feature", tenantoverrides.EnableOptions{})
//	fmt.Println(result.Err)
package tenantoverrides
