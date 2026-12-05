// Package versions provides the versions of an application, with tags such as
// latest.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Applications.Versions.
//
// Example, with a client and ctx in scope:
//
//	result := client.Applications.Versions.ListByTag(ctx, "12345", "latest", versions.ListByTagOptions{})
//	fmt.Println(result.Err)
package versions
