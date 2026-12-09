// Package usergroups provides user groups of a tenant, referenced by id or by
// name with usergroups.ByID and usergroups.ByName. Members are under
// client.UserGroups.Users.
//
// Which service assigns what:
//   - roles to users: client.UserRoles.Users (package roleusers)
//   - roles to user groups: client.UserRoles.Groups (package rolegroups)
//   - users to user groups: client.UserGroups.Users (package groupusers)
//   - inventory roles to users: client.UserRoles.Inventory (package inventoryroles)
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
//	fmt.Println(group.Data.ID(), group.Err)
package usergroups
