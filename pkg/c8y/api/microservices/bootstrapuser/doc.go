// Package bootstrapuser lets you get the bootstrap user of a microservice,
// which a microservice uses to read its subscriptions.
//
// Reach it from a client with client.Microservices.BootstrapUser.
//
// Example, with a client and ctx in scope:
//
//	result := client.Microservices.BootstrapUser.Get(ctx, "12345", bootstrapuser.GetOptions{})
//	fmt.Println(result.Data.Username(), result.Err)
package bootstrapuser
