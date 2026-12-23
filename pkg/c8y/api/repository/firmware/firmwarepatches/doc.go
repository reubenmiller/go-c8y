// Package firmwarepatches provides the patches of a firmware version. A patch
// depends on a given firmware version.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Firmware.Patches.
//
// A patch and its uploaded binary are two objects: the patch references the
// binary by url and holds it as a child addition, so a delete with ForceCascade
// removes it too. Without ForceCascade the binary stays;
// client.Binaries.Delete with the id at the end of the url deletes it.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Firmware.Patches.List(ctx, firmwarepatches.ListOptions{})
//	fmt.Println(result.Err)
package firmwarepatches
