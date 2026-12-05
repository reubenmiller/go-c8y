// Package softwareversions provides the versions of a software item, each with
// a binary or a URL.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Software.Versions.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Software.Versions.List(ctx, softwareversions.ListOptions{})
//	for version, err := range result.Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(version.Get("c8y_Software.version").String())
//	}
package softwareversions
