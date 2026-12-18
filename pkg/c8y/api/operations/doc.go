// Package operations covers operations: send commands to devices (restart,
// configuration, software update) and follow their status. Create takes a
// typed device reference and fragments which describe the command.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Operations.
//
// The platform has no group filter for operations (only DeviceID and AgentID).
// To read the operations of a device group, see the section "Alarms and
// operations of a group tree" of docs/GROUP_TREES.md in the repository.
//
// Example, with a client and ctx in scope:
//
//	created := client.Operations.Create(ctx, operations.CreateOptions{
//		DeviceID:    managedobjects.ByName("my-device"),
//		Description: "Restart device",
//		Fragments:   []model.Fragment{model.Frag("c8y_Restart", map[string]any{})},
//	})
//	fmt.Println(created.Data.ID(), created.Err)
//
// # Wait for an operation
//
// Wait reads an operation until it has the status you want (SUCCESSFUL by
// default). It waits one second, then two, up to ten, between two reads; set
// WaitOptions.Interval and MaxInterval to change that. The context is the only
// deadline. An operation which ends FAILED gives an error for which
// errors.Is(err, operations.ErrFailed) is true, and errors.As gives the
// *WaitError with the failure reason:
//
//	done := client.Operations.Wait(ctx, "12345", operations.WaitOptions{})
//	var failed *operations.WaitError
//	if errors.As(done.Err, &failed) {
//		fmt.Println("the device said:", failed.FailureReason)
//	}
//
// Count returns the number of operations which match a filter (it sends
// pageSize=1 and withTotalPages=true, the platform has no count endpoint).
//
// # Create an operation unless one is open
//
// The platform has no conditional create. To send a command only when the
// device has none open, list the operations of the device with the status
// PENDING and then EXECUTING (the platform takes one status per request),
// filter them by the fragment, and create the operation when none is found:
//
//	open := func(device, fragment string) (bool, error) {
//		for _, status := range []types.OperationStatus{types.OperationStatusPending, types.OperationStatusExecuting} {
//			list := client.Operations.ListAll(ctx, operations.ListOptions{
//				DeviceID:     device,
//				FragmentType: fragment,
//				Status:       status,
//			})
//			for _, err := range list.Items() {
//				return true, err
//			}
//		}
//		return false, nil
//	}
//	found, err := open("12345", "c8y_Restart")
//	if err == nil && !found {
//		client.Operations.Create(ctx, operations.CreateOptions{
//			DeviceID:  "12345",
//			Fragments: []model.Fragment{model.Frag("c8y_Restart", map[string]any{})},
//		})
//	}
//
// Two callers can still race: both list nothing and both create. Serialize the
// callers if that matters.
//
// # Device agent
//
// A program which plays the part of a device receives its operations and
// reports the result. The order matters:
//
//  1. Subscribe to the operations of the device with SubscribeStream, with
//     Actions set to stream.ActionCreate.
//  2. List the PENDING operations of the device with ListAll. Subscribing first
//     means an operation created between the two steps is not missed.
//  3. Handle each operation id once: an operation can be listed and streamed.
//  4. Set the status EXECUTING with Update. If that fails, do not run it.
//  5. Run the operation, then set SUCCESSFUL, or FAILED with a FailureReason.
//  6. Report the final status with a context which a cancel does not end
//     (context.WithoutCancel with a timeout), so that stopping the agent does not
//     lose the result.
//
// The program examples/device-agent in the repository follows these steps.
package operations
