package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// EventBinary is the response view of the binary of an event. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type EventBinary struct {
	jsondoc.JSONDoc
}

// NewEventBinary wraps the JSON document b as an EventBinary.
func NewEventBinary(b []byte) EventBinary {
	return EventBinary{jsondoc.New(b)}
}

// Self returns the URL to this resource
func (e EventBinary) Self() string {
	return e.Get("self").String()
}

// Type returns the media type of the attachment
func (e EventBinary) Type() string {
	return e.Get("type").String()
}

// Source returns the unique identifier of the event
func (e EventBinary) Source() string {
	return e.Get("source").String()
}

// Name returns the name of the attachment
func (e EventBinary) Name() string {
	return e.Get("name").String()
}
