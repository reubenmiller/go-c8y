package devices_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
)

// GetOrCreate returns the device with a name and creates it when there is none,
// so a program can run again without a second device. A device which is created
// gets the c8y_IsDevice fragment. Find looks a device up by a filter.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	device := client.Devices.GetOrCreate(ctx, managedobjects.ByName("boiler-01"),
		devices.CreateOptions{Name: "boiler-01", Type: "example_Boiler"})
	if device.Err != nil {
		log.Fatal(device.Err)
	}
	fmt.Println("device:", device.Data.Name(), device.HTTPStatus)

	// The second call finds the device and creates nothing.
	again := client.Devices.GetOrCreate(ctx, managedobjects.ByName("boiler-01"),
		devices.CreateOptions{Name: "boiler-01", Type: "example_Boiler"})
	fmt.Println("same device:", again.Data.ID() == device.Data.ID(), again.Err)

	// Update changes the fields which are set.
	updated := client.Devices.Update(ctx, device.Data.ID(), devices.UpdateOptions{Name: "boiler-01-renamed"})
	fmt.Println("updated:", updated.Data.Name(), updated.Err)

	// Find reads the devices which match a filter. Type is folded into a Query
	// when there is one.
	for d, err := range client.Devices.Find(ctx, devices.FindOptions{Type: "example_Boiler"}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("found:", d.Name())
	}

	for d, err := range client.Devices.ListAll(ctx, devices.ListOptions{Type: "example_Boiler"}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("listed:", d.Name())
	}
}
