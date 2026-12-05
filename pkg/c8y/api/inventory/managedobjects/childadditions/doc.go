// Package childadditions covers the child additions of a managed object:
// assign, unassign and read the references.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.ManagedObjects.ChildAdditions.
//
// Example, with a client and ctx in scope:
//
//	result := client.ManagedObjects.ChildAdditions.Assign(ctx, "12345", childadditions.AssignOptions{Body: "67890"})
//	fmt.Println(result.Err)
package childadditions
