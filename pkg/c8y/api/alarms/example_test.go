package alarms_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/alarms"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// Raise a major alarm on a device, list the major alarms and clear the alarm.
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

	// The source can be an id, or a resolver reference such as a device name.
	created := client.Alarms.Create(ctx, alarms.CreateOptions{
		Source:   managedobjects.ByName("sensor-01"),
		Type:     "example_HighTemperature",
		Text:     "Temperature is too high",
		Severity: types.AlarmSeverityMajor,
	})
	if created.Err != nil {
		fmt.Println("create failed:", created.Err)
		return
	}
	fmt.Println("created:", created.Data.Text(), created.Data.Severity(), created.Data.Status())

	list := client.Alarms.List(ctx, alarms.ListOptions{
		Type:     []string{"example_HighTemperature"},
		Severity: []types.AlarmSeverity{types.AlarmSeverityMajor},
	})
	for alarm, err := range list.Items() {
		fmt.Println("major alarm:", alarm.Text(), err)
	}

	cleared := client.Alarms.Update(ctx, created.Data.ID(), alarms.UpdateOptions{Body: map[string]any{"status": "CLEARED"}})
	fmt.Println("updated:", cleared.Data.Status(), cleared.Err)
}
