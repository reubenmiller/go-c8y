package operations

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
)

// GetOptions are the options to get an operation. It has no fields yet.
type GetOptions struct{}

// UpdateOptions are the options to update an operation. The typed fields are
// written over Body, so Body can hold the rest of the document; with only Body
// set the request body is Body as it is.
type UpdateOptions struct {
	// Body is the request body: a map, a json.RawMessage, a jsonmodels value or
	// any value which marshals to a JSON object. It is sent as it is, except
	// that a device reference at "deviceId" or "agentId" which is not an id
	// (for example "dev01", "name:dev01") is resolved to the device id first,
	// and that the typed fields below are written over it.
	Body any

	// Status is the new status of the operation (written to "status").
	Status types.OperationStatus

	// FailureReason is the reason of a failed operation (written to
	// "failureReason").
	FailureReason string

	// Fragments are custom fragments, deep-merged into the body under their
	// keys after the typed fields.
	Fragments []model.Fragment
}
