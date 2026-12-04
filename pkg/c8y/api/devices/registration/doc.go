// Package registration covers device registration: new device requests, their
// credentials, bulk registration and the combined Register call.
//
// Reach it from a client with client.Devices.Registration.
//
// Example, with a client and ctx in scope:
//
//	result := client.Devices.Registration.Register(ctx, "c8y_Serial", "ABC-123", "my-device", registration.RegisterOptions{})
//	fmt.Println(result.Err)
package registration
