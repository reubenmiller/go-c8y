// Package firmwareitems provides the firmware items of the repository, without
// their versions.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Firmware.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Firmware.Items.List(ctx, firmwareitems.ListOptions{})
//	fmt.Println(result.Err)
package firmwareitems
