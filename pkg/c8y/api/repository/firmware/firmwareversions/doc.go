// Package firmwareversions provides the versions of a firmware item.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Patches are left out. A firmware patch is a managed object with the fragment
// c8y_Patch, and the list and every version reference (ByVersion,
// ByVersionAndName) add not(has(c8y_Patch)) to their query, so a patch is never
// listed, returned, updated or deleted here, also when it has the number of a
// version. Read the patches of a firmware with the firmwarepatches package
// (client.Repository.Firmware.Patches).
//
// Reach it from a client with client.Repository.Firmware.Versions.
//
// A file uploaded with a version is a managed object of its own. The version
// references it by url and holds it as a child addition, so a delete with
// ForceCascade removes it too. Without ForceCascade it stays; to remove it, call
// client.Binaries.Delete with the id at the end of the url.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Firmware.Versions.List(ctx, firmwareversions.ListOptions{})
//	fmt.Println(result.Err)
package firmwareversions
