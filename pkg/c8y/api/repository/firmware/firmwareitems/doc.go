// Package firmwareitems provides the firmware items of the repository, without
// their versions.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Firmware.
//
// Binaries uploaded for the versions and patches of a firmware are managed
// objects of their own, tied to a version or patch by its url alone. Deleting
// the firmware (with or without ForceCascade) leaves every one of them in the
// tenant; each needs its own client.Binaries.Delete with the id found at the
// end of its url. For a File given to CreateOptions the firmware holds the
// binary as a child addition, and what Delete does to it was not checked.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Firmware.Items.List(ctx, firmwareitems.ListOptions{})
//	fmt.Println(result.Err)
package firmwareitems
