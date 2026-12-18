// Package softwareitems provides the software items of the repository
// (c8y_Software managed objects), without their versions.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Software.
//
// Uploaded version binaries do not belong to the software item as children:
// each is a separate object that its version names in the url. Delete (with
// ForceCascade too) therefore leaves them. Call client.Binaries.Delete for each,
// using the id at the end of the url.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByName("my-agent", "apt"),
//	    softwareitems.CreateOptions{Body: map[string]any{"name": "my-agent", "type": "c8y_Software", "softwareType": "apt"}})
//	fmt.Println(result.Data.ID(), result.Err)
package softwareitems
