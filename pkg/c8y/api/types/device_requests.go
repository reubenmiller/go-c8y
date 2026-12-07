package types

// DeviceRequestStatus is the state of a device registration request.
type DeviceRequestStatus string

const (
	// DeviceRequestStatusWaitingForConnection means the request was created and the
	// device has not connected yet.
	DeviceRequestStatusWaitingForConnection DeviceRequestStatus = "WAITING_FOR_CONNECTION"
	// DeviceRequestStatusPendingAcceptance means the device connected and waits for
	// a person to accept it.
	DeviceRequestStatusPendingAcceptance DeviceRequestStatus = "PENDING_ACCEPTANCE"
	// DeviceRequestStatusPendingAccepted means the request was accepted and the
	// device can fetch its credentials.
	DeviceRequestStatusPendingAccepted DeviceRequestStatus = "ACCEPTED"
)
