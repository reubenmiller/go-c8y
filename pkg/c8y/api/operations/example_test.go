package operations_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// Create a restart operation for a device, mark it as successful as the device
// would, and wait for it.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	device := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": "sensor-01", "c8y_IsDevice": map[string]any{}}})
	if device.Err != nil {
		log.Fatal(device.Err)
	}

	created := client.Operations.Create(ctx, operations.CreateOptions{
		DeviceID:    managedobjects.ByName("sensor-01"),
		Description: "Restart device",
		Fragments:   []model.Fragment{model.Frag("c8y_Restart", map[string]any{})},
	})
	if created.Err != nil {
		fmt.Println("create failed:", created.Err)
		return
	}
	fmt.Println("created:", created.Data.Status(), created.Data.Description())

	done := client.Operations.Update(ctx, created.Data.ID(), operations.UpdateOptions{Status: types.OperationStatusSuccessful})
	fmt.Println("updated:", done.Data.Status(), done.Err)

	waited := client.Operations.Wait(ctx, created.Data.ID(), operations.WaitOptions{})
	fmt.Println("waited:", waited.Data.Status(), waited.Err)
}
