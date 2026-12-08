// Package jsonmodels holds the response views of the platform: ManagedObject,
// Alarm, Event, Measurement, Operation and the other types which the services
// return in op.Result.Data.
//
// A view does not copy the response into a struct. It keeps the JSON document
// (see package jsondoc, whose Facade each view embeds) and reads a field when
// asked. That has three consequences:
//
//   - Typed accessors cover the fields of the platform schema:
//     device.Name(), alarm.Severity(), operation.Status().
//   - A field with no accessor is still there. Read it with Get and a gjson
//     path (device.Get("c8y_Battery.level").Int()), or decode it with GetAs
//     and Fragment[T]. A custom fragment of your own does not need a change
//     of the SDK.
//   - The response is not lost when the platform adds a field.
//
// # Reading a custom fragment
//
// Define the fragment as a struct, and add FragmentKey to name it:
//
//	type Position struct {
//		Lat float64 `json:"lat"`
//		Lng float64 `json:"lng"`
//	}
//
//	func (Position) FragmentKey() string { return "c8y_Position" }
//
// Then read it from a view (the example uses model.Position, which has
// FragmentKey already):
//
//	device := jsonmodels.NewManagedObject([]byte(`{"c8y_Position":{"lat":1,"lng":2}}`))
//	pos, err := device.Fragment[model.Position]()   // by the key of the type
//	pos, err = device.GetAs[model.Position]("c8y_Position")  // by a path
//	fmt.Println(pos, err)
//
// Both return jsondoc.ErrKeyNotFound when the fragment is missing. The
// generated fragments of package model (model.Position and others) already
// have FragmentKey. See the example of this package.
//
// # model and jsonmodels
//
// Package model holds the request types: what you send. A Fragment, an
// InventoryQuery, a RemoteAccessSSHUserPass, the BulkRegistrationRecord. Package
// jsonmodels holds the response views: what you read. The same platform
// object has one of each (model.Operation as a body, jsonmodels.Operation as a
// result) and they are not interchangeable. Write with model, read with
// jsonmodels, and share the fragment types of model between both: the
// model.Position you pass to Create is the type you read back with Fragment.
package jsonmodels
