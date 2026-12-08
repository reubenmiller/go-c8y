package main

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/devices"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pipeline"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

func main() {
	// Create the client from the following environment variables
	// C8Y_HOST, C8Y_TENANT, C8Y_USER, C8Y_PASSWORD
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatalf("Could not create the client: %v", err)
	}

	if enabledDebug, err := strconv.ParseBool(os.Getenv("DEBUG")); err == nil {
		client.SetDebug(enabledDebug)
	}

	// Add API call statistics middleware. It is a plain api.Middleware that counts
	// the requests sent, by method and path.
	var statsMu sync.Mutex
	stats := map[string]map[string]int{}
	client.Use(func(next http.RoundTripper) http.RoundTripper {
		return api.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			statsMu.Lock()
			if stats[r.Method] == nil {
				stats[r.Method] = map[string]int{}
			}
			stats[r.Method][r.URL.Path]++
			statsMu.Unlock()
			return next.RoundTrip(r)
		})
	})

	ctx := context.Background()

	// Search for devices, then fetch the list of operations that are still PENDING,
	// and then set the operation to FAILED.
	//
	// go-c8y-cli equivalent:
	//   c8y devices list --type "c8y_Linux" |
	//       c8y operations list --status PENDING --includeAll |
	//       c8y operations update --status FAILED --failureReason "Cancelled stale operation" --workers 5

	// Step 1: Stream all matching devices
	allDevices := client.Devices.ListAll(ctx, devices.ListOptions{
		Query: "has(isFake)",
		PaginationOptions: pagination.PaginationOptions{
			MaxItems: 10,
		},
	}).Items()

	// Step 2: Throttle devices to limit how fast ListAll calls are made
	// throttledDevices := pipeline.Throttle(allDevices, 1000*time.Millisecond)

	// Step 3: Expand each device into its pending operations (flat, no nesting)
	pendingOps := pipeline.Expand(allDevices, func(device jsonmodels.ManagedObject) iter.Seq2[jsonmodels.Operation, error] {
		pending := client.Operations.ListAll(ctx, operations.ListOptions{
			DeviceID: device.ID(),
			Status:   "PENDING",
		}).Items()

		executing := client.Operations.ListAll(ctx, operations.ListOptions{
			DeviceID: device.ID(),
			Status:   "EXECUTING",
		}).Items()
		return pipeline.Concat(pending, executing)
	})

	pendingOps2 := pipeline.Expand(pendingOps, func(operation jsonmodels.Operation) iter.Seq2[jsonmodels.Operation, error] {
		item := client.Operations.Update(ctx, operation.ID(), operations.UpdateOptions{Body: map[string]any{
			"status": "EXECUTING",
		}})
		// conditional
		if item.Data.Exists("c8y_Command") {
			// skip
			return pipeline.EmptyOf(operation)
		}
		// op.SingleWithItem preserves the original operation on error
		// This ensures OnError callback receives the actual operation, not a zero-value
		return op.SingleWithItem(operation, item)
	})

	// Step 4: Update each pending operation to FAILED
	// Delay adds a per-worker pause after each request to avoid overwhelming the platform.
	err = pipeline.ForEach(ctx, pendingOps2, pipeline.Options{
		Workers:   2,
		Delay:     1000 * time.Millisecond,
		MaxErrors: 2,
		OnProgress: func(stats pipeline.Stats) {
			msg := fmt.Sprintf("\rOperations updated: %d (failed: %d)", stats.Completed, stats.Failed)
			if stats.LastError != nil {
				msg += fmt.Sprintf(" | Last error: %v", stats.LastError)
			}
			fmt.Print(msg)
		},
		OnError: func(item any, err error) {
			// Correlate the error with the specific item that failed
			if op, ok := item.(jsonmodels.Operation); ok {
				log.Printf("Failed to update operation %s: %v", op.ID(), err)
			} else {
				log.Printf("Failed to process item: %v", err)
			}
		},
	},
		func(ctx context.Context, op jsonmodels.Operation) error {
			result := client.Operations.Update(api.WithDryRun(ctx, false), op.ID(), operations.UpdateOptions{Body: map[string]any{
				"status":        "FAILED",
				"failureReason": "Cancelled stale operation",
			}})
			return result.Err
		},
	)

	fmt.Println() // newline after progress

	fmt.Println("\nAPI call statistics:")
	statsMu.Lock()
	defer statsMu.Unlock()
	for method, paths := range stats {
		for path, count := range paths {
			fmt.Printf("%s %s: %d\n", method, path, count)
		}
	}

	if err != nil {
		// Display detailed error information
		var pipelineErr *pipeline.PipelineError
		var abortErr *pipeline.AbortError
		switch {
		case errors.As(err, &pipelineErr):
			log.Printf("Pipeline completed with %d errors out of %d items", pipelineErr.Failed, pipelineErr.Completed)
			log.Printf("Sample errors:")
			for i, sampleErr := range pipelineErr.SampleErrors {
				log.Printf("  %d: %v", i+1, sampleErr)
			}
		case errors.As(err, &abortErr):
			log.Printf("Pipeline aborted: %s", abortErr.Reason)
			log.Printf("Failed: %d/%d", abortErr.Failed, abortErr.Completed)
			if len(abortErr.SampleErrors) > 0 {
				log.Printf("Sample errors:")
				for i, sampleErr := range abortErr.SampleErrors {
					log.Printf("  %d: %v", i+1, sampleErr)
				}
			}
		default:
			log.Fatalf("Pipeline failed: %v", err)
		}
	}
	fmt.Println("Done")
}
