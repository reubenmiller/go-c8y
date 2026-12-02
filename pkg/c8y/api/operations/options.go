package operations

// GetOptions are the options to get an operation. It has no fields yet.
type GetOptions struct{}

// UpdateOptions are the options to update an operation.
type UpdateOptions struct {
	// Body is the request body: a map, a json.RawMessage, a jsonmodels value or
	// any value which marshals to a JSON object. It is sent as it is, except
	// that a device reference at "deviceId" or "agentId" which is not an id
	// (for example "dev01", "name:dev01") is resolved to the device id first.
	Body any
}
