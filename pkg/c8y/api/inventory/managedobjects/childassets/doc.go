// Package childassets covers the child assets of a managed object: assign,
// unassign and read the references.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Items are references, not full managed objects. Each item has ID(), Name()
// and Self() set; the other fragments (c8y_Availability, c8y_Hardware and so
// on) are not set. To read the full objects of the assets of a group, list them
// with the inventory query bygroupid, which returns the whole managed objects
// in one request:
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
//	result := client.ManagedObjects.ChildAssets.Assign(ctx, "12345", childassets.AssignOptions{Body: "67890"})
//	fmt.Println(result.Err)
package childassets
