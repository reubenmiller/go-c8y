// Package devices covers devices: managed objects which are devices, with
// find, get-or-create, device registration (client.Devices.Registration) and
// certificate enrollment (client.Devices.Enrollment).
//
// Reach it from a client with client.Devices.
//
// Example, with a client and ctx in scope:
//
//	device := client.Devices.GetOrCreate(ctx, managedobjects.ByName("my-device"),
//	    devices.CreateOptions{Name: "my-device", Type: "example_Device"})
//	fmt.Println(device.Data.ID(), device.Err)
package devices
