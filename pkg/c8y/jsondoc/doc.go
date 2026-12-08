// Package jsondoc holds a JSON document as bytes and reads it by path. Every
// result of the SDK goes through it: the response views of package jsonmodels
// embed [Facade], so each of them has the methods below.
//
// # Facade
//
// [Facade] embeds a [JSONDoc]. A view such as jsonmodels.ManagedObject adds
// typed accessors (Name, Type, ID) on top, and keeps the whole response, so a
// field which has no accessor is still there.
//
// # Get and the gjson path syntax
//
// [JSONDoc.Get] returns a gjson result for a path. A path is a dot separated
// list of keys, with # for array length and queries:
//
//	doc := jsondoc.New([]byte(`{"name":"gateway","c8y_Battery":{"level":80}}`))
//	doc.Get("name").String()
//	doc.Get("c8y_Battery.level").Int()
//	doc.Get("childDevices.references.#").Int()
//	doc.Get(`c8y_Firmware.#(name=="app").version`).String()
//
// A path which is not in the document returns a result for which Exists is
// false, with the zero value for every typed read. Use [JSONDoc.Exists] to tell
// a missing field from an empty one. The syntax is the one of
// github.com/tidwall/gjson. [JSONDoc.Set] and [JSONDoc.Delete] use the path
// syntax of github.com/tidwall/sjson and return a new document.
//
// # Decode, GetAs and Fragment
//
// [JSONDoc.Decode] decodes the whole document into a struct of your own.
// [JSONDoc.GetAs] decodes the value at a path, and returns [ErrKeyNotFound]
// when the path is missing, so a missing field is not confused with a
// decoding error. [JSONDoc.Fragment] does the same for a type which names its
// own key with FragmentKey, the type which model.Frag writes:
//
//	mo := jsondoc.New([]byte(`{"c8y_Position":{"lat":1,"lng":2},"c8y_Battery":{"level":80}}`))
//	pos, err := mo.Fragment[model.Position]()
//	level, err := mo.GetAs[int]("c8y_Battery.level")
//	type MyDevice struct{ Name string }
//	device, err := mo.Decode[MyDevice]()
//	fmt.Println(pos, level, device, err)
//
// See the example of package jsonmodels for a complete program.
//
// # Iterators
//
// [JSONDoc.Iter] yields the items of an array document. [IterWithErr] maps
// the items of a sequence of views to your own type.
package jsondoc
