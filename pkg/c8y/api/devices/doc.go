// Package devices covers devices: managed objects which are devices, with
// find, get-or-create, device registration (client.Devices.Registration) and
// certificate enrollment (client.Devices.Enrollment).
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Devices.
//
// Example, with a client and ctx in scope:
//
//	device := client.Devices.GetOrCreate(ctx, managedobjects.ByName("my-device"),
//	    devices.CreateOptions{Name: "my-device", Type: "example_Device"})
//	fmt.Println(device.Data.ID(), device.Err)
package devices
