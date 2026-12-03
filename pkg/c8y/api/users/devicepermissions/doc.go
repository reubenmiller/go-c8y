// Package devicepermissions provides permissions of users on devices, and the
// inventory role assignments of a user.
//
// Reach it from a client with client.Users.DevicePermissions.
//
// The managed object of the device permissions is a positional parameter: an
// ID, or a reference such as "name:device01" or "ext:c8y_Serial:ABC123".
//
// Example, with a client and ctx in scope:
//
//	result := client.Users.DevicePermissions.GetDevicePermissions(ctx, "12345", devicepermissions.GetDevicePermissionsOptions{})
//	fmt.Println(result.Err)
package devicepermissions
