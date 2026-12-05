package main

import (
	"context"
	"fmt"
	"log"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
)

func main() {
	// Create a client
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: "https://example.c8y.io",
		Auth: authentication.AuthOptions{
			Tenant:   "t12345",
			Username: "user",
			Password: "pass",
		},
	})
	if err != nil {
		log.Fatalf("Could not create the client: %v", err)
	}

	// Example 1: Normal request (will be sent to server)
	fmt.Println("=== Normal Request ===")
	result := client.ManagedObjects.Get(context.Background(), "12345", managedobjects.GetOptions{})
	if result.Err != nil {
		log.Printf("Normal request error: %v\n", result.Err)
	} else {
		fmt.Printf("Response: ID=%s, Name=%s\n", result.Data.ID(), result.Data.Name())
	}

	// Example 2: Dry run request. A dry run is pure: the request is reported
	// but not sent, the result is Skipped and holds no data.
	fmt.Println("\n=== Dry Run Request ===")
	dryRunCtx := api.WithDryRun(context.Background(), true)
	result = client.ManagedObjects.Get(dryRunCtx, "12345", managedobjects.GetOptions{})
	if result.Err != nil {
		log.Printf("Dry run request error: %v\n", result.Err)
	} else {
		fmt.Printf("DryRun=%v Status=%s Request=%s %s\n", result.DryRun, result.Status, result.Request.Method, result.Request.URL)
	}

	// Example 3: Dry run with mock responses. WithMockResponses is a separate
	// switch: the result then holds canned data, and DryRun is still true.
	fmt.Println("\n=== Dry Run POST Request (Mock Create) ===")
	mockCtx := api.WithMockResponses(dryRunCtx, true)
	createResult := client.ManagedObjects.Create(mockCtx, managedobjects.CreateOptions{Body: map[string]any{
		"name": "Test Device",
		"type": "c8y_Device",
	}})
	if createResult.Err != nil {
		log.Printf("Dry run create error: %v\n", createResult.Err)
	} else {
		fmt.Printf("Mock Created: ID=%s DryRun=%v\n", createResult.Data.ID(), createResult.DryRun)
		fmt.Printf("HTTP Status: %d (Created)\n", createResult.HTTPStatus)
	}

	// Example 4: Check if dry run is enabled
	fmt.Println("\n=== Check Dry Run Status ===")
	fmt.Printf("Normal context dry run: %v\n", api.IsDryRun(context.Background()))
	fmt.Printf("Dry run context dry run: %v\n", api.IsDryRun(dryRunCtx))
}
