package types

// OperationStatus is the state of an operation.
type OperationStatus string

const (
	// OperationStatusPending means the operation was created and waits for the
	// device to pick it up.
	OperationStatusPending OperationStatus = "PENDING"
	// OperationStatusExecuting means the device started to run the operation.
	OperationStatusExecuting OperationStatus = "EXECUTING"
	// OperationStatusSuccessful means the device finished the operation without an
	// error.
	OperationStatusSuccessful OperationStatus = "SUCCESSFUL"
	// OperationStatusFailed means the operation did not succeed. The failure reason
	// of the operation says why.
	OperationStatusFailed OperationStatus = "FAILED"
)
