// Package userroles provides read-only access to the global user roles of the
// tenant (for example ROLE_ALARM_READ), with helpers to build role references.
// Assigning roles to users and groups is under the Users and Groups sub-
// services.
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
// Reach it from a client with client.UserRoles.
//
// Example, with a client and ctx in scope:
//
//	roles := client.UserRoles.List(ctx, userroles.ListOptions{})
//	for role, err := range roles.Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(role.ID())
//	}
package userroles
