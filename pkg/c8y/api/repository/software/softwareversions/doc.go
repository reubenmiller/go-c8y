// Package softwareversions provides the versions of a software item, each with
// a binary or a URL.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Patches are left out. A managed object with the fragment c8y_Patch is not a
// version: the list and every version reference (ByVersion, ByVersionAndName)
// add not(has(c8y_Patch)) to their query. The platform accepts a software
// version with c8y_Patch, but no SDK call creates one and there is no software
// patch service; read such objects with client.ManagedObjects.List.
//
// Reach it from a client with client.Repository.Software.Versions.
//
// A file uploaded with a version is a managed object of its own. The version
// references it by url and holds it as a child addition, so a delete with
// ForceCascade removes it too. Without ForceCascade it stays; to get rid of it,
// pass the id from the end of the url to client.Binaries.Delete.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Software.Versions.List(ctx, softwareversions.ListOptions{})
//	for version, err := range result.Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(version.Version())
//	}
package softwareversions
