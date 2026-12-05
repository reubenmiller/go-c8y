// Package usergroups lets you assign and unassign global roles of a user
// group.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.UserRoles.Groups.
//
// Example, with a client and ctx in scope:
//
//	result := client.UserRoles.Groups.List(ctx, "name:admins", userrolesgroups.ListOptions{})
//	fmt.Println(result.Err)
//
//	// the SDK sends {"role":{"self":"<self link of the role>"}}
//	added := client.UserRoles.Groups.AssignRole(ctx, "name:admins", "ROLE_ALARM_READ", userrolesgroups.AssignRoleOptions{})
//	fmt.Println(added.Err)
package usergroups
