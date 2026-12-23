// Package firmwareitems provides the firmware items of the repository, without
// their versions.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Firmware.
//
// A file uploaded for a firmware, a version or a patch is a managed object of
// its own, which the item holds as a child addition, so Delete with ForceCascade
// removes it too. Without ForceCascade it stays. A binary which is only named in
// a url (not linked) stays in both cases; client.Binaries.Delete with the id at
// the end of the url removes it.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Firmware.Items.List(ctx, firmwareitems.ListOptions{})
//	fmt.Println(result.Err)
package firmwareitems
