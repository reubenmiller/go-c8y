package applications_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/applications"
)

// Create a hosted web application, find it by name and delete it.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	created := client.Applications.Create(ctx, applications.CreateOptions{Body: map[string]any{
		"name": "example-app", "key": "example-app-key", "type": "HOSTED", "contextPath": "example-app",
	}})
	if created.Err != nil {
		fmt.Println("create failed:", created.Err)
		return
	}
	fmt.Println("created:", created.Data.Name(), created.Data.Type())

	byName := client.Applications.ListByName(ctx, "example-app", applications.ListByNameOptions{})
	for app, err := range byName.Items() {
		fmt.Println("found:", app.Name(), err)
	}

	deleted := client.Applications.Delete(ctx, created.Data.ID(), applications.DeleteOptions{})
	fmt.Println("deleted:", deleted.HTTPStatus, deleted.Err)
}

// Upsert creates an application of the current tenant, and the second call
// sends nothing.
func ExampleService_Upsert() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	for range 2 {
		result := client.Applications.Upsert(ctx, client.Applications.ByName("example-docs", "EXTERNAL"), applications.UpsertOptions{
			Body: map[string]any{"key": "example-docs-key", "externalUrl": "https://example.com"},
		})
		if result.Err != nil {
			log.Fatal(result.Err)
		}
		fmt.Println(result.Status)
	}
}
