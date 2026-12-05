// Package users provides the users which are members of a user group.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.UserGroups.Users.
//
// Example, with a client and ctx in scope:
//
//	members := client.UserGroups.Users.List(ctx, groupusers.ListOptions{})
//	fmt.Println(members.Err)
package users
