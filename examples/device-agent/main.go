// Command device-agent plays the part of a device: it receives the operations
// of one device and reports their result.
//
// Usage:
//
//	go run . -device 12345
//
// The client reads C8Y_HOST, C8Y_TENANT, C8Y_USER and C8Y_PASSWORD (or
// C8Y_TOKEN) from the environment, and the user needs the right to update the
// operations of the device. -device is the id of the device.
//
// The agent subscribes to the operations of the device first, then handles the
// operations which were PENDING before it started, then each new one. An
// operation goes to EXECUTING, then to SUCCESSFUL, or to FAILED with a reason.
// This agent supports c8y_Restart and does nothing real: it waits a second.
// Stop it with Ctrl-C.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/operations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
)

func main() {
	device := flag.String("device", "", "id of the device")
	flag.Parse()
	if *device == "" {
		flag.Usage()
		os.Exit(2)
	}

	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatalf("could not create the client: %v", err)
	}
	defer client.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, client, *device); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, client *api.Client, device string) error {
	// Subscribe before the list of pending operations is read, so an operation
	// created in between is not missed. stream.ActionCreate is the action of a new
	// operation.
	subscription := client.Operations.SubscribeStream(ctx, device, operations.SubscribeStreamOptions{
		Actions: []string{stream.ActionCreate},
	})
	if subscription.Err != nil {
		return fmt.Errorf("could not subscribe: %w", subscription.Err)
	}
	subscribed := subscription.Data
	defer subscribed.Close()

	// An operation can arrive twice (listed and streamed): handle it once.
	handled := map[string]bool{}
	handle := func(operation jsonmodels.Operation) {
		if handled[operation.ID()] {
			return
		}
		handled[operation.ID()] = true
		handleOperation(ctx, client, operation)
	}

	pending := client.Operations.ListAll(ctx, operations.ListOptions{
		DeviceID: device,
		Status:   types.OperationStatusPending,
	})
	for operation, err := range pending.Items() {
		if err != nil {
			return fmt.Errorf("could not list the pending operations: %w", err)
		}
		handle(operation)
	}

	slog.Info("waiting for operations", "device", device)
	for message, err := range subscribed.Items() {
		if err != nil {
			return fmt.Errorf("the subscription failed: %w", err)
		}
		if message.Data.Status() == types.OperationStatusPending {
			handle(message.Data)
		}
	}
	// the stream ends without an error when the context is cancelled
	return subscribed.Err()
}

// handleOperation runs one operation and reports EXECUTING and then the result.
func handleOperation(ctx context.Context, client *api.Client, operation jsonmodels.Operation) {
	id := operation.ID()
	slog.Info("operation received", "id", id, "description", operation.Description())

	executing := client.Operations.Update(ctx, id, operations.UpdateOptions{
		Status: types.OperationStatusExecuting,
	})
	if executing.Err != nil {
		// the operation was not accepted: do not run it
		slog.Error("could not set EXECUTING", "id", id, "err", executing.Err)
		return
	}

	final := operations.UpdateOptions{Status: types.OperationStatusSuccessful}
	if err := execute(ctx, operation); err != nil {
		final = operations.UpdateOptions{
			Status:        types.OperationStatusFailed,
			FailureReason: err.Error(),
		}
	}

	// A cancelled context must not stop the final report: use a context of its own.
	reportCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	result := client.Operations.Update(reportCtx, id, final)
	if result.Err != nil {
		slog.Error("could not report the result", "id", id, "status", final.Status, "err", result.Err)
		return
	}
	slog.Info("operation finished", "id", id, "status", result.Data.Status())
}

// execute does the work of an operation. Only c8y_Restart is supported.
func execute(ctx context.Context, operation jsonmodels.Operation) error {
	if !operation.Exists("c8y_Restart") {
		return fmt.Errorf("the operation has no supported fragment (supported: c8y_Restart)")
	}
	select {
	case <-time.After(time.Second): // stands for the restart
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
