package events

// GetOptions are the options to get an event. It has no fields yet.
type GetOptions struct{}

// UpdateOptions are the options to update an event.
type UpdateOptions struct {
	// Body is the request body: a map, a json.RawMessage, a jsonmodels value or
	// any value which marshals to a JSON object. It is sent as it is.
	Body any
}

// DeleteOptions are the options to delete an event. It has no fields yet.
type DeleteOptions struct{}
