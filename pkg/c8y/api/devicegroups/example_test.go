package devicegroups_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devicegroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
)

// GetOrCreate returns the group with a name and creates it when there is none.
// A group is a managed object with the c8y_DeviceGroup fragment, so the id of a
// group works with the managed object service, for example to add a device as
// a child.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	group := client.DeviceGroups.GetOrCreate(ctx, managedobjects.ByName("boilers"),
		devicegroups.CreateOptions{Name: "boilers"})
	if group.Err != nil {
		log.Fatal(group.Err)
	}
	fmt.Println("group:", group.Data.Name(), group.HTTPStatus)

	again := client.DeviceGroups.GetOrCreate(ctx, managedobjects.ByName("boilers"),
		devicegroups.CreateOptions{Name: "boilers"})
	fmt.Println("same group:", again.Data.ID() == group.Data.ID(), again.Err)

	// ResolveID turns a name into an id.
	id, err := client.DeviceGroups.ResolveID(ctx, "name:boilers", nil)
	fmt.Println("resolved to the same id:", id == group.Data.ID(), err)

	for g, err := range client.DeviceGroups.ListAll(ctx, devicegroups.ListOptions{Query: "name eq 'boilers'"}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("listed:", g.Name())
	}
}
