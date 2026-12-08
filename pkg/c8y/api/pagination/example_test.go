package pagination_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
)

// ListAll returns an iterator which fetches pages on demand. PageSize sets the
// size of each request and MaxItems stops the iteration after that many items.
func ExampleIterator() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	for i := 1; i <= 7; i++ {
		sensor := client.ManagedObjects.Create(ctx, managedobjects.CreateOptions{Body: map[string]any{"name": fmt.Sprintf("sensor-%02d", i), "type": "example_Sensor"}})
		if sensor.Err != nil {
			log.Fatal(sensor.Err)
		}
	}

	// Walk every managed object of the type, two per request.
	count := 0
	opts := managedobjects.ListOptions{Type: "example_Sensor", PaginationOptions: pagination.PaginationOptions{PageSize: 2}}
	for _, err := range client.ManagedObjects.ListAll(ctx, opts).Items() {
		if err != nil {
			fmt.Println("error:", err)
			return
		}
		count++
	}
	fmt.Println("all:", count)

	// Stop after three items.
	opts.MaxItems = 3
	count = 0
	for _, err := range client.ManagedObjects.ListAll(ctx, opts).Items() {
		if err != nil {
			fmt.Println("error:", err)
			return
		}
		count++
	}
	fmt.Println("limited:", count)
}
