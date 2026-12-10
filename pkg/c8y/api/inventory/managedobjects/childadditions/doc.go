// Package childadditions covers the child additions of a managed object:
// assign, unassign and read the references.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Items are references, not full managed objects. ID(), Name() and Self() are
// always set. The platform also puts the stored fragments of the child into
// the reference (a live test finds c8y_Hardware there), but a reference can
// hold less than the object: c8y_Availability was missing in a usability test.
// Rely on no other fragment. To read the full objects, collect the IDs of the
// references and list them with the IDs option of managedobjects.ListOptions:
//
//	ids := []string{}
//	for ref, err := range client.ManagedObjects.ChildAdditions.ListAll(ctx, "12345", childadditions.ListOptions{}).Items() {
//		if err != nil {
//			break
//		}
//		ids = append(ids, ref.ID())
//	}
//	objects := client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{IDs: ids})
//	_ = objects
//
// The inventory query bygroupid(<id>) also returns full objects, in one request:
// the direct children of <id>, which are its child assets, child additions and
// child devices together, and not the children of those. Add has(c8y_IsDevice)
// to keep the devices, or walk the tree level by level for a subtree. It is
// not a list of the child additions alone.
//
// Reach it from a client with client.ManagedObjects.ChildAdditions.
//
// Example, with a client and ctx in scope:
//
//	result := client.ManagedObjects.ChildAdditions.Assign(ctx, "12345", childadditions.AssignOptions{ChildID: "67890"})
//	fmt.Println(result.Err)
package childadditions
