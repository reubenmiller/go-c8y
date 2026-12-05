// Package loginoptions provides login options of the tenant (basic, OAuth2
// internal, OAuth2 SSO, and others), including the access mappings under
// client.LoginOptions.AccessMappings.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.LoginOptions.
//
// Example, with a client and ctx in scope:
//
//	for option, err := range client.LoginOptions.ListAll(ctx, loginoptions.ListOptions{}).Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(option.Get("type").String())
//	}
package loginoptions
