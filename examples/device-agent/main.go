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
// operations which were PENDING before it started, then each new one. When the
// realtime connection drops and comes back, it lists the pending operations
// again, because the platform does not replay what it published meanwhile. An
// operation goes to EXECUTING, then to SUCCESSFUL, or to FAILED with a reason.
// This agent supports c8y_Restart and does nothing real: it waits a second.
// Stop it with Ctrl-C.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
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
	// An operation can arrive twice (listed and streamed, or listed again after
	// a reconnect): handle it once. The set is shared with the goroutines which
	// list the pending operations again, so it has a lock.
	var mu sync.Mutex
	handled := map[string]bool{}
	var work sync.WaitGroup
	defer work.Wait()
	handle := func(operation jsonmodels.Operation) {
		mu.Lock()
		seen := handled[operation.ID()]
		handled[operation.ID()] = true
		mu.Unlock()
		if seen {
			return
		}
		handleOperation(ctx, client, operation)
	}
	listPending := func() error {
		pending := client.Operations.ListAll(ctx, operations.ListOptions{
			DeviceID: device,
			Status:   types.OperationStatusPending,
		})
		for operation, err := range pending.Items() {
			if err != nil {
				return err
			}
			handle(operation)
		}
		return nil
	}

	// The platform does not replay what it published while the connection was
	// down. After a reconnect (StateConnected after StateReconnecting) list the
	// pending operations again. The callback must return quickly, so the list
	// runs in a goroutine.
	var reconnected atomic.Bool
	client.Realtime().SetOnStateChange(func(state stream.State, err error) {
		switch state {
		case stream.StateReconnecting:
			slog.Warn("the realtime connection was lost", "err", err)
			reconnected.Store(true)
		case stream.StateConnected:
			if reconnected.CompareAndSwap(true, false) {
				slog.Info("the realtime connection is back: listing the pending operations again")
				work.Add(1)
				go func() {
					defer work.Done()
					if err := listPending(); err != nil && ctx.Err() == nil {
						slog.Error("could not list the pending operations again", "err", err)
					}
				}()
			}
		}
	})

	// Subscribe before the list of pending operations is read, so an operation
	// created in between is not missed. stream.ActionCreate is the action of a new
	// operation. When the device does not exist (any more), the call fails with
	// realtime.ErrSubscriptionRejected: register the device again, see
	// docs/OBSERVABILITY.md.
	subscription := client.Operations.SubscribeStream(ctx, device, operations.SubscribeStreamOptions{
		Actions: []string{stream.ActionCreate},
	})
	if subscription.Err != nil {
		return fmt.Errorf("could not subscribe: %w", subscription.Err)
	}
	subscribed := subscription.Data
	defer subscribed.Close()

	if err := listPending(); err != nil {
		return fmt.Errorf("could not list the pending operations: %w", err)
	}

	slog.Info("waiting for operations", "device", device)
	for message, err := range subscribed.Items() {
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil // Ctrl-C: a clean stop
			}
			return fmt.Errorf("the subscription failed: %w", err)
		}
		if message.Data.Status() == types.OperationStatusPending {
			handle(message.Data)
		}
	}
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

	// A canceled context must not stop the final report: use a context of its own.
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
