// Package softwareversions provides the versions of a software item, each with
// a binary or a URL.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Software.Versions.
//
// A software version points at its uploaded binary through the url only, and
// the binary is a managed object by itself. Deleting the version does not
// delete it (nor does ForceCascade). To get rid of it, pass the id from the
// end of the url to client.Binaries.Delete.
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
