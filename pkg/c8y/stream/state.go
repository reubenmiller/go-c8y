package stream

import "fmt"

// State is the state of the connection of a websocket client: the Notification 2.0
// client and the realtime client report it with the same type, so one handler
// can serve both.
//
// What each value means for each client:
//
//   - [StateConnected]: the websocket is open. Notification 2.0: after each
//     successful upgrade. Realtime: after the handshake of the first connect,
//     and after a reconnect once the channels that were active have been
//     answered again.
//   - [StateReconnecting]: the connection dropped and the client will try
//     again. The error of the callback is the cause.
//   - [StateRejected]: the client stopped for good and the error says why.
//     Notification 2.0: the platform rejected the subscription (the error wraps
//     notification2.ErrSubscriptionRejected). Realtime: the platform rejected
//     the handshake or the websocket upgrade of a reconnect
//     (realtime.ErrHandshakeFailed), or advised not to reconnect
//     (realtime.ErrServerNoReconnect).
//   - [StateClosed]: the caller closed the client.
type State int

const (
	// StateConnected means the websocket is open, see [State].
	StateConnected State = iota + 1
	// StateReconnecting means the connection dropped and the client will try
	// again. The error of the callback is the cause.
	StateReconnecting
	// StateRejected means the client stopped for good, see [State]. The error
	// of the callback says why.
	StateRejected
	// StateClosed means the caller closed the client.
	StateClosed
)

// String returns the name of the state without the prefix, in lower case.
func (s State) String() string {
	switch s {
	case StateConnected:
		return "connected"
	case StateReconnecting:
		return "reconnecting"
	case StateRejected:
		return "rejected"
	case StateClosed:
		return "closed"
	}
	return fmt.Sprintf("State(%d)", int(s))
}
