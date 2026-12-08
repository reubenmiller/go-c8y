package identity_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/identity"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
)

// An external identity maps the id of a device in another system, such as a
// serial number, to a managed object. Create the device, give it an identity
// and look the device up by that identity.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	device := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "pump-01", Type: "example_Pump"})
	if device.Err != nil {
		log.Fatal(device.Err)
	}

	created := client.Identity.Create(ctx, device.Data.ID(), identity.CreateOptions{
		Type: "c8y_Serial", ExternalID: "PUMP-0001",
	})
	fmt.Println("created:", created.Data.ExternalID(), created.HTTPStatus, created.Err)

	// Get follows the identity to the managed object.
	got := client.Identity.Get(ctx, "c8y_Serial", "PUMP-0001", identity.GetOptions{})
	fmt.Println("got:", got.Data.ExternalID(), got.Err)

	// A lookup which finds nothing is an error for which api.IsNotFound is true.
	missing := client.Identity.Get(ctx, "c8y_Serial", "NOT-THERE", identity.GetOptions{})
	fmt.Println("not found:", api.IsNotFound(missing.Err))

	// A "ext:" reference does the same lookup for any service which takes a device.
	id, err := client.ManagedObjects.ResolveID(ctx, "ext:c8y_Serial:PUMP-0001", nil)
	fmt.Println("resolved to the device:", id == device.Data.ID(), err)

	listed := client.Identity.List(ctx, device.Data.ID(), identity.ListOptions{})
	for item := range listed.Items() {
		fmt.Println("listed:", item.Type(), item.ExternalID())
	}
}
