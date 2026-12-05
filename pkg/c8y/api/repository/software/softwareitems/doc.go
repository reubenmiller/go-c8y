// Package softwareitems provides the software items of the repository
// (c8y_Software managed objects), without their versions.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Software.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Software.Items.GetOrCreate(ctx, softwareitems.ByName("my-agent", "apt"),
//	    softwareitems.CreateOptions{Body: map[string]any{"name": "my-agent", "type": "c8y_Software", "softwareType": "apt"}})
//	fmt.Println(result.Data.Get("id").String(), result.Err)
package softwareitems
