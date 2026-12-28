package configurations_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/configurations"
)

// A remote access configuration says how to reach a device: a protocol, a host
// and a port. Create one for a device, read it back and list the configurations.
// The device is a parameter: an id, or a reference such as "name:my-device".
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	device := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "gateway-01", Type: "example_Gateway"})
	if device.Err != nil {
		log.Fatal(device.Err)
	}

	created := client.RemoteAccess.Configurations.Create(ctx, device.Data.ID(), configurations.CreateOptions{Body: map[string]any{
		"name": "ssh", "hostname": "127.0.0.1", "port": 22, "protocol": "SSH", "credentials": map[string]any{"type": "NONE"},
	}})
	if created.Err != nil {
		log.Fatal(created.Err)
	}
	fmt.Println("created:", created.Data.Name(), created.Data.Protocol(), created.HTTPStatus)

	got := client.RemoteAccess.Configurations.Get(ctx, "name:gateway-01", created.Data.ID(), configurations.GetOptions{})
	fmt.Println("got:", got.Data.Name(), got.Err)

	for config, err := range client.RemoteAccess.Configurations.List(ctx, device.Data.ID(), configurations.ListOptions{}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("listed:", config.Name())
	}
}

// Upsert creates a configuration of a device. The port of CreateFragments is
// only used for a new one.
func ExampleService_Upsert() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	device := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Name: "gateway-02", Type: "example_Gateway"})
	if device.Err != nil {
		log.Fatal(device.Err)
	}

	for range 2 {
		result := client.RemoteAccess.Configurations.Upsert(ctx, device.Data.ID(), "webssh", configurations.UpsertOptions{
			Body:            map[string]any{"protocol": "SSH", "hostname": "127.0.0.1"},
			CreateFragments: []model.Fragment{model.Frag("port", 22)},
		})
		if result.Err != nil {
			log.Fatal(result.Err)
		}
		fmt.Println(result.Status)
	}
}
