package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// DeviceRequest is the response view of a device registration request. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type DeviceRequest struct {
	jsondoc.Facade
}

// NewDeviceRequest wraps the JSON document b as a DeviceRequest.
func NewDeviceRequest(b []byte) DeviceRequest {
	return DeviceRequest{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (i DeviceRequest) ID() string {
	return i.Get("id").String()
}

// Status returns the "status" property.
func (i DeviceRequest) Status() types.DeviceRequestStatus {
	return types.DeviceRequestStatus(i.Get("status").String())
}

// Self returns the "self" property.
func (i DeviceRequest) Self() string {
	return i.Get("self").String()
}
