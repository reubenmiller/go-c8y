// Package usergroups provides user groups of a tenant, referenced by id or by
// name with usergroups.ByID and usergroups.ByName. Members are under
// client.UserGroups.Users.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.UserGroups.
//
// Example, with a client and ctx in scope:
//
//	group := client.UserGroups.Get(ctx, usergroups.ByName("admins"), usergroups.GetOptions{})
//	fmt.Println(group.Data.Get("id").String(), group.Err)
package usergroups
