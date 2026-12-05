// Package features provides feature toggles of the platform, and the per
// tenant overrides of a toggle (client.Features.Tenants).
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Features.
//
// Example, with a client and ctx in scope:
//
//	result := client.Features.List(ctx, features.ListOptions{})
//	for feature, err := range result.Items() {
//		if err != nil {
//			break
//		}
//		fmt.Println(feature.Get("key").String(), feature.Get("active").Bool())
//	}
package features
