package notification2

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/notification2"

// ErrSubscriptionRejected is the error of a stream whose subscription the
// platform rejected. It is [notification2.ErrSubscriptionRejected] of package
// pkg/c8y/notification2 (the same value), so errors.Is matches either name.
// The doc of the original describes when a client stops with it.
var ErrSubscriptionRejected = notification2.ErrSubscriptionRejected

// ErrClientClosed is returned by a call on a client which was closed. It is
// [notification2.ErrClientClosed] of package pkg/c8y/notification2 (the same
// value), so errors.Is matches either name.
var ErrClientClosed = notification2.ErrClientClosed

// Client is the websocket client of a Notification 2.0 subscription, which
// [Service.CreateClient] returns. It is [notification2.Client] of package
// pkg/c8y/notification2 (an alias), so a caller of this package needs one
// import.
type Client = notification2.Client

// State is the state of the connection of a Notification 2.0 client, see
// [ConnectionOptions.OnStateChange] of package pkg/c8y/notification2. It is
// [notification2.State] (an alias of stream.State, which the realtime client
// uses too), so a microservice that sets NotificationOptions.OnStateChange
// needs no second import to compare the states.
type State = notification2.State

// The values of [State]. They are the same values as the ones of package
// pkg/c8y/notification2.
const (
	// StateConnected means the websocket is open (the first connect and each reconnect).
	StateConnected = notification2.StateConnected
	// StateReconnecting means the connection dropped and the client will try
	// again. The error of the callback is the cause.
	StateReconnecting = notification2.StateReconnecting
	// StateRejected means the platform rejected the subscription and the client
	// stopped. The error wraps [ErrSubscriptionRejected].
	StateRejected = notification2.StateRejected
	// StateClosed means the caller closed the client.
	StateClosed = notification2.StateClosed
)

// DescriptionSource returns the API and the source id of the Description of a
// message: the platform writes it as "/<tenant>/<api>/<sourceId>". ok is false
// for any other text. It is [notification2.DescriptionSource] of package
// pkg/c8y/notification2.
func DescriptionSource(description string) (api, sourceID string, ok bool) {
	return notification2.DescriptionSource(description)
}

// ErrNotConnected is returned by SendMessageAck while the client has no
// connection. It is [notification2.ErrNotConnected] of package
// pkg/c8y/notification2 (the same value, so errors.Is matches either).
var ErrNotConnected = notification2.ErrNotConnected
