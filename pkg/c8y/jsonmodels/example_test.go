package jsonmodels_test

import (
	"errors"
	"fmt"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
)

// Battery is a custom fragment. FragmentKey names it, so Fragment can read it
// without a path.
type Battery struct {
	Level int    `json:"level"`
	Unit  string `json:"unit"`
}

func (Battery) FragmentKey() string { return "c8y_Battery" }

// Read a fragment of a managed object. The response of a service call is a
// view such as this one, in result.Data. The JSON here stands for the response.
func Example() {
	mo := jsonmodels.NewManagedObject([]byte(`{
		"id": "42",
		"name": "sensor-01",
		"c8y_Battery": {"level": 87, "unit": "%"},
		"c8y_Position": {"lat": 52.5, "lng": 13.4}
	}`))

	// A typed accessor, and a gjson path for a field which has no accessor.
	fmt.Println(mo.Name(), mo.Get("c8y_Battery.level").Int())

	// Fragment reads the fragment which the type names with FragmentKey.
	battery, err := mo.Fragment[Battery]()
	fmt.Println(battery.Level, battery.Unit, err)

	// GetAs reads the value at a path into any type, here a generated fragment.
	pos, err := mo.GetAs[model.Position]("c8y_Position")
	fmt.Println(pos.Lat, pos.Lng, err)

	// A missing fragment is ErrKeyNotFound, which differs from a decode error.
	_, err = mo.GetAs[Battery]("c8y_Missing")
	fmt.Println(errors.Is(err, jsondoc.ErrKeyNotFound))
	// Output:
	// sensor-01 87
	// 87 % <nil>
	// 52.5 13.4 <nil>
	// true
}
