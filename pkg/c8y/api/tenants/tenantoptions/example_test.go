package tenantoptions_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/tenants/tenantoptions"
)

// A tenant option is a setting with a category and a key. Create one, read it
// back, change its value and list a category.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	created := client.Tenants.Options.Create(ctx, tenantoptions.CreateOptions{Body: map[string]any{
		"category": "example", "key": "greeting", "value": "hello",
	}})
	if created.Err != nil {
		log.Fatal(created.Err)
	}
	fmt.Println("created:", created.Data.Key(), created.Data.Value())

	got := client.Tenants.Options.Get(ctx, "example", "greeting", tenantoptions.GetOptions{})
	fmt.Println("got:", got.Data.Value(), got.Err)

	updated := client.Tenants.Options.Update(ctx, "example", "greeting", tenantoptions.UpdateOptions{Body: map[string]any{"value": "hi"}})
	fmt.Println("updated:", updated.Data.Value(), updated.Err)

	// ListByCategory returns the keys and values of a category as a map.
	byCategory := client.Tenants.Options.ListByCategory(ctx, "example", tenantoptions.ListByCategoryOptions{})
	fmt.Println("category:", byCategory.Data, byCategory.Err)

	deleted := client.Tenants.Options.Delete(ctx, "example", "greeting", tenantoptions.DeleteOptions{})
	fmt.Println("deleted:", deleted.HTTPStatus, deleted.Err)
}

// Upsert creates a tenant option, and the second call sends nothing.
func ExampleService_Upsert() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	for range 2 {
		result := client.Tenants.Options.Upsert(ctx, "example", "retries", tenantoptions.UpsertOptions{
			Body: map[string]any{"value": "3"},
		})
		if result.Err != nil {
			log.Fatal(result.Err)
		}
		fmt.Println(result.Status)
	}
}
