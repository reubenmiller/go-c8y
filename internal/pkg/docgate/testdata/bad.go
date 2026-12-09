// Package fixture is a fixture of the doc gate.
package fixture

// Get reads one object:
//
//	result := client.ManagedObjects.NoSuchMethod(ctx, "12345")
//	fmt.Println(result.Err)
func Get() {}

// hidden is not exported, so its doc comment is not checked:
//
//	this is not Go at all
func hidden() {}
