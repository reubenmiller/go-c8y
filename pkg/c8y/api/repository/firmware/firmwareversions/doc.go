// Package firmwareversions provides the versions of a firmware item.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Firmware.Versions.
//
// A file uploaded with a version is a managed object of its own, which the
// version references by url only. Delete leaves it, also with ForceCascade. To
// remove it, call client.Binaries.Delete with the id at the end of the url.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{})
//	fmt.Println(result.Err)
package firmwareversions
