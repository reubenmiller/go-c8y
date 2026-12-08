package registration_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices/registration"
)

// Register creates a device and its external identity in one call, with the
// bulk registration API, so the device can connect and receive its credentials.
// The external ID of the device (a serial number, for example) is a parameter.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	registered := client.Devices.Registration.Register(ctx, "c8y_Serial", "SENSOR-0001", "sensor-0001",
		registration.RegisterOptions{Type: "example_Sensor"})
	if registered.Err != nil {
		log.Fatal(registered.Err)
	}
	fmt.Println("registered:", registered.Data.Type(), registered.Data.ExternalID())

	// The device is in the inventory.
	id, err := client.ManagedObjects.ResolveID(ctx, "ext:c8y_Serial:SENSOR-0001", nil)
	fmt.Println("found by its external id:", id != "", err)

	// The device can be created in two steps too: a new device request which the
	// platform accepts, then the credentials of the device.
	request := client.Devices.Registration.Create(ctx, registration.CreateOptions{ID: "SENSOR-0002"})
	fmt.Println("requested:", request.Data.ID(), request.Err)
}
