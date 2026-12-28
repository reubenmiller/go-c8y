package usergroups_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
)

// Create a user group, look it up by name, resolve its name to an id and list
// the groups. A group which does not exist is an error for which api.IsNotFound
// is true.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	created := client.UserGroups.Create(ctx, usergroups.CreateOptions{Body: map[string]any{
		"name": "operators", "description": "Can run operations",
	}})
	if created.Err != nil {
		log.Fatal(created.Err)
	}
	fmt.Println("created:", created.Data.Name(), created.HTTPStatus)

	byName := client.UserGroups.GetByName(ctx, "operators", usergroups.GetByNameOptions{})
	fmt.Println("by name:", byName.Data.ID() == created.Data.ID(), byName.Err)

	id, err := client.UserGroups.ResolveID(ctx, usergroups.ByName("operators"), nil)
	fmt.Println("resolved to the same id:", id == created.Data.ID(), err)

	for g, err := range client.UserGroups.ListAll(ctx, usergroups.ListOptions{}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("listed:", g.Name())
	}
}

// Upsert creates a user group, and the second call sends nothing.
func ExampleService_Upsert() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	for range 2 {
		result := client.UserGroups.Upsert(ctx, usergroups.ByName("viewers"), usergroups.UpsertOptions{
			Body: map[string]any{"description": "Can look around"},
		})
		if result.Err != nil {
			log.Fatal(result.Err)
		}
		fmt.Println(result.Status)
	}
}
