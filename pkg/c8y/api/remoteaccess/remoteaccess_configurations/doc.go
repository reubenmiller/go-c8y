// Package remoteaccess_configurations provides the remote access
// configurations of a device (name, protocol, hostname, port) and detection of
// an existing one.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.RemoteAccess.Configurations.
//
// Example, with a client and ctx in scope:
//
//	id, err := client.RemoteAccess.Configurations.ResolveID(ctx, "12345", "name:ssh", nil)
//	fmt.Println(id, err)
package remoteaccess_configurations
