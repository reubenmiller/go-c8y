// Package childdevices covers the child devices of a managed object: assign,
// unassign and read the references.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Items are references, not full managed objects. Each item has ID(), Name()
// and Self() set; the other fragments (c8y_Availability, c8y_Hardware and so
// on) are not set. To read the full objects, collect the IDs of the
// references and list them with the IDs option of managedobjects.ListOptions:
//
//	ids := []string{}
//	for ref, err := range client.ManagedObjects.ChildDevices.ListAll(ctx, "12345", childdevices.ListOptions{}).Items() {
//		if err != nil {
//			break
//		}
//		ids = append(ids, ref.ID())
//	}
//	objects := client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{IDs: ids})
//	_ = objects
//
// Reach it from a client with client.ManagedObjects.ChildDevices.
//
// Example, with a client and ctx in scope:
//
//	result := client.ManagedObjects.ChildDevices.Assign(ctx, "12345", childdevices.AssignOptions{Body: "67890"})
//	fmt.Println(result.Err)
package childdevices
