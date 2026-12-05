package jsonmodels

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/tidwall/gjson"
)

// BulkNewDeviceRequests is the response view of the result of a bulk device registration. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type BulkNewDeviceRequests struct {
	jsondoc.Facade
}

// NewBulkNewDeviceRequests wraps the JSON document b as a BulkNewDeviceRequests.
func NewBulkNewDeviceRequests(b []byte) BulkNewDeviceRequests {
	return BulkNewDeviceRequests{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Total returns the "numberOfAll" property.
func (i BulkNewDeviceRequests) Total() int64 {
	return i.Get("numberOfAll").Int()
}

// TotalCreated returns the "numberOfCreated" property.
func (i BulkNewDeviceRequests) TotalCreated() int64 {
	return i.Get("numberOfCreated").Int()
}

// TotalFailed returns the "numberOfFailed" property.
func (i BulkNewDeviceRequests) TotalFailed() int64 {
	return i.Get("numberOfFailed").Int()
}

// TotalSuccessful returns the "numberOfSuccessful" property.
func (i BulkNewDeviceRequests) TotalSuccessful() int64 {
	return i.Get("numberOfSuccessful").Int()
}

// CredentialUpdatedList returns the devices whose credentials were updated.
func (i BulkNewDeviceRequests) CredentialUpdatedList() []BulkNewDeviceRequestDetails {
	node := i.Get("credentialUpdatedList")

	if !node.IsArray() {
		return []BulkNewDeviceRequestDetails{}
	}

	results := make([]BulkNewDeviceRequestDetails, 0, len(node.Array()))
	node.ForEach(func(key, value gjson.Result) bool {
		results = append(results, NewBulkNewDeviceRequestDetails([]byte(value.Raw)))
		return true
	})
	return results
}

// FailedCreationList returns the devices which could not be created.
func (i BulkNewDeviceRequests) FailedCreationList() []BulkNewDeviceRequestDetails {
	node := i.Get("failedCreationList")

	if !node.IsArray() {
		return []BulkNewDeviceRequestDetails{}
	}

	results := make([]BulkNewDeviceRequestDetails, 0, len(node.Array()))
	node.ForEach(func(key, value gjson.Result) bool {
		results = append(results, NewBulkNewDeviceRequestDetails([]byte(value.Raw)))
		return true
	})
	return results
}

// BulkNewDeviceRequestDetails is the response view of one device in the result of a bulk device registration. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type BulkNewDeviceRequestDetails struct {
	jsondoc.Facade
}

// NewBulkNewDeviceRequestDetails wraps the JSON document b as a BulkNewDeviceRequestDetails.
func NewBulkNewDeviceRequestDetails(b []byte) BulkNewDeviceRequestDetails {
	return BulkNewDeviceRequestDetails{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Status returns the "BulkNewDeviceStatus" property.
func (i BulkNewDeviceRequestDetails) Status() string {
	return i.Get("BulkNewDeviceStatus").String()
}

// DeviceID returns the "deviceId" property.
func (i BulkNewDeviceRequestDetails) DeviceID() string {
	return i.Get("deviceId").String()
}

// FailureReason returns the "failureReason" property.
func (i BulkNewDeviceRequestDetails) FailureReason() string {
	return i.Get("failureReason").String()
}

// Line returns the "line" property.
func (i BulkNewDeviceRequestDetails) Line() string {
	return i.Get("line").String()
}
