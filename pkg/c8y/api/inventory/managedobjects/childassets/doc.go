// Package childassets covers the child assets of a managed object: assign,
// unassign and read the references.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Items are references, not full managed objects. ID(), Name() and Self() are
// always set. The platform also puts the stored fragments of the child into
// the reference (a live test finds c8y_Hardware there), but a reference can
// hold less than the object: c8y_Availability was missing in a usability test.
// Rely on no other fragment. To read the full objects of the assets of a
// group, list them with the inventory query bygroupid, which returns the whole
// managed objects in one request. The query lists the direct children of the
// group, which are its child assets, child additions and child devices, and not
// the children of those. Add has(c8y_IsDevice) to keep the devices, or walk the
// tree level by level for a subtree. To tell the children apart: a device group
// has the fragment c8y_IsDeviceGroup, a subgroup made by the UI has the type
// c8y_DeviceSubgroup, and a device has c8y_IsDevice. The platform does not add
// c8y_IsDeviceGroup to an object of the type c8y_DeviceSubgroup, so a subgroup
// made by hand may lack it. The page docs/GROUP_TREES.md of the repository
// (https://github.com/reubenmiller/go-c8y/blob/v2/docs/GROUP_TREES.md) has a
// program which walks a tree level by level, with a guard against cycles. One
// level looks like this:
//
//	for mo, err := range client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{Query: "bygroupid(12345)"}).Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(mo.ID(), mo.Name())
//	}
//
// For any other list of children, collect the IDs and list them with the IDs
// option of managedobjects.ListOptions.
//
// Reach it from a client with client.ManagedObjects.ChildAssets.
//
// Example, with a client and ctx in scope:
//
//	result := client.ManagedObjects.ChildAssets.Assign(ctx, "12345", childassets.AssignOptions{ChildID: "67890"})
//	fmt.Println(result.Err)
package childassets
