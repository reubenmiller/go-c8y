package microservices_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/microservices"
)

// A microservice is an application of type MICROSERVICE. Create the
// application, find it by name, resolve its name to an id and list the
// microservices. A microservice which does not exist is an error for which
// api.IsNotFound is true.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	created := client.Microservices.Create(ctx, microservices.CreateOptions{Body: map[string]any{
		"name": "example-service", "key": "example-service-key", "type": "MICROSERVICE",
		"requiredRoles": []string{"ROLE_INVENTORY_READ"},
	}})
	if created.Err != nil {
		log.Fatal(created.Err)
	}
	fmt.Println("created:", created.Data.Name(), created.HTTPStatus)

	found, err := client.Microservices.FindFirst(ctx, microservices.ListOptions{Name: "example-service"})
	fmt.Println("found:", found.ID() == created.Data.ID(), err)

	// ByName builds the reference of a name; ResolveID turns it into an id.
	id, err := client.Microservices.ResolveID(ctx, client.Microservices.ByName("example-service"), nil)
	fmt.Println("resolved to the same id:", id == created.Data.ID(), err)

	for ms, err := range client.Microservices.ListAll(ctx, microservices.ListOptions{Name: "example-service"}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("listed:", ms.Name())
	}
}
