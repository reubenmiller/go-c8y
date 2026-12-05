// Package identity covers external identities: map the id of a device in
// another system (serial number, MAC address) to its managed object. For
// lookups by external id prefer client.ManagedObjects.ResolveID with an "ext:"
// reference.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Identity.
//
// Example, with a client and ctx in scope:
//
//	result := client.Identity.Get(ctx, "c8y_Serial", "ABC-123", identity.GetOptions{})
//	if api.IsNotFound(result.Err) {
//		fmt.Println("not registered")
//	}
package identity
