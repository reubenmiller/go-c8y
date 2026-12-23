// Package configuration provides configuration snapshots and configuration
// files of the repository (c8y_ConfigurationDump and c8y_Configuration managed
// objects).
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Repository.Configuration.
//
// Example, with a client and ctx in scope:
//
//	result := client.Repository.Configuration.Create(ctx, configuration.CreateOptions{
//		Name:              "ntp-config",
//		ConfigurationType: "ntp.conf",
//		URL:               "https://example.com/ntp.conf",
//	})
//	fmt.Println(result.Err)
//
// Create and Update take a Body (a map or a json.RawMessage) and an optional
// File, which is uploaded as an inventory binary and linked to the
// configuration:
//
//	update := client.Repository.Configuration.Update(ctx, "name:ntp-config", configuration.UpdateOptions{
//		Body: map[string]any{"description": "updated"},
//		File: configuration.UploadFileOptions{FilePath: "ntp.conf"},
//	})
//	fmt.Println(update.Err)
//
// A reference is an id or a resolver form: "name:<name>",
// "nameType:<configurationType>:<name>" (build it with ByName) or
// "query:<filter>". A name is taken literally, also when it holds a ":". ListOptions filters by name, configuration type, device
// type and description, adds a raw Query filter, an OrderBy (or no order with
// Unordered), and honors the pagination Strategy of ListAll.
package configuration
