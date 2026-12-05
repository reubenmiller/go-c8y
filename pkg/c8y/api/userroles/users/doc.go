// Package users lets you assign and unassign global roles of a user.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.UserRoles.Users.
//
// Example, with a client and ctx in scope:
//
//	result := client.UserRoles.Users.List(ctx, userrolesusers.ListOptions{})
//	fmt.Println(result.Err)
package users
