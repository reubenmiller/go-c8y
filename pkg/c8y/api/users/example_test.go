package users_test

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/users"
)

// ResolveID turns a user name into a user id. A name without a wildcard is
// returned as is. A name with "*" is matched against the users of the tenant.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	for _, name := range []string{"alice.smith", "bob.jones"} {
		created := client.Users.Create(ctx, users.CreateOptions{Body: map[string]any{"userName": name, "email": name + "@example.com", "password": "Passw0rd!2345"}})
		if created.Err != nil {
			log.Fatal(created.Err)
		}
	}

	id, err := client.Users.ResolveID(ctx, "alice*", nil)
	fmt.Println(id, err)

	// More than one match is an error, so use a pattern which selects a single user.
	_, err = client.Users.ResolveID(ctx, "*.*", nil)
	fmt.Println(err != nil)

}

// Upsert creates a user, and the second call sends nothing.
func ExampleService_Upsert() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	for range 2 {
		result := client.Users.Upsert(ctx, "jdoe", users.UpsertOptions{Body: map[string]any{
			"firstName": "John", "enabled": false,
		}})
		if result.Err != nil {
			log.Fatal(result.Err)
		}
		fmt.Println(result.Status)
	}
}
