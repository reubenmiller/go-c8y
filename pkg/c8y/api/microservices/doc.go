// Package microservices covers microservice applications: deploy a
// microservice zip, read its status, subscribe tenants, and helpers for the
// manifest and the bootstrap or service user environment variables.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Microservices.
//
// Example, with a client and ctx in scope:
//
//	result := client.Microservices.Get(ctx, client.Microservices.ByName("my-service"), microservices.GetOptions{})
//	if api.IsNotFound(result.Err) {
//		fmt.Println("not deployed")
//	}
package microservices
