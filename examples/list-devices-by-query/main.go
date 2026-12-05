// Command list-devices-by-query lists the devices which match an inventory
// query, a page at a time, and counts them.
//
// Usage:
//
//	go run . -type c8y_Linux -name 'ci_*'
//	go run . -query "$filter=(has(c8y_Position)) $orderby=name"
//
// The client reads C8Y_HOST, C8Y_TENANT, C8Y_USER and C8Y_PASSWORD (or
// C8Y_TOKEN) from the environment. -type and -name build the query with
// model.InventoryQuery. -query sends a query as it is and replaces both.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
)

func main() {
	deviceType := flag.String("type", "", "only devices of this type")
	name := flag.String("name", "", "only devices whose name matches this pattern (* is a wildcard)")
	query := flag.String("query", "", "an inventory query, sent as it is (replaces -type and -name)")
	maxItems := flag.Int64("max", 100, "stop after this many devices (0 reads them all)")
	flag.Parse()

	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatalf("could not create the client: %v", err)
	}
	defer client.Close()

	q := *query
	if q == "" {
		built := model.NewInventoryQuery().
			AddFilterEqStr("type", *deviceType).
			AddFilterEqStr("name", *name).
			AddOrderBy("name")
		q = built.Build()
	}

	// ListAll fetches the next page when the loop needs it. The platform adds
	// the device criterion (c8y_IsDevice) to the query.
	devicesSeq := client.Devices.ListAll(context.Background(), devices.ListOptions{
		Query: q,
		PaginationOptions: pagination.PaginationOptions{
			PageSize: 50,
			MaxItems: *maxItems,
		},
	})

	count := 0
	for device, err := range devicesSeq.Items() {
		if err != nil {
			// a failed page request ends the iteration
			log.Fatalf("could not list the devices: %v", err)
		}
		fmt.Printf("%s\t%s\t%s\n", device.ID(), device.Type(), device.Name())
		count++
	}
	fmt.Println(count, "device(s)")
}
